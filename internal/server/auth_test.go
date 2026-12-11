package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
	"golang.org/x/crypto/bcrypt"
)

const authTestPassword = "pw-for-tests"

// authEnv holds mutable auth settings for a test server.
type authEnv struct {
	mu  sync.Mutex
	cfg *config.AuthConfig
}

func (e *authEnv) settings() (*config.AuthConfig, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg, nil
}

func newAuthService(t *testing.T, e *authEnv) *auth.Service {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(authTestPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	r := secrets.Resolver{Env: func(k string) (string, bool) {
		if k == "EZDASH_SECRET_HASH" {
			return string(h), true
		}
		return "", false
	}, Dir: t.TempDir()}
	svc, err := auth.New(e.settings, r, filepath.Join(t.TempDir(), "session.key"), nil)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func loginAuth(public bool) *config.AuthConfig {
	return &config.AuthConfig{
		Login:      &config.LoginAuth{Username: "admin", PasswordHash: "${EZDASH_SECRET_HASH}", Session: 720 * time.Hour},
		Proxy:      &config.ProxyAuth{Trusted: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}, UserHeader: "Remote-User", GroupsHeader: "Remote-Groups"},
		PublicView: public,
	}
}

func newAuthServer(t *testing.T, st ConfigSource, cfg *config.AuthConfig) *Server {
	t.Helper()
	return New(newFakeEngine(), st, t.TempDir(), testStatic, WithAuth(newAuthService(t, &authEnv{cfg: cfg})))
}

// serve runs one request against h; /api/stream requests end after 100 ms.
func serve(h http.Handler, method, target string, cookie *http.Cookie, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.RemoteAddr = "192.168.1.5:5000"
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	if strings.HasPrefix(target, "/api/stream") {
		ctx, cancel := context.WithTimeout(r.Context(), 100*time.Millisecond)
		defer cancel()
		r = r.WithContext(ctx)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func loginCookie(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	w := serve(h, "POST", "/api/auth/login", nil, `{"username":"admin","password":"`+authTestPassword+`"}`)
	testutil.Eq(t, w.Code, 204)
	for _, c := range w.Result().Cookies() {
		if c.Name == "ezdash_session" {
			return c
		}
	}
	t.Fatal("no cookie")
	return nil
}

var gatedPaths = []string{"/api/dashboard", "/api/state", "/api/stream", "/api/tiles/cpu/range"}

func TestGate(t *testing.T) {
	st := fakeStore{cfg: testConfig()}

	t.Run("login required", func(t *testing.T) {
		h := newAuthServer(t, st, loginAuth(false))
		for _, p := range gatedPaths {
			w := serve(h, "GET", p, nil, "")
			testutil.Eq(t, w.Code, 401)
			testutil.Eq(t, strings.TrimSpace(w.Body.String()), `{"error":"login required"}`)
		}
		// Encoded and non-canonical spellings of gated routes are gated too
		// ("/%61pi/dashboard" reaches the dashboard handler in the mux).
		for _, p := range []string{"/%61pi/dashboard", "/api/tiles/..%2Fauth%2F/range", "/api/auth/../dashboard", "/api//state", "/api/unknown"} {
			w := serve(h, "GET", p, nil, "")
			testutil.Require(t, w.Code == 401, p, " -> ", w.Code)
			testutil.Require(t, !strings.Contains(w.Body.String(), "Lab"), p, " leaked dashboard")
		}
		for _, p := range []string{"/api/theme.css", "/healthz", "/api/auth/me", "/", "/assets/app.js", "/some/spa/route"} {
			testutil.Eq(t, serve(h, "GET", p, nil, "").Code, 200)
		}
		// With a session cookie the data routes open up.
		c := loginCookie(t, h)
		for _, p := range gatedPaths {
			testutil.Eq(t, serve(h, "GET", p, c, "").Code, 200)
		}
		// A trusted proxy user is a viewer.
		r := httptest.NewRequest("GET", "/api/dashboard", nil)
		r.RemoteAddr = "10.1.1.1:1"
		r.Header.Set("Remote-User", "bob")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		testutil.Eq(t, w.Code, 200)
	})

	t.Run("public view", func(t *testing.T) {
		h := newAuthServer(t, st, loginAuth(true))
		for _, p := range gatedPaths {
			testutil.Eq(t, serve(h, "GET", p, nil, "").Code, 200)
		}
	})

	t.Run("no sign-in configured", func(t *testing.T) {
		h := newAuthServer(t, st, &config.AuthConfig{})
		for _, p := range gatedPaths {
			testutil.Eq(t, serve(h, "GET", p, nil, "").Code, 200)
		}
		var d map[string]any
		_ = json.Unmarshal(serve(h, "GET", "/api/dashboard", nil, "").Body.Bytes(), &d)
		testutil.Eq(t, d["noAuth"], true)
	})

	t.Run("mutations are guarded", func(t *testing.T) {
		h := newAuthServer(t, st, loginAuth(true))
		w := serve(h, "POST", "/api/auth/login", nil, `{}`, "Origin", "https://evil.example")
		testutil.Eq(t, w.Code, 403)
		testutil.Eq(t, w.Header().Get("Cache-Control"), "no-store")
	})
}

func TestDashboardNoAuthFlag(t *testing.T) {
	h := newAuthServer(t, fakeStore{cfg: testConfig()}, loginAuth(true))
	var d map[string]any
	_ = json.Unmarshal(serve(h, "GET", "/api/dashboard", nil, "").Body.Bytes(), &d)
	testutil.Eq(t, d["noAuth"], false)
}

func TestConfigErrorRedactedForAnon(t *testing.T) {
	const detail = "dashboard.yaml: line 3: tile foo: unknown widget"
	h := newAuthServer(t, fakeStore{cfg: testConfig(), err: errors.New(detail)}, loginAuth(true))
	configError := func(c *http.Cookie, headers ...string) any {
		w := serve(h, "GET", "/api/dashboard", c, "", headers...)
		testutil.Eq(t, w.Code, 200)
		var d map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &d)
		return d["configError"]
	}
	testutil.Eq(t, configError(nil), "configuration invalid – see server log")
	testutil.Eq(t, configError(loginCookie(t, h)), detail)

	// Without configured sign-in everybody sees the details (as before M4).
	h = newAuthServer(t, fakeStore{cfg: testConfig(), err: errors.New(detail)}, &config.AuthConfig{})
	testutil.Eq(t, configError(nil), detail)
}

func TestDegradedStart(t *testing.T) {
	st := fakeStore{err: errors.New("dashboard.yaml: broken")}
	h := newAuthServer(t, st, &config.AuthConfig{})
	w := serve(h, "GET", "/readyz", nil, "")
	testutil.Eq(t, w.Code, 503)
	w = serve(h, "GET", "/api/dashboard", nil, "")
	testutil.Eq(t, w.Code, 200)
	var d map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &d)
	testutil.Eq(t, d["pages"], []any{})
	testutil.Eq(t, d["configError"], "dashboard.yaml: broken")
	testutil.Eq(t, serve(h, "GET", "/api/theme.css", nil, "").Code, 200)
}

// Without WithAuth there are no auth routes and no gate (pre-M4 behaviour).
func TestNoAuthServiceUnchanged(t *testing.T) {
	h := New(newFakeEngine(), fakeStore{cfg: testConfig()}, t.TempDir(), testStatic)
	for _, p := range gatedPaths {
		testutil.Eq(t, serve(h, "GET", p, nil, "").Code, 200)
	}
	testutil.Eq(t, serve(h, "GET", "/api/auth/me", nil, "").Code, 404)
}

func TestDashboardNoAuthAcknowledged(t *testing.T) {
	dash := func(h http.Handler) map[string]any {
		w := serve(h, "GET", "/api/dashboard", nil, "")
		testutil.Eq(t, w.Code, 200)
		var d map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &d)
		return d
	}
	svc := newAuthService(t, &authEnv{cfg: &config.AuthConfig{Mode: "none"}})
	h := New(newFakeEngine(), fakeStore{cfg: testConfig()}, t.TempDir(), testStatic, WithAuth(svc))
	d := dash(h)
	testutil.Eq(t, d["noAuth"], true)
	testutil.Eq(t, d["noAuthAcknowledged"], true)
	// Editing stays locked.
	edit := svc.Require(auth.RoleEditor, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	testutil.Eq(t, serve(edit, "GET", "/api/editor/x", nil, "").Code, 403)
	testutil.Eq(t, serve(edit, "PUT", "/api/editor/x", nil, "{}").Code, 403)

	// Without the entry: not acknowledged (banner shows).
	d = dash(newAuthServer(t, fakeStore{cfg: testConfig()}, &config.AuthConfig{}))
	testutil.Eq(t, d["noAuth"], true)
	testutil.Eq(t, d["noAuthAcknowledged"], false)
	// Sign-in configured, or no auth service at all: false.
	testutil.Eq(t, dash(newAuthServer(t, fakeStore{cfg: testConfig()}, loginAuth(true)))["noAuthAcknowledged"], false)
	testutil.Eq(t, dash(New(newFakeEngine(), fakeStore{cfg: testConfig()}, t.TempDir(), testStatic))["noAuthAcknowledged"], false)
}

// A load error that echoes a secret pasted into the config must not reach the
// UI, not even for signed-in users or without auth.
func TestConfigErrorRedactsSecrets(t *testing.T) {
	const sec = "cfg-SECRET-77"
	t.Setenv("EZDASH_SECRET_PASTED", sec)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ezdash.yaml"), []byte("default_interval: "+sec+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, loadErr := config.Load(dir)
	testutil.Require(t, loadErr != nil && strings.Contains(loadErr.Error(), sec), "premise: load error echoes the value: ", loadErr)
	for name, auth := range map[string]*config.AuthConfig{"none": {}, "login": loginAuth(true)} {
		h := newAuthServer(t, fakeStore{err: loadErr}, auth)
		var c *http.Cookie
		if name == "login" {
			c = loginCookie(t, h)
		}
		w := serve(h, "GET", "/api/dashboard", c, "")
		testutil.Require(t, !strings.Contains(w.Body.String(), sec), name, ": leaked: ", w.Body.String())
		testutil.Require(t, strings.Contains(w.Body.String(), "invalid duration"), name, ": ", w.Body.String())
	}
}

// TestGateOIDCRoutesPublic checks that the OIDC endpoints are reachable
// without a session (the login gate must not answer 401), while data routes
// stay closed.
func TestGateOIDCRoutesPublic(t *testing.T) {
	cfg := &config.AuthConfig{OIDC: &config.OIDCAuth{
		Issuer: "http://127.0.0.1:1", ClientID: "ezdash", Session: time.Hour,
		Scopes: []string{"openid"}, UsernameClaim: "preferred_username", GroupsClaim: "groups",
	}}
	h := newAuthServer(t, fakeStore{cfg: testConfig()}, cfg)
	// The provider is unreachable: the login handler answers, not the gate.
	testutil.Eq(t, serve(h, "GET", "/api/auth/oidc/login", nil, "").Code, http.StatusBadGateway)
	testutil.Eq(t, serve(h, "GET", "/api/auth/oidc/callback?state=x&code=y", nil, "").Code, http.StatusBadRequest)
	testutil.Eq(t, serve(h, "GET", "/api/dashboard", nil, "").Code, http.StatusUnauthorized)
	var me map[string]any
	_ = json.Unmarshal(serve(h, "GET", "/api/auth/me", nil, "").Body.Bytes(), &me)
	testutil.Eq(t, me["oidcEnabled"], true)
	testutil.Eq(t, me["authConfigured"], true)
}
