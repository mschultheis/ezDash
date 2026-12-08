package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	. "github.com/mschultheis/ezdash/internal/testutil"
)

// fixture bundles a Service with mutable settings and a fake clock.
type fixture struct {
	t       *testing.T
	mu      sync.Mutex
	cfg     *config.AuthConfig
	cfgErr  error
	env     map[string]string
	clock   time.Time
	keyFile string
	svc     *Service
}

func newFixture(t *testing.T, cfg *config.AuthConfig) *fixture {
	t.Helper()
	f := &fixture{
		t:       t,
		cfg:     cfg,
		env:     map[string]string{"EZDASH_SECRET_ADMIN_HASH": "hash-v1"},
		clock:   time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
		keyFile: filepath.Join(t.TempDir(), ".ezdash", "session.key"),
	}
	f.svc = f.newService()
	return f
}

func (f *fixture) newService() *Service {
	f.t.Helper()
	r := secrets.Resolver{Env: func(k string) (string, bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		v, ok := f.env[k]
		return v, ok
	}, Dir: f.t.TempDir()}
	s, err := New(f.settings, r, f.keyFile, f.now)
	if err != nil {
		f.t.Fatalf("New: %v", err)
	}
	return s
}

func (f *fixture) settings() (*config.AuthConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cfgErr != nil {
		return nil, f.cfgErr
	}
	return f.cfg, nil
}

func (f *fixture) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clock
}

func (f *fixture) advance(d time.Duration) {
	f.mu.Lock()
	f.clock = f.clock.Add(d)
	f.mu.Unlock()
}

func proxyCfg() *config.AuthConfig {
	return &config.AuthConfig{
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
		Proxy: &config.ProxyAuth{
			Trusted:      []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
			UserHeader:   "Remote-User",
			GroupsHeader: "Remote-Groups",
		},
		Editors: config.Editors{Users: []string{"carol"}, Groups: []string{"admins"}},
	}
}

func loginCfg() *config.AuthConfig {
	return &config.AuthConfig{
		Login: &config.LoginAuth{
			Username:     "admin",
			PasswordHash: "${EZDASH_SECRET_ADMIN_HASH}",
			Session:      720 * time.Hour,
		},
	}
}

func req(remote string, headers ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = remote
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Add(headers[i], headers[i+1])
	}
	return r
}

func TestProxyTrusted(t *testing.T) {
	f := newFixture(t, proxyCfg())
	cases := []struct {
		name    string
		headers []string
		want    Principal
	}{
		{"user in editors", []string{"Remote-User", "carol"},
			Principal{User: "carol", Method: "proxy", Role: RoleEditor}},
		{"group in editors", []string{"Remote-User", "bob", "Remote-Groups", "admins, x"},
			Principal{User: "bob", Groups: []string{"admins", "x"}, Method: "proxy", Role: RoleEditor}},
		{"no group", []string{"Remote-User", "bob"},
			Principal{User: "bob", Method: "proxy", Role: RoleViewer}},
		{"other groups", []string{"Remote-User", "bob", "Remote-Groups", "users,,x "},
			Principal{User: "bob", Groups: []string{"users", "x"}, Method: "proxy", Role: RoleViewer}},
		{"lowercase header name", []string{"remote-user", "carol"},
			Principal{User: "carol", Method: "proxy", Role: RoleEditor}},
		{"identical duplicates", []string{"Remote-User", "carol", "Remote-User", "carol"},
			Principal{User: "carol", Method: "proxy", Role: RoleEditor}},
		{"conflicting duplicates", []string{"Remote-User", "bob", "Remote-User", "carol"},
			Principal{Role: RoleNone}},
		{"conflicting group duplicates", []string{"Remote-User", "bob", "Remote-Groups", "x", "Remote-Groups", "admins"},
			Principal{Role: RoleNone}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			Eq(t, f.svc.Identify(req("10.1.2.3:5000", c.headers...)), c.want)
		})
	}
}

func TestProxyUntrusted(t *testing.T) {
	f := newFixture(t, proxyCfg())
	for _, h := range [][]string{
		{"Remote-User", "carol"},
		{"remote-user", "carol"},
		{"Remote-User", "carol", "Remote-User", "carol"},
		{"Remote-User", "carol", "Remote-Groups", "admins"},
	} {
		Eq(t, f.svc.Identify(req("192.168.1.5:5000", h...)), Principal{Role: RoleNone})
	}
	// Unparseable RemoteAddr is never trusted.
	Eq(t, f.svc.Identify(req("garbage", "Remote-User", "carol")), Principal{Role: RoleNone})

	f.cfg.PublicView = true
	Eq(t, f.svc.Identify(req("192.168.1.5:5000", "Remote-User", "carol")), Principal{Role: RoleViewer})
}

func TestProxyEmptyHeader(t *testing.T) {
	f := newFixture(t, proxyCfg())
	for _, v := range []string{"", "   ", "\t"} {
		Eq(t, f.svc.Identify(req("10.1.2.3:5000", "Remote-User", v)), Principal{Role: RoleNone})
	}
	Eq(t, f.svc.Identify(req("10.1.2.3:5000")), Principal{Role: RoleNone})
}

func TestProxyIPv6AndMapped(t *testing.T) {
	cfg := proxyCfg()
	cfg.Proxy.Trusted = append(cfg.Proxy.Trusted, netip.MustParsePrefix("fd00::/8"))
	f := newFixture(t, cfg)
	Eq(t, f.svc.Identify(req("[fd00::1]:443", "Remote-User", "carol")).Method, "proxy")
	Eq(t, f.svc.Identify(req("[::ffff:10.1.2.3]:443", "Remote-User", "carol")).Method, "proxy")
}

func TestCheckPassword(t *testing.T) {
	h, err := HashPassword("s3cret!")
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t, loginCfg())
	f.env["EZDASH_SECRET_ADMIN_HASH"] = h
	Require(t, f.svc.CheckPassword("admin", "s3cret!"), "right password rejected")
	Require(t, !f.svc.CheckPassword("admin", "wrong"), "wrong password accepted")
	Require(t, !f.svc.CheckPassword("bob", "s3cret!"), "wrong user accepted")
	Require(t, !f.svc.CheckPassword("", ""), "empty accepted")

	// Hash reference not resolvable -> false.
	delete(f.env, "EZDASH_SECRET_ADMIN_HASH")
	f.advance(10 * time.Second) // past the hash cache
	Require(t, !f.svc.CheckPassword("admin", "s3cret!"), "accepted without resolvable hash")

	// No login configured, or settings error -> false.
	f2 := newFixture(t, proxyCfg())
	Require(t, !f2.svc.CheckPassword("admin", "s3cret!"), "accepted without login config")
	f2.cfgErr = errors.New("broken")
	Require(t, !f2.svc.CheckPassword("admin", "s3cret!"), "accepted with settings error")
}

func TestHashPasswordCost(t *testing.T) {
	h, err := HashPassword("x")
	if err != nil {
		t.Fatal(err)
	}
	Eq(t, h[:7], "$2a$12$")
}

func TestCSRF(t *testing.T) {
	f := newFixture(t, proxyCfg())
	a := Principal{User: "carol", Method: "login", Role: RoleEditor, Nonce: "n1"}
	b := Principal{User: "bob", Method: "login", Role: RoleEditor, Nonce: "n1"}
	c := Principal{User: "carol", Method: "login", Role: RoleEditor, Nonce: "n2"}
	d := Principal{User: "carol", Method: "proxy", Role: RoleEditor, Nonce: "n1"}
	tok := f.svc.CSRFToken(a)
	Require(t, tok != "", "empty token")

	withTok := func(v string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/x", nil)
		if v != "" {
			r.Header.Set("X-CSRF-Token", v)
		}
		return r
	}
	Require(t, f.svc.CheckCSRF(withTok(tok), a), "valid token rejected")
	Require(t, !f.svc.CheckCSRF(withTok(tok), b), "token valid for other user")
	Require(t, !f.svc.CheckCSRF(withTok(tok), c), "token valid for other nonce")
	Require(t, !f.svc.CheckCSRF(withTok(tok), d), "token valid for other method")
	Require(t, !f.svc.CheckCSRF(withTok(""), a), "missing header accepted")
	Require(t, !f.svc.CheckCSRF(withTok(tok+"x"), a), "modified token accepted")
	// Anonymous principals never get or pass a token.
	Eq(t, f.svc.CSRFToken(Principal{Role: RoleViewer}), "")
	Require(t, !f.svc.CheckCSRF(withTok(f.svc.CSRFToken(Principal{})), Principal{}), "anonymous passed")
}

func TestSettingsError(t *testing.T) {
	cfg := proxyCfg()
	cfg.Login = loginCfg().Login
	cfg.PublicView = true
	f := newFixture(t, cfg)
	// Sanity: works while settings are fine.
	Eq(t, f.svc.Identify(req("10.1.2.3:5000", "Remote-User", "carol")).Role, RoleEditor)
	w := httptest.NewRecorder()
	f.svc.IssueCookie(w, req("192.168.1.5:5000"), "admin")
	cookie := w.Result().Cookies()[0]

	f.cfgErr = errors.New("ezdash.yaml: broken")
	Require(t, f.svc.Configured(), "Configured must fail closed")
	Eq(t, f.svc.Identify(req("10.1.2.3:5000", "Remote-User", "carol")), Principal{Role: RoleNone})
	Eq(t, f.svc.Identify(req("192.168.1.5:5000")), Principal{Role: RoleNone})
	r := req("192.168.1.5:5000")
	r.AddCookie(cookie)
	Eq(t, f.svc.Identify(r), Principal{Role: RoleNone})
	// X-Forwarded-For is not trusted without known config.
	Eq(t, f.svc.ClientIP(req("10.1.2.3:5000", "X-Forwarded-For", "1.2.3.4")), netip.MustParseAddr("10.1.2.3"))
}

func TestNoAuthConfigured(t *testing.T) {
	f := newFixture(t, &config.AuthConfig{})
	Require(t, !f.svc.Configured(), "Configured with empty config")
	for _, remote := range []string{"10.1.2.3:5000", "192.168.1.5:5000"} {
		Eq(t, f.svc.Identify(req(remote)), Principal{Role: RoleViewer})
		Eq(t, f.svc.Identify(req(remote, "Remote-User", "carol")), Principal{Role: RoleViewer})
	}
	// Editors list alone grants nothing.
	f.cfg.Editors = config.Editors{Users: []string{"carol"}}
	Eq(t, f.svc.Identify(req("10.1.2.3:5000", "Remote-User", "carol")), Principal{Role: RoleViewer})
}

func TestClientIP(t *testing.T) {
	f := newFixture(t, proxyCfg())
	cases := []struct {
		remote string
		xff    []string
		want   string
	}{
		{"10.1.2.3:5000", nil, "10.1.2.3"},
		{"10.1.2.3:5000", []string{"1.1.1.1, 2.2.2.2"}, "2.2.2.2"},
		{"10.1.2.3:5000", []string{"1.1.1.1", "3.3.3.3"}, "3.3.3.3"},
		{"10.1.2.3:5000", []string{"bogus"}, "10.1.2.3"},
		{"192.168.1.5:5000", []string{"2.2.2.2"}, "192.168.1.5"},
		{"[::ffff:192.168.1.5]:80", nil, "192.168.1.5"},
	}
	for _, c := range cases {
		var h []string
		for _, v := range c.xff {
			h = append(h, "X-Forwarded-For", v)
		}
		Eq(t, f.svc.ClientIP(req(c.remote, h...)), netip.MustParseAddr(c.want))
	}
	Eq(t, f.svc.ClientIP(req("garbage")), netip.Addr{})
}

func TestCheckPasswordNonBcryptHash(t *testing.T) {
	f := newFixture(t, loginCfg())
	f.env["EZDASH_SECRET_ADMIN_HASH"] = "plaintext-not-bcrypt"
	Require(t, !f.svc.CheckPassword("admin", "plaintext-not-bcrypt"), "non-bcrypt hash accepted (right user)")
	Require(t, !f.svc.CheckPassword("bob", "plaintext-not-bcrypt"), "non-bcrypt hash accepted (wrong user)")
	// The dummy comparison really runs: it takes bcrypt time, not microseconds.
	start := time.Now()
	f.svc.CheckPassword("admin", "x")
	Require(t, time.Since(start) > 20*time.Millisecond, "no bcrypt work for invalid hash")
}

func TestClientIPUsesTrustedProxies(t *testing.T) {
	cfg := proxyCfg()
	cfg.Proxy.Trusted = []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16")}
	f := newFixture(t, cfg)
	r := req("10.0.0.5:1", "X-Forwarded-For", "1.2.3.4", "Remote-User", "carol")
	Eq(t, f.svc.ClientIP(r), netip.MustParseAddr("1.2.3.4"))
	Eq(t, f.svc.Identify(r), Principal{Role: RoleNone}) // not a header-login proxy
}

func TestHeaderLoginNeedsProxyTrusted(t *testing.T) {
	cfg := proxyCfg()
	cfg.TrustedProxies = nil // trust no forwarded IP
	f := newFixture(t, cfg)
	r := req("10.1.2.3:1", "X-Forwarded-For", "1.2.3.4", "Remote-User", "carol")
	Eq(t, f.svc.Identify(r).Method, "proxy")
	Eq(t, f.svc.ClientIP(r), netip.MustParseAddr("10.1.2.3"))
}

func TestMappedPrefix(t *testing.T) {
	// The loader stores ::ffff:10.0.0.0/104 as 10.0.0.0/8; the peer is unmapped.
	cfg := &config.AuthConfig{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	f := newFixture(t, cfg)
	Eq(t, f.svc.ClientIP(req("10.1.2.3:5", "X-Forwarded-For", "9.9.9.9")), netip.MustParseAddr("9.9.9.9"))
	Eq(t, f.svc.ClientIP(req("[::ffff:10.1.2.3]:5", "X-Forwarded-For", "9.9.9.9")), netip.MustParseAddr("9.9.9.9"))
}
