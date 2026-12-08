package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	. "github.com/mschultheis/ezdash/internal/testutil"
	"golang.org/x/crypto/bcrypt"
)

const testPassword = "s3cret!"

// loginFixture is a fixture with a resolvable min-cost hash for testPassword.
func loginFixture(t *testing.T) *fixture {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t, loginCfg())
	f.env["EZDASH_SECRET_ADMIN_HASH"] = string(h)
	return f
}

func authMux(f *fixture) http.Handler {
	m := http.NewServeMux()
	m.Handle("GET /api/auth/me", f.svc.MeHandler())
	m.Handle("POST /api/auth/login", f.svc.LoginHandler())
	m.Handle("POST /api/auth/logout", f.svc.LogoutHandler())
	return m
}

// do sends a request to h; body may be nil. headers are name/value pairs.
func do(h http.Handler, method, target, remote, body string, cookie *http.Cookie, headers ...string) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, target, rd)
	r.RemoteAddr = remote
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func login(h http.Handler, remote, user, pass string, headers ...string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]string{"username": user, "password": pass})
	return do(h, "POST", "/api/auth/login", remote, string(b), nil, headers...)
}

type meResp struct {
	User           string `json:"user"`
	Role           string `json:"role"`
	Method         string `json:"method"`
	CSRF           string `json:"csrf"`
	AuthConfigured bool   `json:"authConfigured"`
	LoginEnabled   bool   `json:"loginEnabled"`
}

func me(t *testing.T, h http.Handler, c *http.Cookie) meResp {
	t.Helper()
	w := do(h, "GET", "/api/auth/me", "192.168.1.5:5000", "", c)
	Eq(t, w.Code, 200)
	Eq(t, w.Header().Get("Cache-Control"), "no-store")
	var m meResp
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func sessionCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == "ezdash_session" {
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func TestLoginFlow(t *testing.T) {
	f := loginFixture(t)
	h := authMux(f)
	const ip = "192.168.1.5:5000"

	w := login(h, ip, "admin", "wrong")
	Eq(t, w.Code, 401)
	Eq(t, strings.TrimSpace(w.Body.String()), `{"error":"invalid credentials"}`)
	Eq(t, len(w.Result().Cookies()), 0)

	Eq(t, me(t, h, nil), meResp{Role: "none", AuthConfigured: true, LoginEnabled: true})

	w = login(h, ip, "admin", testPassword)
	Eq(t, w.Code, 204)
	c := sessionCookie(t, w)
	Require(t, c.HttpOnly && c.Value != "", "bad cookie")

	m := me(t, h, c)
	Eq(t, m.User, "admin")
	Eq(t, m.Role, "editor")
	Eq(t, m.Method, "login")
	Require(t, m.CSRF != "", "empty csrf")

	// Logout needs the CSRF token.
	w = do(h, "POST", "/api/auth/logout", ip, "{}", c)
	Eq(t, w.Code, 403)
	w = do(h, "POST", "/api/auth/logout", ip, "{}", c, "X-CSRF-Token", "nope")
	Eq(t, w.Code, 403)
	w = do(h, "POST", "/api/auth/logout", ip, "{}", c, "X-CSRF-Token", m.CSRF)
	Eq(t, w.Code, 204)
	cleared := sessionCookie(t, w)
	Require(t, cleared.MaxAge < 0 && cleared.Value == "", "cookie not cleared: ", cleared)

	// The browser drops the cookie; me is anonymous again.
	Eq(t, me(t, h, nil).Role, "none")

	// Anonymous logout: login required.
	w = do(h, "POST", "/api/auth/logout", ip, "{}", nil)
	Eq(t, w.Code, 401)
}

func TestLoginBadRequests(t *testing.T) {
	f := loginFixture(t)
	h := authMux(f)
	w := do(h, "POST", "/api/auth/login", "1.2.3.4:1", "{not json", nil)
	Eq(t, w.Code, 400)
	w = do(h, "POST", "/api/auth/login", "1.2.3.4:1", `{"username":"admin","password":"x"}`+strings.Repeat(" ", 1<<20), nil)
	Eq(t, w.Code, 413)
	// The garbage did not count as failed attempts.
	Eq(t, login(h, "1.2.3.4:1", "admin", testPassword).Code, 204)
}

func TestLoginNotConfigured(t *testing.T) {
	f := newFixture(t, proxyCfg())
	h := authMux(f)
	Eq(t, login(h, "1.2.3.4:1", "admin", "x").Code, 404)
	m := me(t, h, nil)
	Eq(t, m, meResp{Role: "none", AuthConfigured: true, LoginEnabled: false})

	// Nothing configured: everyone is a viewer, no CSRF token, no login.
	f2 := newFixture(t, &config.AuthConfig{})
	h2 := authMux(f2)
	Eq(t, me(t, h2, nil), meResp{Role: "viewer", AuthConfigured: false})
	Eq(t, login(h2, "1.2.3.4:1", "admin", "x").Code, 404)

	// Unknown settings: fail closed.
	f3 := loginFixture(t)
	f3.cfgErr = fmt.Errorf("broken")
	h3 := authMux(f3)
	Eq(t, me(t, h3, nil), meResp{Role: "none", AuthConfigured: true})
	Eq(t, login(h3, "1.2.3.4:1", "admin", testPassword).Code, 404)
}

func TestMeProxy(t *testing.T) {
	f := newFixture(t, proxyCfg())
	w := do(authMux(f), "GET", "/api/auth/me", "10.1.2.3:5000", "", nil, "Remote-User", "bob")
	var m meResp
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	Eq(t, m.User, "bob")
	Eq(t, m.Role, "viewer")
	Eq(t, m.Method, "proxy")
	Require(t, m.CSRF != "", "proxy user without csrf")
}

func TestMeRenewsSession(t *testing.T) {
	f := loginFixture(t)
	h := authMux(f)
	c := sessionCookie(t, login(h, "1.2.3.4:1", "admin", testPassword))
	w := do(h, "GET", "/api/auth/me", "1.2.3.4:1", "", c)
	Eq(t, len(w.Result().Cookies()), 0) // fresh: no renewal
	f.advance(20 * 24 * time.Hour)
	w = do(h, "GET", "/api/auth/me", "1.2.3.4:1", "", c)
	Eq(t, len(w.Result().Cookies()), 1)
}

func TestLoginRateLimit(t *testing.T) {
	f := loginFixture(t)
	h := authMux(f)
	const ip = "1.2.3.4:5555"
	for i := range 5 {
		Eq(t, login(h, ip, "admin", fmt.Sprint("wrong", i)).Code, 401)
	}
	w := login(h, ip, "admin", testPassword)
	Eq(t, w.Code, 429)
	Require(t, w.Header().Get("Retry-After") != "", "no Retry-After")
	Eq(t, len(w.Result().Cookies()), 0)
	// Same IP, other port: still limited.
	Eq(t, login(h, "1.2.3.4:6666", "admin", testPassword).Code, 429)

	// Another IP is unaffected.
	Eq(t, login(h, "5.6.7.8:1", "admin", "wrong").Code, 401)
	Eq(t, login(h, "5.6.7.8:1", "admin", testPassword).Code, 204)

	f.advance(14 * time.Minute)
	Eq(t, login(h, ip, "admin", testPassword).Code, 429)
	f.advance(time.Minute)
	Eq(t, login(h, ip, "admin", testPassword).Code, 204)
}

func TestLoginRateLimitBehindProxy(t *testing.T) {
	cfg := loginCfg()
	cfg.Proxy = proxyCfg().Proxy
	cfg.TrustedProxies = proxyCfg().TrustedProxies
	f := loginFixture(t)
	f.cfg = cfg
	h := authMux(f)
	for range 5 {
		Eq(t, login(h, "10.1.2.3:1", "admin", "wrong", "X-Forwarded-For", "1.2.3.4").Code, 401)
	}
	Eq(t, login(h, "10.1.2.3:1", "admin", testPassword, "X-Forwarded-For", "1.2.3.4").Code, 429)
	Eq(t, login(h, "10.1.2.3:1", "admin", testPassword, "X-Forwarded-For", "9.9.9.9").Code, 204)
}

// Parallel attempts cannot overrun the per-IP limit: the slot is reserved
// before the password check.
func TestLoginRateLimitConcurrent(t *testing.T) {
	f := loginFixture(t)
	h := authMux(f)
	var wg sync.WaitGroup
	codes := make(chan int, 12)
	for i := range 12 {
		wg.Go(func() { codes <- login(h, "1.2.3.4:1", "admin", fmt.Sprint("wrong", i)).Code })
	}
	wg.Wait()
	close(codes)
	n := map[int]int{}
	for c := range codes {
		n[c]++
	}
	Eq(t, n, map[int]int{401: 5, 429: 7})
}

func TestLoginGlobalRateLimit(t *testing.T) {
	f := loginFixture(t)
	h := authMux(f)
	for i := range 30 {
		Eq(t, login(h, fmt.Sprintf("10.9.0.%d:1", i), "admin", "wrong").Code, 401)
	}
	w := login(h, "10.9.1.1:1", "admin", testPassword)
	Eq(t, w.Code, 429)
	Require(t, w.Header().Get("Retry-After") != "", "no Retry-After")
	f.advance(time.Minute)
	Eq(t, login(h, "10.9.1.1:1", "admin", testPassword).Code, 204)
}

func TestLoginCSRF(t *testing.T) {
	f := loginFixture(t)
	h := authMux(f)
	body := `{"username":"admin","password":"` + testPassword + `"}`
	cases := []struct {
		name    string
		headers []string
		want    int
	}{
		{"foreign origin", []string{"Origin", "https://evil.example"}, 403},
		{"null origin", []string{"Origin", "null"}, 403},
		{"cross-site fetch", []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"form content type", []string{"Content-Type", "application/x-www-form-urlencoded"}, 415},
		{"text/plain", []string{"Content-Type", "text/plain"}, 415},
		{"same origin", []string{"Origin", "http://example.com", "Sec-Fetch-Site", "same-origin"}, 204},
		{"json with charset", []string{"Content-Type", "application/json; charset=utf-8"}, 204},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := do(h, "POST", "/api/auth/login", "1.2.3.4:1", body, nil, c.headers...)
			Eq(t, w.Code, c.want)
		})
	}
}

func TestGuard(t *testing.T) {
	mk := func(method string, headers ...string) *http.Request {
		r := httptest.NewRequest(method, "http://dash.lan:8080/api/x", strings.NewReader("{}"))
		for i := 0; i+1 < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		return r
	}
	status := func(err error) int {
		if err == nil {
			return 0
		}
		var ge *GuardError
		Require(t, errors.As(err, &ge), "not a GuardError: ", err)
		return ge.Status
	}
	ct := []string{"Content-Type", "application/json"}
	Eq(t, status(Guard(mk("PUT", ct...))), 0)
	Eq(t, status(Guard(mk("PUT", append(ct, "Origin", "http://dash.lan:8080")...))), 0)
	Eq(t, status(Guard(mk("PUT", append(ct, "Origin", "http://DASH.lan:8080")...))), 0)
	Eq(t, status(Guard(mk("PUT", append(ct, "Origin", "http://dash.lan:9090")...))), 403)
	Eq(t, status(Guard(mk("PUT", append(ct, "Origin", "http://dash.lan.evil:8080")...))), 403)
	Eq(t, status(Guard(mk("PUT", append(ct, "Sec-Fetch-Site", "same-site")...))), 0)
	Eq(t, status(Guard(mk("DELETE"))), 415)
	big := mk("PUT", ct...)
	big.ContentLength = 1<<20 + 1
	Eq(t, status(Guard(big)), 413)
	// Chunked bodies are capped while reading.
	r := httptest.NewRequest("PUT", "/api/x", strings.NewReader(strings.Repeat("a", 1<<20+10)))
	r.ContentLength = -1
	r.Header.Set("Content-Type", "application/json")
	Eq(t, status(Guard(r)), 0)
	_, err := io.ReadAll(r.Body)
	Require(t, err != nil, "body not capped")
}

func TestRequire(t *testing.T) {
	f := newFixture(t, proxyCfg())
	var got Principal
	h := f.svc.Require(RoleEditor, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromContext(r.Context())
		w.WriteHeader(200)
	}))
	editor := []string{"Remote-User", "carol"}
	csrf := f.svc.CSRFToken(f.svc.Identify(req("10.1.2.3:1", editor...)))

	Eq(t, do(h, "GET", "/api/x", "192.168.1.5:1", "", nil).Code, 401)
	Eq(t, do(h, "GET", "/api/x", "10.1.2.3:1", "", nil, "Remote-User", "bob").Code, 403)
	Eq(t, do(h, "GET", "/api/x", "10.1.2.3:1", "", nil, editor...).Code, 200)
	Eq(t, got.User, "carol")
	Eq(t, got.Role, RoleEditor)

	Eq(t, do(h, "PUT", "/api/x", "10.1.2.3:1", "{}", nil, editor...).Code, 403)
	Eq(t, do(h, "PUT", "/api/x", "10.1.2.3:1", "{}", nil, append(editor, "X-CSRF-Token", csrf)...).Code, 200)
	Eq(t, do(h, "PUT", "/api/x", "10.1.2.3:1", "{}", nil, append(editor, "X-CSRF-Token", csrf, "Content-Type", "text/plain")...).Code, 415)
	Eq(t, do(h, "PUT", "/api/x", "10.1.2.3:1", "{}", nil, append(editor, "X-CSRF-Token", csrf, "Origin", "https://evil.example")...).Code, 403)

	// Without configured sign-in everyone is a viewer: editing is forbidden.
	f2 := newFixture(t, &config.AuthConfig{})
	h2 := f2.svc.Require(RoleEditor, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	Eq(t, do(h2, "GET", "/api/x", "192.168.1.5:1", "", nil).Code, 403)
	Eq(t, do(h2, "PUT", "/api/x", "192.168.1.5:1", "{}", nil, "Remote-User", "carol").Code, 403)

	// No principal in context outside Require.
	Eq(t, FromContext(httptest.NewRequest("GET", "/", nil).Context()), Principal{})
}

func TestLimiterBounded(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	l := newLimiter(func() time.Time { return now })
	l.maxEntries = 3
	for i := range 10 {
		l.allow(netip.AddrFrom4([4]byte{10, 0, 0, byte(i)}))
		now = now.Add(time.Second)
	}
	Eq(t, len(l.ips), 3)
	// The newest entries survive.
	_, ok := l.ips[netip.AddrFrom4([4]byte{10, 0, 0, 9})]
	Require(t, ok, "newest entry evicted")

	// Expired entries are pruned before evicting.
	now = now.Add(16 * time.Minute)
	l.allow(netip.AddrFrom4([4]byte{10, 0, 1, 1}))
	Eq(t, len(l.ips), 1)
}
