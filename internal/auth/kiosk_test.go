package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "github.com/mschultheis/ezdash/internal/testutil"
)

// kioskFixture is a login fixture with the kiosk store enabled.
func kioskFixture(t *testing.T) (*fixture, string) {
	t.Helper()
	f := loginFixture(t)
	file := filepath.Join(t.TempDir(), ".ezdash", "kiosk-tokens.json")
	Require(t, f.svc.EnableKiosk(file) == nil)
	return f, file
}

// kioskCookie logs in with token and returns the kiosk cookie.
func kioskCookie(t *testing.T, s *Service, token string) *http.Cookie {
	t.Helper()
	w := httptest.NewRecorder()
	Require(t, s.kioskLogin(w, req("192.168.1.5:5000"), token), "kiosk login failed")
	for _, c := range w.Result().Cookies() {
		if c.Name == "ezdash_kiosk" {
			return c
		}
	}
	t.Fatal("no kiosk cookie")
	return nil
}

func TestKioskCreateList(t *testing.T) {
	f, file := kioskFixture(t)
	kt, token, err := f.svc.CreateKioskToken("Rack", "rack")
	Require(t, err == nil, err)
	Require(t, strings.HasPrefix(token, "ezk_"), token)
	Eq(t, len(token), 47)
	Eq(t, len(kt.ID), 16)
	Eq(t, kt.Name, "Rack")
	Eq(t, kt.Profile, "rack")
	Eq(t, kt.Created, f.now())

	list := f.svc.KioskTokens()
	Eq(t, list, []KioskToken{kt})
	b, _ := json.Marshal(list)
	Require(t, !strings.Contains(string(b), token), string(b))
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	Require(t, !strings.Contains(string(b), hash), string(b))

	raw, err := os.ReadFile(file)
	Require(t, err == nil, err)
	Require(t, strings.Contains(string(raw), hash), string(raw))
	Require(t, !strings.Contains(string(raw), token), "token stored in plaintext")
	Require(t, strings.Contains(string(raw), `"version":1`), string(raw))
	st, _ := os.Stat(file)
	Eq(t, st.Mode().Perm(), os.FileMode(0o600))
	dst, _ := os.Stat(filepath.Dir(file))
	Eq(t, dst.Mode().Perm(), os.FileMode(0o700))

	// Validation.
	for _, c := range [][2]string{{"", "rack"}, {strings.Repeat("x", 65), "rack"}, {"a\nb", "rack"}, {"  ", "rack"},
		{"Rack", ""}, {"Rack", "Rack"}, {"Rack", "a/b"}, {"Rack", strings.Repeat("a", 33)}} {
		_, _, err := f.svc.CreateKioskToken(c[0], c[1])
		Require(t, err != nil, c)
	}
	_, _, err = f.svc.CreateKioskToken(strings.Repeat("ä", 64), "r-1")
	Require(t, err == nil, err)
}

func TestKioskLoginIdentify(t *testing.T) {
	f, _ := kioskFixture(t) // public_view: false
	_, token, err := f.svc.CreateKioskToken("Rack", "rack")
	Require(t, err == nil, err)

	w := httptest.NewRecorder()
	Require(t, !f.svc.kioskLogin(w, req("192.168.1.5:5000"), token+"x"))
	Require(t, !f.svc.kioskLogin(w, req("192.168.1.5:5000"), "ezk_"+strings.Repeat("A", 43)))
	Eq(t, len(w.Result().Cookies()), 0)

	c := kioskCookie(t, f.svc, token)
	Require(t, c.HttpOnly && c.Path == "/" && c.SameSite == http.SameSiteLaxMode && !c.Secure, c)
	Eq(t, c.MaxAge, 400*24*3600)
	Require(t, !strings.Contains(c.Value, token), "token in cookie")

	p := f.svc.Identify(withCookie(c))
	Eq(t, p.Method, "kiosk")
	Eq(t, p.Role, RoleViewer)
	Eq(t, p.User, "kiosk:Rack")
	Require(t, f.svc.CSRFToken(p) != "")

	// Secure follows the session rule.
	w = httptest.NewRecorder()
	r := req("192.168.1.5:5000", "X-Forwarded-Proto", "https")
	Require(t, f.svc.kioskLogin(w, r, token))
	Require(t, w.Result().Cookies()[0].Secure)

	// Without a cookie the caller stays anonymous.
	Eq(t, f.svc.Identify(req("192.168.1.5:5000")).Role, RoleNone)

	// /api/auth/me reports the method; logout clears the kiosk cookie.
	h := authMux(f)
	m := me(t, h, c)
	Eq(t, m.Method, "kiosk")
	Eq(t, m.Role, "viewer")
	w = do(h, "POST", "/api/auth/logout", "192.168.1.5:5000", "{}", c, "X-CSRF-Token", m.CSRF)
	Eq(t, w.Code, 204)
	cleared := false
	for _, ck := range w.Result().Cookies() {
		if ck.Name == "ezdash_kiosk" && ck.MaxAge < 0 {
			cleared = true
		}
	}
	Require(t, cleared, w.Result().Cookies())
}

func TestKioskRevoked(t *testing.T) {
	f, _ := kioskFixture(t)
	kt, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	c := kioskCookie(t, f.svc, token)
	Require(t, f.svc.RevokeKioskToken(kt.ID) == nil)
	Eq(t, f.svc.Identify(withCookie(c)).Role, RoleNone)
	Eq(t, len(f.svc.KioskTokens()), 0)
	Require(t, errors.Is(f.svc.RevokeKioskToken(kt.ID), ErrNotFound))
	Require(t, !f.svc.kioskLogin(httptest.NewRecorder(), req("192.168.1.5:5000"), token))
}

func TestKioskCookieTamper(t *testing.T) {
	f, file := kioskFixture(t)
	_, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	other, _, _ := f.svc.CreateKioskToken("Wall", "wall")
	c := kioskCookie(t, f.svc, token)
	id, mac, _ := strings.Cut(c.Value, ".")

	flip := []byte(mac)
	if flip[3] == 'A' {
		flip[3] = 'B'
	} else {
		flip[3] = 'A'
	}
	for _, v := range []string{
		id + "." + string(flip), // other HMAC byte
		other.ID + "." + mac,    // foreign id
		id,                      // no MAC
		id + "." + mac + "x",
		"",
	} {
		Eq(t, f.svc.Identify(withCookie(&http.Cookie{Name: "ezdash_kiosk", Value: v})).Role, RoleNone)
	}

	// A new session key invalidates every kiosk cookie.
	Require(t, os.Remove(f.keyFile) == nil)
	s2 := f.newService()
	Require(t, s2.EnableKiosk(file) == nil)
	Eq(t, len(s2.KioskTokens()), 2)
	Eq(t, s2.Identify(withCookie(c)).Role, RoleNone)
}

func TestKioskNeverEditor(t *testing.T) {
	f, _ := kioskFixture(t)
	f.cfg.Editors.Users = []string{"kiosk:Rack"}
	_, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	c := kioskCookie(t, f.svc, token)
	Eq(t, f.svc.Identify(withCookie(c)).Role, RoleViewer)

	h := f.svc.Require(RoleEditor, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	Eq(t, do(h, "GET", "/", "192.168.1.5:5000", "", c).Code, 403)
}

func TestKioskPersist(t *testing.T) {
	f, file := kioskFixture(t)
	_, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	c := kioskCookie(t, f.svc, token)

	s2 := f.newService()
	Require(t, s2.EnableKiosk(file) == nil)
	Eq(t, len(s2.KioskTokens()), 1)
	p := s2.Identify(withCookie(c))
	Eq(t, p.Method, "kiosk")
	Eq(t, p.User, "kiosk:Rack")
	Require(t, s2.kioskLogin(httptest.NewRecorder(), req("192.168.1.5:5000"), token))
}

func TestKioskBrokenFile(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	f := loginFixture(t)
	for _, content := range []string{"{not json", `{"version":2,"tokens":[]}`, `{"version":1,"tokens":[{"id":"x"}]}`} {
		buf.Reset()
		dir := t.TempDir()
		file := filepath.Join(dir, "kiosk-tokens.json")
		Require(t, os.WriteFile(file, []byte(content), 0o644) == nil)
		// A leftover temp file of an interrupted save is removed.
		Require(t, os.WriteFile(filepath.Join(dir, ".kiosk-tokens-123"), []byte("x"), 0o600) == nil)
		Require(t, f.svc.EnableKiosk(file) == nil)
		Eq(t, len(f.svc.KioskTokens()), 0)

		// The malformed file is moved aside (0600), never overwritten.
		_, err := os.Stat(file)
		Require(t, errors.Is(err, os.ErrNotExist), err)
		bad, _ := filepath.Glob(file + ".bad-*")
		Eq(t, len(bad), 1)
		raw, _ := os.ReadFile(bad[0])
		Eq(t, string(raw), content)
		fi, _ := os.Stat(bad[0])
		Eq(t, fi.Mode().Perm(), os.FileMode(0o600))
		tmp, _ := filepath.Glob(filepath.Join(dir, ".kiosk-tokens-*"))
		Eq(t, len(tmp), 0)
		Require(t, strings.Contains(buf.String(), "level=ERROR") && strings.Contains(buf.String(), bad[0]), buf.String())
		Require(t, !strings.Contains(buf.String(), content), buf.String())

		_, _, err = f.svc.CreateKioskToken("Rack", "rack")
		Require(t, err == nil, err)
		raw, _ = os.ReadFile(file)
		Require(t, strings.Contains(string(raw), `"name":"Rack"`), string(raw))
		raw, _ = os.ReadFile(bad[0])
		Eq(t, string(raw), content)
	}
}

func TestKioskLimit(t *testing.T) {
	f, _ := kioskFixture(t)
	for i := 0; i < 50; i++ {
		_, _, err := f.svc.CreateKioskToken(fmt.Sprint("K", i), "rack")
		Require(t, err == nil, err)
	}
	_, _, err := f.svc.CreateKioskToken("K50", "rack")
	Require(t, errors.Is(err, ErrTooManyTokens), err)

	m := http.NewServeMux()
	m.Handle("POST /api/kiosk/session", f.svc.KioskSessionHandler())
	body := `{"token":"ezk_` + strings.Repeat("B", 43) + `"}`
	for i := 0; i < 5; i++ {
		w := do(m, "POST", "/api/kiosk/session", "192.168.1.9:1", body, nil)
		Eq(t, w.Code, 401)
		Require(t, strings.Contains(w.Body.String(), "invalid token"), w.Body.String())
	}
	w := do(m, "POST", "/api/kiosk/session", "192.168.1.9:1", body, nil)
	Eq(t, w.Code, 429)
	Require(t, w.Header().Get("Retry-After") != "")
	// Wrong prefix/length counts too (other IP, shared limiter with password login).
	for i := 0; i < 5; i++ {
		Eq(t, do(m, "POST", "/api/kiosk/session", "192.168.1.10:1", `{"token":"nope"}`, nil).Code, 401)
	}
	Eq(t, login(authMux(f), "192.168.1.10:1", "admin", testPassword).Code, 429)
}

func TestKioskSessionHandler(t *testing.T) {
	f, _ := kioskFixture(t)
	_, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	m := http.NewServeMux()
	m.Handle("POST /api/kiosk/session", f.svc.KioskSessionHandler())
	w := do(m, "POST", "/api/kiosk/session", "192.168.1.9:1", `{"token":"`+token+`"}`, nil)
	Eq(t, w.Code, 204)
	Eq(t, w.Header().Get("Cache-Control"), "no-store")
	Eq(t, len(w.Result().Cookies()), 1)
	Eq(t, w.Body.Len(), 0)
	// Guard: cross-origin and non-JSON refused.
	Eq(t, do(m, "POST", "/api/kiosk/session", "192.168.1.9:1", `{"token":"`+token+`"}`, nil, "Origin", "https://evil.example").Code, 403)
	Eq(t, do(m, "POST", "/api/kiosk/session", "192.168.1.9:1", `{"token":"`+token+`"}`, nil, "Content-Type", "text/plain").Code, 415)
	Eq(t, do(m, "POST", "/api/kiosk/session", "192.168.1.9:1", `{`, nil).Code, 400)
}

func TestKioskOrder(t *testing.T) {
	f, _ := kioskFixture(t)
	f.cfg.Proxy = proxyCfg().Proxy
	_, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	kc := kioskCookie(t, f.svc, token)

	r := req("10.0.0.5:1", "Remote-User", "carol")
	r.AddCookie(kc)
	Eq(t, f.svc.Identify(r).Method, "proxy")

	sc := issue(t, f, req("192.168.1.5:5000"), "admin")
	r = req("192.168.1.5:5000")
	r.AddCookie(sc)
	r.AddCookie(kc)
	Eq(t, f.svc.Identify(r).Method, "login")
}

func TestKioskSettingsError(t *testing.T) {
	f, _ := kioskFixture(t)
	_, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	c := kioskCookie(t, f.svc, token)
	f.mu.Lock()
	f.cfgErr = errors.New("broken")
	f.mu.Unlock()
	Eq(t, f.svc.Identify(withCookie(c)).Role, RoleNone)
}

func TestKioskDisabled(t *testing.T) {
	f := loginFixture(t)
	Eq(t, len(f.svc.KioskTokens()), 0)
	_, _, err := f.svc.CreateKioskToken("Rack", "rack")
	Require(t, errors.Is(err, ErrKioskDisabled), err)
	Require(t, !f.svc.kioskLogin(httptest.NewRecorder(), req("192.168.1.5:5000"), "ezk_"+strings.Repeat("A", 43)))
	Eq(t, f.svc.Identify(withCookie(&http.Cookie{Name: "ezdash_kiosk", Value: "a.b"})).Role, RoleNone)
}

func TestKioskLoginKeepsPasswordFailures(t *testing.T) {
	f, _ := kioskFixture(t)
	_, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	m := http.NewServeMux()
	m.Handle("POST /api/auth/login", f.svc.LoginHandler())
	m.Handle("POST /api/kiosk/session", f.svc.KioskSessionHandler())
	const ip = "192.168.1.20:1"
	for i := 0; i < 4; i++ {
		Eq(t, login(m, ip, "admin", "wrong").Code, 401)
	}
	// Successful kiosk sign-ins neither reset nor add to the failures.
	for i := 0; i < 3; i++ {
		Eq(t, do(m, "POST", "/api/kiosk/session", ip, `{"token":"`+token+`"}`, nil).Code, 204)
	}
	Eq(t, login(m, ip, "admin", "wrong").Code, 401) // 5th failure
	Eq(t, login(m, ip, "admin", "wrong").Code, 429)

	// 5 bad passwords, then a kiosk login: the password limit still holds.
	const ip2 = "192.168.1.21:1"
	for i := 0; i < 5; i++ {
		Eq(t, login(m, ip2, "admin", "wrong").Code, 401)
	}
	Eq(t, do(m, "POST", "/api/kiosk/session", ip2, `{"token":"`+token+`"}`, nil).Code, 429)
	Eq(t, login(m, ip2, "admin", testPassword).Code, 429)
	// After 4 failures, a kiosk success does not open the way to more guesses.
	const ip3 = "192.168.1.22:1"
	for i := 0; i < 4; i++ {
		Eq(t, login(m, ip3, "admin", "wrong").Code, 401)
	}
	Eq(t, do(m, "POST", "/api/kiosk/session", ip3, `{"token":"`+token+`"}`, nil).Code, 204)
	Eq(t, login(m, ip3, "admin", "wrong").Code, 401)
	Eq(t, login(m, ip3, "admin", testPassword).Code, 429)
}

func TestKioskTightensPerms(t *testing.T) {
	f, file := kioskFixture(t)
	_, _, err := f.svc.CreateKioskToken("Rack", "rack")
	Require(t, err == nil, err)
	dir := filepath.Dir(file)
	Require(t, os.Chmod(file, 0o644) == nil && os.Chmod(dir, 0o755) == nil)
	s2 := f.newService()
	Require(t, s2.EnableKiosk(file) == nil)
	st, _ := os.Stat(file)
	Eq(t, st.Mode().Perm(), os.FileMode(0o600))
	dst, _ := os.Stat(dir)
	Eq(t, dst.Mode().Perm(), os.FileMode(0o700))
	Eq(t, len(s2.KioskTokens()), 1)
}

// TestLogoutClearsKioskCookie: a logout with a session cookie (which wins
// over the kiosk cookie) still removes a kiosk cookie of the same browser.
func TestLogoutClearsKioskCookie(t *testing.T) {
	f, _ := kioskFixture(t)
	_, token, _ := f.svc.CreateKioskToken("Rack", "rack")
	kc := kioskCookie(t, f.svc, token)
	h := authMux(f)
	const ip = "192.168.1.5:5000"
	sc := sessionCookie(t, login(h, ip, "admin", testPassword))
	r := httptest.NewRequest("GET", "/api/auth/me", nil)
	r.RemoteAddr = ip
	r.AddCookie(sc)
	r.AddCookie(kc)
	mw := httptest.NewRecorder()
	h.ServeHTTP(mw, r)
	var m meResp
	Require(t, json.Unmarshal(mw.Body.Bytes(), &m) == nil)
	Eq(t, m.Method, "login")

	r = httptest.NewRequest("POST", "/api/auth/logout", strings.NewReader("{}"))
	r.RemoteAddr = ip
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Token", m.CSRF)
	r.AddCookie(sc)
	r.AddCookie(kc)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	Eq(t, w.Code, 204)
	cleared := map[string]bool{}
	for _, ck := range w.Result().Cookies() {
		if ck.MaxAge < 0 && ck.Value == "" {
			cleared[ck.Name] = true
		}
	}
	Require(t, cleared["ezdash_kiosk"] && len(cleared) == 2, w.Result().Cookies())
}
