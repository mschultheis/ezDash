package oauth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

const (
	clientSecret = "s3cr&t/pw"
	appPassword  = "app-pw-123"
)

// fakeIdP is a token endpoint. answer decides the reply to each request;
// the default issues "tok-<n>" valid for expires seconds.
type fakeIdP struct {
	mu       sync.Mutex
	requests []url.Values
	auth     []string // Authorization header per request
	n        atomic.Int64
	expires  int
	delay    time.Duration
	answer   func(n int64, form url.Values) (int, string)
}

func (f *fakeIdP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	n := f.n.Add(1)
	f.mu.Lock()
	f.requests = append(f.requests, r.PostForm)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	f.mu.Unlock()
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	status, body := http.StatusOK, fmt.Sprintf(`{"access_token":"tok-%d","token_type":"Bearer","expires_in":%d}`, n, f.expires)
	if f.answer != nil {
		status, body = f.answer(n, r.PostForm)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func (f *fakeIdP) last() (url.Values, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1], f.auth[len(f.auth)-1]
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// env is the test environment: a secrets dir with token files and the
// fake IdP.
type env struct {
	idp *fakeIdP
	srv *httptest.Server
	dir string
	r   secrets.Resolver
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{idp: &fakeIdP{expires: 300}, dir: t.TempDir()}
	e.srv = httptest.NewServer(e.idp)
	t.Cleanup(e.srv.Close)
	vals := map[string]string{"EZDASH_SECRET_IDP": clientSecret, "EZDASH_SECRET_APP": appPassword}
	e.r = secrets.Resolver{Env: func(k string) (string, bool) { v, ok := vals[k]; return v, ok }, Dir: e.dir}
	return e
}

// file writes a token file and returns its ${file:...} reference.
func (e *env) file(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(e.dir, name)
	testutil.Require(t, os.WriteFile(p, []byte(content+"\n"), 0o600) == nil, "write")
	return "${file:" + p + "}"
}

func (e *env) fetcher(t *testing.T, o config.OAuth2) (*Fetcher, *fakeClock) {
	t.Helper()
	if o.TokenURL == "" {
		o.TokenURL = e.srv.URL + "/oauth2/token"
	}
	f, err := New("app", &o, e.r, 5*time.Second)
	testutil.Require(t, err == nil, err)
	clk := &fakeClock{t: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)}
	f.Now = clk.Now
	return f, clk
}

func classOf(t *testing.T, err error) *source.Error {
	t.Helper()
	var se *source.Error
	testutil.Require(t, errors.As(err, &se), "not a *source.Error: ", err)
	return se
}

var ctx = context.Background()

func TestClientCredentialsBasic(t *testing.T) {
	e := newEnv(t)
	f, _ := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "ez dash",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic, Scope: "read write",
		Audience: "https://app.example.com", Resource: "https://app.example.com/api"})
	tok, err := f.Token(ctx)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, tok, "tok-1")
	form, auth := e.idp.last()
	testutil.Eq(t, form.Get("grant_type"), "client_credentials")
	testutil.Eq(t, form.Get("scope"), "read write")
	testutil.Eq(t, form.Get("audience"), "https://app.example.com")
	testutil.Eq(t, form.Get("resource"), "https://app.example.com/api")
	testutil.Eq(t, form.Get("client_secret"), "")
	// RFC 6749 2.3.1: id and secret are form-urlencoded before Basic.
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("ez+dash:"+url.QueryEscape(clientSecret)))
	testutil.Eq(t, auth, want)
}

func TestClientCredentialsPostAndParams(t *testing.T) {
	e := newEnv(t)
	// authentik: username + app password as extra params.
	f, _ := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "ezdash",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthPost,
		Params: map[string]string{"username": "svc-ezdash", "password": "${EZDASH_SECRET_APP}", "empty": ""}})
	_, err := f.Token(ctx)
	testutil.Require(t, err == nil, err)
	form, auth := e.idp.last()
	testutil.Eq(t, auth, "")
	testutil.Eq(t, form.Get("client_id"), "ezdash")
	testutil.Eq(t, form.Get("client_secret"), clientSecret)
	testutil.Eq(t, form.Get("username"), "svc-ezdash")
	testutil.Eq(t, form.Get("password"), appPassword)
	_, sent := form["empty"]
	testutil.Require(t, !sent, "empty param sent")
}

func TestClientAssertionReadOnEveryRequest(t *testing.T) {
	e := newEnv(t)
	ref := e.file(t, "sa-token", "jwt-one")
	f, clk := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "ezdash",
		ClientAssertion: ref, ClientAuth: config.ClientAuthJWT})
	_, err := f.Token(ctx)
	testutil.Require(t, err == nil, err)
	form, auth := e.idp.last()
	testutil.Eq(t, auth, "")
	testutil.Eq(t, form.Get("client_assertion_type"), config.ClientAssertionType)
	testutil.Eq(t, form.Get("client_assertion"), "jwt-one")
	testutil.Eq(t, form.Get("client_id"), "ezdash")

	// The kubelet rotates the projected token; the next request reads the
	// new file content.
	e.file(t, "sa-token", "jwt-two")
	clk.Add(5 * time.Minute)
	_, err = f.Token(ctx)
	testutil.Require(t, err == nil, err)
	form, _ = e.idp.last()
	testutil.Eq(t, form.Get("client_assertion"), "jwt-two")
	testutil.Require(t, slicesContain(f.Secrets(), "jwt-two"), "assertion not redacted")
}

func TestTokenExchange(t *testing.T) {
	e := newEnv(t)
	ref := e.file(t, "subject", "subject-jwt")
	f, _ := e.fetcher(t, config.OAuth2{Grant: config.GrantTokenExchange, ClientID: "ezdash",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic, SubjectToken: ref,
		SubjectTokenType: config.TokenTypeJWT, RequestedTokenType: "urn:ietf:params:oauth:token-type:access_token"})
	e.idp.answer = func(n int64, _ url.Values) (int, string) {
		return 200, `{"access_token":"x-tok","issued_token_type":"urn:ietf:params:oauth:token-type:access_token","token_type":"Bearer","expires_in":"3600"}`
	}
	tok, err := f.Token(ctx)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, tok, "x-tok")
	form, auth := e.idp.last()
	testutil.Eq(t, form.Get("grant_type"), "urn:ietf:params:oauth:grant-type:token-exchange")
	testutil.Eq(t, form.Get("subject_token"), "subject-jwt")
	testutil.Eq(t, form.Get("subject_token_type"), "urn:ietf:params:oauth:token-type:jwt")
	testutil.Eq(t, form.Get("requested_token_type"), "urn:ietf:params:oauth:token-type:access_token")
	testutil.Require(t, strings.HasPrefix(auth, "Basic "), auth)
}

func TestJWTBearerGrant(t *testing.T) {
	e := newEnv(t)
	ref := e.file(t, "assertion", "grant-jwt")
	f, _ := e.fetcher(t, config.OAuth2{Grant: config.GrantJWTBearer, ClientID: "ezdash",
		ClientAuth: config.ClientAuthNone, Assertion: ref})
	_, err := f.Token(ctx)
	testutil.Require(t, err == nil, err)
	form, auth := e.idp.last()
	testutil.Eq(t, form.Get("grant_type"), "urn:ietf:params:oauth:grant-type:jwt-bearer")
	testutil.Eq(t, form.Get("assertion"), "grant-jwt")
	testutil.Eq(t, form.Get("client_id"), "ezdash")
	testutil.Eq(t, auth, "")
}

func TestTokenCachedAndRenewedBeforeExpiry(t *testing.T) {
	e := newEnv(t)
	e.idp.expires = 60
	f, clk := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
	for range 3 {
		tok, err := f.Token(ctx)
		testutil.Require(t, err == nil, err)
		testutil.Eq(t, tok, "tok-1")
	}
	// 60 s lifetime: renewed after 54 s (skew = lifetime/10), not before.
	clk.Add(53 * time.Second)
	tok, _ := f.Token(ctx)
	testutil.Eq(t, tok, "tok-1")
	clk.Add(time.Second)
	tok, _ = f.Token(ctx)
	testutil.Eq(t, tok, "tok-2")
	testutil.Eq(t, e.idp.n.Load(), int64(2))

	// Long lifetimes renew 30 s before expiry.
	e.idp.expires = 3600
	clk.Add(time.Hour)
	tok, _ = f.Token(ctx)
	testutil.Eq(t, tok, "tok-3")
	clk.Add(3569 * time.Second)
	tok, _ = f.Token(ctx)
	testutil.Eq(t, tok, "tok-3")
	clk.Add(time.Second)
	tok, _ = f.Token(ctx)
	testutil.Eq(t, tok, "tok-4")
}

func TestLifetimeWithoutExpiresInAndTTL(t *testing.T) {
	e := newEnv(t)
	e.idp.answer = func(n int64, _ url.Values) (int, string) {
		return 200, fmt.Sprintf(`{"access_token":"t%d","token_type":"bearer"}`, n)
	}
	f, clk := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
	_, _ = f.Token(ctx)
	clk.Add(4*time.Minute + 29*time.Second) // default 5 min, renewed 30 s early
	tok, _ := f.Token(ctx)
	testutil.Eq(t, tok, "t1")
	clk.Add(time.Second)
	tok, _ = f.Token(ctx)
	testutil.Eq(t, tok, "t2")

	// ttl caps a longer expires_in.
	e2 := newEnv(t)
	e2.idp.expires = 3600
	f2, clk2 := e2.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic, TTL: 2 * time.Minute})
	_, _ = f2.Token(ctx)
	clk2.Add(108 * time.Second) // 2 min - 12 s
	tok, _ = f2.Token(ctx)
	testutil.Eq(t, tok, "tok-2")
}

func TestSingleFlight(t *testing.T) {
	e := newEnv(t)
	e.idp.delay = 50 * time.Millisecond
	f, _ := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			tok, err := f.Token(ctx)
			if err != nil || tok != "tok-1" {
				t.Errorf("got %q, %v", tok, err)
			}
		})
	}
	wg.Wait()
	testutil.Eq(t, e.idp.n.Load(), int64(1))
}

func TestFailedRequestBacksOff(t *testing.T) {
	e := newEnv(t)
	fail := true
	e.idp.answer = func(n int64, _ url.Values) (int, string) {
		if fail {
			return 401, `{"error":"invalid_client","error_description":"Client authentication failed."}`
		}
		return 200, `{"access_token":"good","token_type":"Bearer","expires_in":300}`
	}
	f, clk := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
	_, err := f.Token(ctx)
	se := classOf(t, err)
	testutil.Eq(t, se.Class, source.ClassLogin)
	testutil.Eq(t, se.Msg, "oauth2 token request failed: HTTP 401 (invalid_client: Client authentication failed.)")
	testutil.Eq(t, se.Path, "/oauth2/token")

	// Within the backoff the error is repeated without a request.
	clk.Add(29 * time.Second)
	_, err2 := f.Token(ctx)
	testutil.Eq(t, err2, err)
	testutil.Eq(t, e.idp.n.Load(), int64(1))
	// 30 s, then 60 s, ... up to 10 min.
	clk.Add(time.Second)
	_, _ = f.Token(ctx)
	testutil.Eq(t, e.idp.n.Load(), int64(2))
	clk.Add(59 * time.Second)
	_, _ = f.Token(ctx)
	testutil.Eq(t, e.idp.n.Load(), int64(2))
	clk.Add(time.Second)
	fail = false
	tok, err := f.Token(ctx)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, tok, "good")
	testutil.Eq(t, backoff(1), 30*time.Second)
	testutil.Eq(t, backoff(5), 8*time.Minute)
	testutil.Eq(t, backoff(9), 10*time.Minute)
}

func TestUnreachableDoesNotBackOff(t *testing.T) {
	e := newEnv(t)
	f, _ := e.fetcher(t, config.OAuth2{TokenURL: "http://127.0.0.1:1/token", Grant: config.GrantClientCredentials,
		ClientID: "a", ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
	_, err := f.Token(ctx)
	se := classOf(t, err)
	testutil.Eq(t, se.Class, source.ClassUnreachable)
	testutil.Require(t, strings.HasPrefix(se.Msg, "oauth2 token endpoint: "), se.Msg)
	testutil.Require(t, !strings.Contains(se.Msg, "127.0.0.1"), se.Msg)
	testutil.Require(t, f.failUntil.IsZero(), "backed off")
}

func TestMissingTokenFileDoesNotBackOff(t *testing.T) {
	e := newEnv(t)
	f, _ := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
		ClientAssertion: "${file:" + filepath.Join(e.dir, "missing") + "}", ClientAuth: config.ClientAuthJWT})
	_, err := f.Token(ctx)
	se := classOf(t, err)
	testutil.Eq(t, se.Class, source.ClassLogin)
	testutil.Require(t, strings.Contains(se.Msg, "oauth2.client_assertion: secret reference"), se.Msg)
	testutil.Eq(t, e.idp.n.Load(), int64(0))
	testutil.Require(t, f.failUntil.IsZero(), "backed off")

	e.file(t, "missing", "   ")
	_, err = f.Token(ctx)
	testutil.Eq(t, classOf(t, err).Msg, "oauth2.client_assertion: empty")

	e.file(t, "missing", "jwt")
	_, err = f.Token(ctx)
	testutil.Require(t, err == nil, err)
}

func TestBadAnswers(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"html":        {200, "<html>login</html>", "oauth2 token answer is not JSON"},
		"no token":    {200, `{"token_type":"Bearer"}`, "oauth2 token answer has no access_token"},
		"dpop":        {200, `{"access_token":"x","token_type":"DPoP"}`, `oauth2 token type "DPoP" is not supported (only Bearer)`},
		"500 no json": {500, "oops", "oauth2 token request failed: HTTP 500"},
		"400 long": {400, `{"error":"invalid_request","error_description":"` + strings.Repeat("x", 300) + `"}`,
			"(invalid_request: " + strings.Repeat("x", 120) + "…)"},
		"control": {400, `{"error":"invalid_grant","error_description":"a\nb"}`, "(invalid_grant: a b)"},
	} {
		e := newEnv(t)
		e.idp.answer = func(int64, url.Values) (int, string) { return tc.status, tc.body }
		f, _ := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
			ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
		_, err := f.Token(ctx)
		se := classOf(t, err)
		testutil.Eq(t, se.Class, source.ClassLogin)
		if !strings.Contains(se.Msg, tc.want) {
			t.Errorf("%s: got %q, want %q", name, se.Msg, tc.want)
		}
	}
}

func TestSecretsRedactedFromErrors(t *testing.T) {
	e := newEnv(t)
	ref := e.file(t, "subject", "subject-jwt-value")
	e.idp.answer = func(_ int64, form url.Values) (int, string) {
		// A token endpoint that echoes what it got (seen in the wild).
		return 400, `{"error":"invalid_grant","error_description":"bad ` + form.Get("subject_token") + ` for ` +
			form.Get("password") + `"}`
	}
	f, _ := e.fetcher(t, config.OAuth2{Grant: config.GrantTokenExchange, ClientID: "a",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic, SubjectToken: ref,
		SubjectTokenType: config.TokenTypeJWT, Params: map[string]string{"password": "${EZDASH_SECRET_APP}"}})
	tr := &source.Trace{}
	_, err := f.Token(source.WithTrace(ctx, tr))
	testutil.Require(t, err != nil, "no error")
	for _, leak := range []string{"subject-jwt-value", appPassword} {
		testutil.Require(t, !strings.Contains(err.Error(), leak), "leak in error: ", err)
	}
	testutil.Eq(t, len(tr.Steps), 1)
	st := tr.Steps[0]
	testutil.Eq(t, st.Kind, source.StepLogin)
	testutil.Eq(t, st.Path, "/oauth2/token")
	testutil.Eq(t, st.Status, 400)
	testutil.Eq(t, st.ErrorClass, source.ClassLogin)
	testutil.Require(t, !strings.Contains(st.Error, "subject-jwt-value"), st.Error)

	// A successful step never shows the token.
	e.idp.answer = nil
	f, _ = e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
	tr = &source.Trace{}
	tok, err := f.Token(source.WithTrace(ctx, tr))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, tr.Steps[0].Result, "access token received")
	for _, s := range []string{clientSecret, url.QueryEscape(clientSecret), tok} {
		testutil.Require(t, slicesContain(f.Secrets(), s), "not in redaction list: ", s)
	}
	testutil.Eq(t, f.redact("Bearer "+tok+" and "+clientSecret), "Bearer *** and ***")
}

func TestRejectAndAccept(t *testing.T) {
	e := newEnv(t)
	f, clk := e.fetcher(t, config.OAuth2{Grant: config.GrantClientCredentials, ClientID: "a",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
	rejectErr := source.ClassifyStatus(401, "/api")

	// A fresh token that is rejected is final and backs off.
	tok, _ := f.Token(ctx)
	testutil.Require(t, f.Reject(tok, rejectErr), "fresh token rejection not final")
	_, err := f.Token(ctx)
	testutil.Eq(t, err, error(rejectErr))
	testutil.Eq(t, e.idp.n.Load(), int64(1))

	// After the backoff, a token that worked and is then rejected is
	// replaced right away.
	clk.Add(30 * time.Second)
	tok, _ = f.Token(ctx)
	testutil.Eq(t, tok, "tok-2")
	f.Accept(tok)
	testutil.Require(t, !f.Reject(tok, rejectErr), "proven token rejection final")
	tok, _ = f.Token(ctx)
	testutil.Eq(t, tok, "tok-3")
	// A stale token (already replaced) changes nothing.
	testutil.Require(t, !f.Reject("tok-2", rejectErr), "stale rejection final")
	tok2, _ := f.Token(ctx)
	testutil.Eq(t, tok2, "tok-3")

	f.Close()
	_, err = f.Token(ctx)
	testutil.Eq(t, classOf(t, err).Msg, "oauth2: source closed")
}

func TestNoRedirects(t *testing.T) {
	e := newEnv(t)
	target := &fakeIdP{expires: 300}
	ts := httptest.NewServer(target)
	defer ts.Close()
	redir := httptest.NewServer(http.RedirectHandler(ts.URL+"/token", http.StatusTemporaryRedirect))
	defer redir.Close()
	f, _ := e.fetcher(t, config.OAuth2{TokenURL: redir.URL + "/token", Grant: config.GrantClientCredentials,
		ClientID: "a", ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic})
	_, err := f.Token(ctx)
	testutil.Eq(t, classOf(t, err).Msg, "oauth2 token request failed: HTTP 307")
	testutil.Eq(t, target.n.Load(), int64(0))
}

func slicesContain(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
