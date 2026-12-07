package auth

import (
	"crypto/tls"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	. "github.com/mschultheis/ezdash/internal/testutil"
)

func issue(t *testing.T, f *fixture, r *http.Request, user string) *http.Cookie {
	t.Helper()
	w := httptest.NewRecorder()
	f.svc.IssueCookie(w, r, user)
	cs := w.Result().Cookies()
	if len(cs) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cs))
	}
	return cs[0]
}

func withCookie(c *http.Cookie) *http.Request {
	r := req("192.168.1.5:5000")
	r.AddCookie(c)
	return r
}

func TestSessionRoundtrip(t *testing.T) {
	f := newFixture(t, loginCfg())
	c := issue(t, f, req("192.168.1.5:5000"), "admin")
	Eq(t, c.Name, "ezdash_session")
	Eq(t, c.MaxAge, 30*24*60*60)
	Require(t, c.HttpOnly, "not HttpOnly")
	Eq(t, c.SameSite, http.SameSiteLaxMode)
	Eq(t, c.Path, "/")
	Require(t, !c.Secure, "Secure over plain HTTP")

	p := f.svc.Identify(withCookie(c))
	Eq(t, p.User, "admin")
	Eq(t, p.Method, "login")
	Eq(t, p.Role, RoleEditor)
	Require(t, len(p.Nonce) >= 16, "short nonce ", p.Nonce)

	r := req("192.168.1.5:5000")
	r.TLS = &tls.ConnectionState{}
	Require(t, issue(t, f, r, "admin").Secure, "not Secure over TLS")

	// X-Forwarded-Proto counts from any peer (spoofing can only add Secure).
	cfg := loginCfg()
	cfg.Proxy = proxyCfg().Proxy
	f2 := newFixture(t, cfg)
	Require(t, issue(t, f2, req("10.1.2.3:5000", "X-Forwarded-Proto", "https"), "admin").Secure, "trusted XFP ignored")
	Require(t, issue(t, f2, req("192.168.1.5:5000", "X-Forwarded-Proto", "https"), "admin").Secure, "untrusted XFP ignored")

	// Every login gets a fresh nonce.
	p2 := f.svc.Identify(withCookie(issue(t, f, req("192.168.1.5:5000"), "admin")))
	Require(t, p2.Nonce != p.Nonce, "nonce reused")
}

func TestSessionRejects(t *testing.T) {
	anon := Principal{Role: RoleNone}

	t.Run("tampered payload", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		payload, sig, _ := strings.Cut(c.Value, ".")
		raw, err := base64.RawURLEncoding.DecodeString(payload)
		if err != nil {
			t.Fatal(err)
		}
		for i := range raw {
			mod := append([]byte(nil), raw...)
			mod[i] ^= 1
			c2 := *c
			c2.Value = base64.RawURLEncoding.EncodeToString(mod) + "." + sig
			Eq(t, f.svc.Identify(withCookie(&c2)), anon)
		}
		for _, v := range []string{"", ".", "x", payload, payload + ".", "." + sig, c.Value + "x", c.Value + ".x"} {
			c2 := *c
			c2.Value = v
			Eq(t, f.svc.Identify(withCookie(&c2)), anon)
		}
	})
	t.Run("expired", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		f.advance(29 * 24 * time.Hour)
		Eq(t, f.svc.Identify(withCookie(c)).Role, RoleEditor)
		f.advance(2 * 24 * time.Hour)
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("session shortened in config", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		f.advance(2 * time.Hour)
		f.cfg.Login.Session = time.Hour
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("session lengthened in config keeps cookie expiry", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		f.cfg.Login.Session = 60 * 24 * time.Hour
		f.advance(31 * 24 * time.Hour)
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("password hash changed", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		f.env["EZDASH_SECRET_OTHER_HASH"] = "hash-v2"
		f.cfg.Login.PasswordHash = "${EZDASH_SECRET_OTHER_HASH}"
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("password hash value changed", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		f.env["EZDASH_SECRET_ADMIN_HASH"] = "hash-v2"
		f.advance(6 * time.Second) // hash cache is at most 5 s old
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("hash unresolvable", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		delete(f.env, "EZDASH_SECRET_ADMIN_HASH")
		f.advance(6 * time.Second)
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("username changed", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		f.cfg.Login.Username = "root"
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("cookie for other user", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "root")
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("login removed", func(t *testing.T) {
		cfg := loginCfg()
		cfg.Proxy = proxyCfg().Proxy
		f := newFixture(t, cfg)
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		f.cfg.Login = nil
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
	t.Run("new key file", func(t *testing.T) {
		f := newFixture(t, loginCfg())
		c := issue(t, f, req("192.168.1.5:5000"), "admin")
		if err := os.Remove(f.keyFile); err != nil {
			t.Fatal(err)
		}
		f.svc = f.newService()
		Eq(t, f.svc.Identify(withCookie(c)), anon)
	})
}

func TestSessionPublicView(t *testing.T) {
	f := newFixture(t, loginCfg())
	Eq(t, f.svc.Identify(req("192.168.1.5:5000")), Principal{Role: RoleNone})
	f.cfg.PublicView = true
	Eq(t, f.svc.Identify(req("192.168.1.5:5000")), Principal{Role: RoleViewer})
}

func TestKeyFilePersists(t *testing.T) {
	f := newFixture(t, loginCfg())
	c := issue(t, f, req("192.168.1.5:5000"), "admin")
	f.svc = f.newService()
	Eq(t, f.svc.Identify(withCookie(c)).Role, RoleEditor)

	st, err := os.Stat(f.keyFile)
	if err != nil {
		t.Fatal(err)
	}
	Eq(t, st.Mode().Perm(), os.FileMode(0o600))
	Eq(t, st.Size(), int64(32))
	dst, err := os.Stat(strings.TrimSuffix(f.keyFile, "/session.key"))
	if err != nil {
		t.Fatal(err)
	}
	Eq(t, dst.Mode().Perm(), os.FileMode(0o700))
}

func TestKeyFileInvalid(t *testing.T) {
	f := newFixture(t, loginCfg())
	if err := os.WriteFile(f.keyFile, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := New(f.settings, f.svc.res, f.keyFile, f.now)
	Require(t, err != nil, "short key accepted")
	Require(t, !strings.Contains(err.Error(), "short"), "key content in error: ", err)
}

func TestClearCookie(t *testing.T) {
	f := newFixture(t, loginCfg())
	w := httptest.NewRecorder()
	f.svc.ClearCookie(w, req("192.168.1.5:5000"))
	cs := w.Result().Cookies()
	Eq(t, len(cs), 1)
	Eq(t, cs[0].Name, "ezdash_session")
	Eq(t, cs[0].Value, "")
	Require(t, cs[0].MaxAge < 0, "MaxAge not negative")
	Require(t, cs[0].HttpOnly, "not HttpOnly")
}

func TestMaybeRenew(t *testing.T) {
	f := newFixture(t, loginCfg())
	c := issue(t, f, req("192.168.1.5:5000"), "admin")
	p := f.svc.Identify(withCookie(c))

	// More than half the lifetime left: nothing.
	f.advance(14 * 24 * time.Hour)
	w := httptest.NewRecorder()
	f.svc.MaybeRenew(w, withCookie(c), p)
	Eq(t, len(w.Result().Cookies()), 0)

	// Less than half left: fresh cookie, same nonce (CSRF tokens stay valid).
	f.advance(2 * 24 * time.Hour)
	w = httptest.NewRecorder()
	f.svc.MaybeRenew(w, withCookie(c), p)
	cs := w.Result().Cookies()
	Eq(t, len(cs), 1)
	f.advance(20 * 24 * time.Hour) // old cookie expired by now
	Eq(t, f.svc.Identify(withCookie(c)), Principal{Role: RoleNone})
	Eq(t, f.svc.Identify(withCookie(cs[0])), p)

	// Non-login principals are never renewed.
	w = httptest.NewRecorder()
	f.svc.MaybeRenew(w, withCookie(c), Principal{User: "carol", Method: "proxy", Role: RoleEditor})
	Eq(t, len(w.Result().Cookies()), 0)
}

func TestKeyFileLoosePermsTightened(t *testing.T) {
	f := newFixture(t, loginCfg())
	c := issue(t, f, req("192.168.1.5:5000"), "admin")
	dir := strings.TrimSuffix(f.keyFile, "/session.key")
	if err := os.Chmod(f.keyFile, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.svc = f.newService()
	Eq(t, f.svc.Identify(withCookie(c)).Role, RoleEditor)
	st, err := os.Stat(f.keyFile)
	if err != nil {
		t.Fatal(err)
	}
	Eq(t, st.Mode().Perm(), os.FileMode(0o600))
	dst, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	Eq(t, dst.Mode().Perm(), os.FileMode(0o700))
}

// I2: behind a TLS-terminating proxy without a proxy section (login only),
// the cookie still gets Secure, from X-Forwarded-Proto or the Origin scheme.
// Logout clears it with the same flag.
func TestCookieSecureWithoutTrustedProxy(t *testing.T) {
	f := newFixture(t, loginCfg())
	secure := map[string]*http.Request{
		"XFP https":         req("172.18.0.2:5000", "X-Forwarded-Proto", "https"),
		"XFP HTTPS list":    req("172.18.0.2:5000", "X-Forwarded-Proto", "HTTPS, http"),
		"Origin https":      req("172.18.0.2:5000", "Origin", "https://dash.example"),
		"Origin https+port": req("172.18.0.2:5000", "Origin", "https://dash.example:8443"),
	}
	for what, r := range secure {
		Require(t, issue(t, f, r, "admin").Secure, what, ": not Secure")
		w := httptest.NewRecorder()
		f.svc.ClearCookie(w, r)
		cs := w.Result().Cookies()
		Require(t, len(cs) == 1 && cs[0].Secure, what, ": logout cookie not Secure")
	}
	plain := map[string]*http.Request{
		"no hint":     req("172.18.0.2:5000"),
		"XFP http":    req("172.18.0.2:5000", "X-Forwarded-Proto", "http"),
		"Origin http": req("172.18.0.2:5000", "Origin", "http://dash.example"),
		"Origin null": req("172.18.0.2:5000", "Origin", "null"),
	}
	for what, r := range plain {
		Require(t, !issue(t, f, r, "admin").Secure, what, ": Secure over plain HTTP")
	}
}

// A renewal keeps Secure even when the renewing request has no HTTPS hint:
// same-origin GETs (GET /api/auth/me) send no Origin, and a plain nginx
// proxy_pass sends no X-Forwarded-Proto.
func TestRenewKeepsSecure(t *testing.T) {
	f := newFixture(t, loginCfg())
	c := issue(t, f, req("172.18.0.2:5000", "Origin", "https://dash.example"), "admin")
	Require(t, c.Secure, "login cookie not Secure")
	p := f.svc.Identify(withCookie(c))
	f.advance(16 * 24 * time.Hour)
	w := httptest.NewRecorder()
	f.svc.MaybeRenew(w, withCookie(c), p)
	cs := w.Result().Cookies()
	Require(t, len(cs) == 1, "no renewal")
	Require(t, cs[0].Secure, "renewed cookie lost Secure")
	Eq(t, f.svc.Identify(withCookie(cs[0])), p)
}
