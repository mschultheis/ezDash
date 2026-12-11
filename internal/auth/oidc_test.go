package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	. "github.com/mschultheis/ezdash/internal/testutil"
)

// fakeIdP is a minimal OpenID provider: discovery, JWKS, authorization
// (simulated by authorize), token endpoint with PKCE check, and userinfo.
type fakeIdP struct {
	t      *testing.T
	srv    *httptest.Server
	key    *rsa.PrivateKey
	signer *rsa.PrivateKey // signs ID tokens; key unless a test swaps it
	now    func() time.Time
	secret string

	mu       sync.Mutex
	codes    map[string]fakeCode
	claims   map[string]any // ID token claims for the next code
	userinfo map[string]any // nil: userinfo answers 401
	mutate   func(map[string]any)
	tokenHit int
}

type fakeCode struct{ challenge, nonce, redirect string }

func newFakeIdP(t *testing.T, now func() time.Time) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{t: t, key: key, signer: key, now: now, secret: "topsecret", codes: map[string]fakeCode{},
		claims: map[string]any{"sub": "u-1", "preferred_username": "alice", "groups": []any{"admins", "users"}}}
	m := http.NewServeMux()
	m.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                f.srv.URL,
			"authorization_endpoint":                f.srv.URL + "/authorize",
			"token_endpoint":                        f.srv.URL + "/token",
			"jwks_uri":                              f.srv.URL + "/jwks",
			"userinfo_endpoint":                     f.srv.URL + "/userinfo",
			"end_session_endpoint":                  f.srv.URL + "/logout",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	m.HandleFunc("GET /jwks", func(w http.ResponseWriter, r *http.Request) {
		pub := f.key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes()),
		}}})
	})
	m.HandleFunc("POST /token", f.token)
	m.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		ui := f.userinfo
		f.mu.Unlock()
		if ui == nil || r.Header.Get("Authorization") != "Bearer at-1" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ui)
	})
	f.srv = httptest.NewServer(m)
	t.Cleanup(f.srv.Close)
	return f
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (f *fakeIdP) token(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenHit++
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", 400)
		return
	}
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != "ezdash" || secret != f.secret {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
		return
	}
	c, ok := f.codes[r.PostForm.Get("code")]
	delete(f.codes, r.PostForm.Get("code"))
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !ok || b64(sum[:]) != c.challenge || r.PostForm.Get("redirect_uri") != c.redirect {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	now := f.now()
	cl := map[string]any{"iss": f.srv.URL, "aud": "ezdash", "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "nonce": c.nonce}
	for k, v := range f.claims {
		cl[k] = v
	}
	if f.mutate != nil {
		f.mutate(cl)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-1", "token_type": "Bearer", "expires_in": 300,
		"id_token": f.sign(cl)})
}

// sign returns an RS256 JWT of cl.
func (f *fakeIdP) sign(cl map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "k1"})
	p, _ := json.Marshal(cl)
	in := b64(h) + "." + b64(p)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.signer, crypto.SHA256, sum[:])
	if err != nil {
		f.t.Fatal(err)
	}
	return in + "." + b64(sig)
}

// authorize plays the provider's authorization step for the redirect loc
// (the user signs in and consents) and returns code and state.
func (f *fakeIdP) authorize(t *testing.T, loc string) (code, state string) {
	t.Helper()
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	Eq(t, u.Scheme+"://"+u.Host+u.Path, f.srv.URL+"/authorize")
	q := u.Query()
	Eq(t, q.Get("response_type"), "code")
	Eq(t, q.Get("client_id"), "ezdash")
	Eq(t, q.Get("code_challenge_method"), "S256")
	Require(t, q.Get("code_challenge") != "", "no PKCE challenge")
	Require(t, q.Get("nonce") != "", "no nonce")
	Require(t, q.Get("state") != "", "no state")
	Require(t, strings.Contains(q.Get("scope"), "openid"), "scope without openid: ", q.Get("scope"))
	f.mu.Lock()
	defer f.mu.Unlock()
	code = "code-" + q.Get("state")[:8]
	f.codes[code] = fakeCode{challenge: q.Get("code_challenge"), nonce: q.Get("nonce"), redirect: q.Get("redirect_uri")}
	return code, q.Get("state")
}

const testRedirect = "https://dash.example.com/api/auth/oidc/callback"

func oidcCfg(issuer string) *config.AuthConfig {
	return &config.AuthConfig{
		OIDC: &config.OIDCAuth{
			Issuer:        issuer,
			ClientID:      "ezdash",
			ClientSecret:  "${EZDASH_SECRET_OIDC}",
			RedirectURL:   testRedirect,
			Scopes:        []string{"openid", "profile", "email", "groups"},
			UsernameClaim: "preferred_username",
			GroupsClaim:   "groups",
			ButtonLabel:   "authentik",
			Session:       24 * time.Hour,
		},
		Editors: config.Editors{Users: []string{"carol"}, Groups: []string{"admins"}},
	}
}

func oidcFixture(t *testing.T) (*fixture, *fakeIdP, http.Handler) {
	t.Helper()
	f := newFixture(t, nil)
	idp := newFakeIdP(t, f.now)
	f.mu.Lock()
	f.cfg = oidcCfg(idp.srv.URL)
	f.env["EZDASH_SECRET_OIDC"] = "topsecret"
	f.mu.Unlock()
	m := http.NewServeMux()
	m.Handle("GET /api/auth/me", f.svc.MeHandler())
	m.Handle("POST /api/auth/logout", f.svc.LogoutHandler())
	m.Handle("GET "+OIDCLoginPath, f.svc.OIDCLoginHandler())
	m.Handle("GET "+config.OIDCCallbackPath, f.svc.OIDCCallbackHandler())
	return f, idp, m
}

func cookieNamed(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// startLogin runs the login redirect and the provider step; it returns the
// state cookie, code and state for the callback.
func startLogin(t *testing.T, h http.Handler, idp *fakeIdP) (*http.Cookie, string, string) {
	t.Helper()
	w := do(h, "GET", OIDCLoginPath, "192.168.1.5:5000", "", nil)
	Eq(t, w.Code, http.StatusFound)
	sc := cookieNamed(w, oidcStateCookie)
	Require(t, sc != nil, "no state cookie")
	Require(t, sc.HttpOnly && sc.SameSite == http.SameSiteLaxMode && sc.Secure, "state cookie flags: ", sc)
	Require(t, sc.MaxAge > 0 && sc.MaxAge <= 600, "state cookie TTL: ", sc.MaxAge)
	code, state := idp.authorize(t, w.Header().Get("Location"))
	return sc, code, state
}

func callback(h http.Handler, sc *http.Cookie, code, state string) *httptest.ResponseRecorder {
	return do(h, "GET", config.OIDCCallbackPath+"?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state), "192.168.1.5:5000", "", sc)
}

func TestOIDCHappyPath(t *testing.T) {
	_, idp, h := oidcFixture(t)
	sc, code, state := startLogin(t, h, idp)
	w := callback(h, sc, code, state)
	Eq(t, w.Code, http.StatusFound)
	Eq(t, w.Header().Get("Location"), "/")
	cleared := cookieNamed(w, oidcStateCookie)
	Require(t, cleared != nil && cleared.MaxAge < 0, "state cookie not cleared")
	c := sessionCookie(t, w)
	Require(t, c.HttpOnly && c.Secure && c.SameSite == http.SameSiteLaxMode, "session cookie flags: ", c)
	Eq(t, c.MaxAge, int((24 * time.Hour).Seconds()))
	m := me(t, h, c)
	Eq(t, m.User, "alice")
	Eq(t, m.Method, "oidc")
	Eq(t, m.Role, "editor") // group admins
	Require(t, m.CSRF != "", "no csrf token")

	// The code is single-use: replaying the callback fails.
	Eq(t, callback(h, sc, code, state).Code, http.StatusUnauthorized)
}

func TestOIDCMeAdvertises(t *testing.T) {
	_, _, h := oidcFixture(t)
	w := do(h, "GET", "/api/auth/me", "192.168.1.5:5000", "", nil)
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	Eq(t, body["oidcEnabled"], true)
	Eq(t, body["oidcLabel"], "authentik")
	Eq(t, body["loginEnabled"], false)
	Eq(t, body["authConfigured"], true)
	Eq(t, body["role"], "none")
}

func TestOIDCEditorMapping(t *testing.T) {
	cases := []struct {
		name   string
		claims map[string]any
		role   string
	}{
		{"viewer", map[string]any{"preferred_username": "bob", "groups": []any{"users"}}, "viewer"},
		{"editor by user", map[string]any{"preferred_username": "carol"}, "editor"},
		{"editor by group string", map[string]any{"preferred_username": "dave", "groups": "users, admins"}, "editor"},
		{"no groups", map[string]any{"preferred_username": "erin"}, "viewer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, idp, h := oidcFixture(t)
			idp.claims = map[string]any{"sub": "u-2"}
			for k, v := range tc.claims {
				idp.claims[k] = v
			}
			sc, code, state := startLogin(t, h, idp)
			w := callback(h, sc, code, state)
			Eq(t, w.Code, http.StatusFound)
			Eq(t, me(t, h, sessionCookie(t, w)).Role, tc.role)
		})
	}
}

func TestOIDCEditorsChangeApplies(t *testing.T) {
	f, idp, h := oidcFixture(t)
	sc, code, state := startLogin(t, h, idp)
	c := sessionCookie(t, callback(h, sc, code, state))
	Eq(t, me(t, h, c).Role, "editor")
	f.mu.Lock()
	f.cfg.Editors.Groups = []string{"other"}
	f.mu.Unlock()
	Eq(t, me(t, h, c).Role, "viewer") // groups live in the cookie, the role is decided per request
}

func TestOIDCNestedGroupsClaim(t *testing.T) {
	f, idp, h := oidcFixture(t)
	f.mu.Lock()
	f.cfg.OIDC.GroupsClaim = "realm_access.roles"
	f.mu.Unlock()
	idp.claims = map[string]any{"sub": "u-3", "preferred_username": "kim",
		"realm_access": map[string]any{"roles": []any{"admins"}}}
	sc, code, state := startLogin(t, h, idp)
	Eq(t, me(t, h, sessionCookie(t, callback(h, sc, code, state))).Role, "editor")
}

func TestOIDCUserinfoFallback(t *testing.T) {
	_, idp, h := oidcFixture(t)
	idp.claims = map[string]any{"sub": "u-4"} // minimal ID token
	idp.userinfo = map[string]any{"sub": "u-4", "preferred_username": "lee", "groups": []any{"admins"}}
	sc, code, state := startLogin(t, h, idp)
	m := me(t, h, sessionCookie(t, callback(h, sc, code, state)))
	Eq(t, m.User, "lee")
	Eq(t, m.Role, "editor")
}

func TestOIDCUserinfoSubjectMismatch(t *testing.T) {
	_, idp, h := oidcFixture(t)
	idp.claims = map[string]any{"sub": "u-4"}
	idp.userinfo = map[string]any{"sub": "someone-else", "preferred_username": "mallory"}
	sc, code, state := startLogin(t, h, idp)
	w := callback(h, sc, code, state)
	Eq(t, w.Code, http.StatusUnauthorized) // no username after ignoring userinfo
	Require(t, cookieNamed(w, cookieName) == nil, "session issued")
}

func TestOIDCBadState(t *testing.T) {
	_, idp, h := oidcFixture(t)
	sc, code, _ := startLogin(t, h, idp)
	cases := map[string]*httptest.ResponseRecorder{
		"wrong state":     callback(h, sc, code, "forged"),
		"missing cookie":  callback(h, nil, code, "x"),
		"tampered cookie": callback(h, &http.Cookie{Name: oidcStateCookie, Value: "e30." + b64(make([]byte, 32))}, code, "x"),
	}
	for name, w := range cases {
		Eq(t, w.Code, http.StatusBadRequest)
		Require(t, cookieNamed(w, cookieName) == nil, name, ": session issued")
	}
	Eq(t, idp.tokenHit, 0) // nothing reached the provider
}

func TestOIDCStateExpires(t *testing.T) {
	f, idp, h := oidcFixture(t)
	sc, code, state := startLogin(t, h, idp)
	f.advance(11 * time.Minute)
	Eq(t, callback(h, sc, code, state).Code, http.StatusBadRequest)
}

func TestOIDCTokenRejected(t *testing.T) {
	cases := map[string]func(f *fixture, idp *fakeIdP){
		"bad nonce": func(_ *fixture, idp *fakeIdP) { idp.mutate = func(c map[string]any) { c["nonce"] = "other" } },
		"wrong aud": func(_ *fixture, idp *fakeIdP) { idp.mutate = func(c map[string]any) { c["aud"] = "someone-else" } },
		"wrong issuer": func(_ *fixture, idp *fakeIdP) {
			idp.mutate = func(c map[string]any) { c["iss"] = "https://evil.example.com" }
		},
		"expired token": func(f *fixture, idp *fakeIdP) {
			idp.mutate = func(c map[string]any) { c["exp"] = f.now().Add(-time.Minute).Unix() }
		},
		"bad signature": func(_ *fixture, idp *fakeIdP) {
			k, _ := rsa.GenerateKey(rand.Reader, 2048)
			idp.signer = k
		},
		"no username":    func(_ *fixture, idp *fakeIdP) { idp.claims = map[string]any{"sub": "u-5"} },
		"wrong secret":   func(f *fixture, _ *fakeIdP) { f.env["EZDASH_SECRET_OIDC"] = "nope" },
		"provider error": nil,
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			f, idp, h := oidcFixture(t)
			if setup != nil {
				f.mu.Lock()
				setup(f, idp)
				f.mu.Unlock()
			}
			sc, code, state := startLogin(t, h, idp)
			var w *httptest.ResponseRecorder
			if setup == nil {
				w = do(h, "GET", config.OIDCCallbackPath+"?error=access_denied&state="+state, "192.168.1.5:5000", "", sc)
			} else {
				w = callback(h, sc, code, state)
			}
			Eq(t, w.Code, http.StatusUnauthorized)
			Require(t, cookieNamed(w, cookieName) == nil, "session issued")
			Require(t, !strings.Contains(w.Body.String(), "topsecret"), "page leaks the secret")
		})
	}
}

func TestOIDCSessionTamperAndExpiry(t *testing.T) {
	f, idp, h := oidcFixture(t)
	idp.claims = map[string]any{"sub": "u-6", "preferred_username": "bob", "groups": []any{"users"}}
	sc, code, state := startLogin(t, h, idp)
	c := sessionCookie(t, callback(h, sc, code, state))
	Eq(t, me(t, h, c).Role, "viewer")

	// Adding a group to the payload breaks the signature.
	payload, sig, _ := strings.Cut(c.Value, ".")
	raw, _ := base64.RawURLEncoding.DecodeString(payload)
	var cl claims
	_ = json.Unmarshal(raw, &cl)
	cl.G = append(cl.G, "admins")
	raw, _ = json.Marshal(cl)
	forged := &http.Cookie{Name: cookieName, Value: b64(raw) + "." + sig}
	Eq(t, me(t, h, forged).Role, "none")

	// An OIDC cookie is not accepted once OIDC is switched to another client.
	f.mu.Lock()
	f.cfg.OIDC.ClientID = "other"
	f.mu.Unlock()
	Eq(t, me(t, h, c).Role, "none")
	f.mu.Lock()
	f.cfg.OIDC.ClientID = "ezdash"
	f.mu.Unlock()
	Eq(t, me(t, h, c).Role, "viewer")

	f.advance(24*time.Hour + time.Second)
	Eq(t, me(t, h, c).Role, "none")
}

func TestOIDCCookieNotALoginCookie(t *testing.T) {
	// With both login and OIDC configured, an OIDC session stays an OIDC
	// principal (role from editors), never the built-in editor account.
	f, idp, h := oidcFixture(t)
	f.mu.Lock()
	f.cfg.Login = loginCfg().Login
	f.mu.Unlock()
	idp.claims = map[string]any{"sub": "u-7", "preferred_username": "admin"}
	sc, code, state := startLogin(t, h, idp)
	m := me(t, h, sessionCookie(t, callback(h, sc, code, state)))
	Eq(t, m.Method, "oidc")
	Eq(t, m.Role, "viewer")
}

func TestOIDCManyGroupsFitCookie(t *testing.T) {
	_, idp, h := oidcFixture(t)
	var groups []any
	for i := 0; i < 200; i++ {
		groups = append(groups, "some-rather-long-group-name-"+strings.Repeat("x", 10)+string(rune('a'+i%26)))
	}
	groups = append(groups, "admins")
	idp.claims = map[string]any{"sub": "u-8", "preferred_username": "zoe", "groups": groups}
	sc, code, state := startLogin(t, h, idp)
	w := callback(h, sc, code, state)
	Eq(t, w.Code, http.StatusFound)
	c := sessionCookie(t, w)
	Require(t, len(c.Value) <= maxCookieLen, "cookie too long: ", len(c.Value))
	Eq(t, me(t, h, c).Role, "editor")
}

func TestOIDCLogout(t *testing.T) {
	_, idp, h := oidcFixture(t)
	sc, code, state := startLogin(t, h, idp)
	cw := callback(h, sc, code, state)
	c := sessionCookie(t, cw)
	Require(t, cookieNamed(cw, oidcHintCookie) == nil, "hint cookie without provider_logout")
	csrf := me(t, h, c).CSRF

	w := do(h, "POST", "/api/auth/logout", "192.168.1.5:5000", "{}", c, "X-CSRF-Token", csrf)
	Eq(t, w.Code, http.StatusNoContent)
	cl := cookieNamed(w, cookieName)
	Require(t, cl != nil && cl.MaxAge < 0, "session cookie not cleared")
}

func TestOIDCProviderLogout(t *testing.T) {
	f, idp, h := oidcFixture(t)
	f.mu.Lock()
	f.cfg.OIDC.ProviderLogout = true
	f.mu.Unlock()
	sc, code, state := startLogin(t, h, idp)
	cw := callback(h, sc, code, state)
	c := sessionCookie(t, cw)
	hint := cookieNamed(cw, oidcHintCookie)
	Require(t, hint != nil, "no id_token_hint cookie")
	Require(t, hint.HttpOnly && hint.Secure && hint.SameSite == http.SameSiteStrictMode && hint.Path == "/api/auth/logout",
		"hint cookie flags: ", hint)
	csrf := me(t, h, c).CSRF

	logout := func(cookies ...*http.Cookie) (*httptest.ResponseRecorder, url.Values) {
		r := httptest.NewRequest("POST", "/api/auth/logout", strings.NewReader("{}"))
		r.RemoteAddr = "192.168.1.5:5000"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		for _, ck := range cookies {
			r.AddCookie(ck)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		Eq(t, w.Code, http.StatusOK)
		var body struct{ Redirect string }
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		u, err := url.Parse(body.Redirect)
		Require(t, err == nil, err)
		Eq(t, u.Scheme+"://"+u.Host+u.Path, idp.srv.URL+"/logout")
		return w, u.Query()
	}

	w, q := logout(c, hint)
	Eq(t, q.Get("client_id"), "ezdash")
	Eq(t, q.Get("id_token_hint"), hint.Value)
	Eq(t, q.Get("post_logout_redirect_uri"), "https://dash.example.com/")
	cleared := cookieNamed(w, oidcHintCookie)
	Require(t, cleared != nil && cleared.MaxAge < 0, "hint cookie not cleared")

	// Without a hint (or with garbage) the post-logout redirect is left out:
	// providers such as authentik refuse it without id_token_hint.
	_, q = logout(c)
	Eq(t, q.Get("id_token_hint"), "")
	Eq(t, q.Get("post_logout_redirect_uri"), "")
	_, q = logout(c, &http.Cookie{Name: oidcHintCookie, Value: "not a jwt"})
	Eq(t, q.Get("id_token_hint"), "")
}

func TestOIDCNotConfigured(t *testing.T) {
	f := loginFixture(t)
	h := http.NewServeMux()
	h.Handle("GET "+OIDCLoginPath, f.svc.OIDCLoginHandler())
	h.Handle("GET "+config.OIDCCallbackPath, f.svc.OIDCCallbackHandler())
	Eq(t, do(h, "GET", OIDCLoginPath, "192.168.1.5:5000", "", nil).Code, http.StatusNotFound)
	Eq(t, do(h, "GET", config.OIDCCallbackPath, "192.168.1.5:5000", "", nil).Code, http.StatusNotFound)
}

func TestOIDCProviderDown(t *testing.T) {
	f, idp, h := oidcFixture(t)
	idp.srv.Close()
	w := do(h, "GET", OIDCLoginPath, "192.168.1.5:5000", "", nil)
	Eq(t, w.Code, http.StatusBadGateway)
	Require(t, cookieNamed(w, oidcStateCookie) == nil, "state cookie set")
	_ = f
}

func TestOIDCDerivedRedirect(t *testing.T) {
	f, idp, h := oidcFixture(t)
	f.mu.Lock()
	f.cfg.OIDC.RedirectURL = ""
	f.mu.Unlock()
	// httptest requests have Host example.com.
	w := do(h, "GET", OIDCLoginPath, "192.168.1.5:5000", "", nil, "X-Forwarded-Proto", "https")
	Eq(t, w.Code, http.StatusFound)
	u, _ := url.Parse(w.Header().Get("Location"))
	Eq(t, u.Query().Get("redirect_uri"), "https://example.com/api/auth/oidc/callback")
	_ = idp
}

func TestBasePath(t *testing.T) {
	Eq(t, basePath("https://d.example.com/api/auth/oidc/callback"), "/")
	Eq(t, basePath("https://d.example.com/dash/api/auth/oidc/callback"), "/dash/")
	Eq(t, basePath("https://d.example.com//evil.example.com/api/auth/oidc/callback"), "/")
	Eq(t, basePath(`https://d.example.com/\evil.example.com/api/auth/oidc/callback`), "/")
	Eq(t, basePath("https://d.example.com/%5Cevil.example.com/api/auth/oidc/callback"), "/")
}
