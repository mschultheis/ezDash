package httpjson

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

const idpSecret = "fake"

// fakeOAuth is an identity provider (/token) plus an API (/api/...) that
// accepts only tokens it issued and has not revoked.
type fakeOAuth struct {
	mu      sync.Mutex
	issued  int
	valid   map[string]bool
	queries int
	authz   string // Authorization header of the last query
	// answer, if set, replaces the API answer for an accepted token.
	answer func(w http.ResponseWriter) bool
}

func (f *fakeOAuth) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		user, pw, _ := r.BasicAuth()
		if user != "ezdash" || pw != idpSecret || r.FormValue("grant_type") != "client_credentials" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		f.mu.Lock()
		f.issued++
		tok := fmt.Sprintf("at-%d", f.issued)
		f.valid[tok] = true
		f.mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":300}`, tok)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.queries++
		f.authz = r.Header.Get("Authorization")
		tok, ok := strings.CutPrefix(f.authz, "Bearer ")
		if !ok || !f.valid[tok] {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if f.answer != nil && f.answer(w) {
			return
		}
		_, _ = fmt.Fprintf(w, `{"n":1,"echo":%q}`, tok)
	})
	return mux
}

func (f *fakeOAuth) revokeAll() {
	f.mu.Lock()
	clear(f.valid)
	f.mu.Unlock()
}

func (f *fakeOAuth) counts() (issued, queries int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.issued, f.queries
}

func oauthClient(t *testing.T, f *fakeOAuth) *Client {
	t.Helper()
	f.valid = map[string]bool{}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "app", URL: srv.URL, OAuth2: &config.OAuth2{
		TokenURL: srv.URL + "/token", Grant: config.GrantClientCredentials, ClientID: "ezdash",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthBasic}},
		map[string]string{"EZDASH_SECRET_IDP": idpSecret})
	return c
}

func TestOAuthBearerQuery(t *testing.T) {
	f := &fakeOAuth{}
	c := oauthClient(t, f)
	for _, p := range []string{"/api/a", "/api/b"} {
		res, err := c.Query(context.Background(), p+" $.n")
		testutil.Require(t, err == nil, err)
		testutil.Eq(t, *res.Samples[0].Value, 1.0)
	}
	issued, queries := f.counts()
	testutil.Eq(t, issued, 1)
	testutil.Eq(t, queries, 2)
	testutil.Eq(t, f.authz, "Bearer at-1")

	// The token is redacted from texts the API echoes.
	res, err := c.Query(context.Background(), "/api/c $.echo")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, res.Texts, []string{"***"})
}

func TestOAuthRefreshOnceOn401(t *testing.T) {
	f := &fakeOAuth{}
	c := oauthClient(t, f)
	_, err := c.Query(context.Background(), "/api/a $.n")
	testutil.Require(t, err == nil, err)
	// The IdP revokes the token: one new token, one retry, success.
	f.revokeAll()
	_, err = c.Query(context.Background(), "/api/b $.n")
	testutil.Require(t, err == nil, err)
	issued, queries := f.counts()
	testutil.Eq(t, issued, 2)
	testutil.Eq(t, queries, 3)

	// Every token rejected from now on: one new token, one retry, then 401.
	f.mu.Lock()
	f.answer = func(w http.ResponseWriter) bool { w.WriteHeader(http.StatusUnauthorized); return true }
	f.mu.Unlock()
	_, err = c.Query(context.Background(), "/api/x $.n")
	testutil.Eq(t, classOf(t, err).Class, source.ClassAuth)
	issued, queries = f.counts()
	testutil.Eq(t, issued, 3)
	testutil.Eq(t, queries, 5)
	// The new token was never accepted: no further token request until the
	// backoff ends.
	_, err = c.Query(context.Background(), "/api/y $.n")
	testutil.Eq(t, classOf(t, err).Class, source.ClassAuth)
	issued, _ = f.counts()
	testutil.Eq(t, issued, 3)
}

func TestOAuthForbiddenKeepsToken(t *testing.T) {
	f := &fakeOAuth{}
	c := oauthClient(t, f)
	f.answer = func(w http.ResponseWriter) bool { w.WriteHeader(http.StatusForbidden); return true }
	_, err := c.Query(context.Background(), "/api/a $.n")
	testutil.Eq(t, classOf(t, err).Class, source.ClassForbidden)
	_, err = c.Query(context.Background(), "/api/b $.n")
	testutil.Eq(t, classOf(t, err).Class, source.ClassForbidden)
	issued, _ := f.counts()
	testutil.Eq(t, issued, 1)
}

func TestOAuthWrongSecretTrace(t *testing.T) {
	f := &fakeOAuth{valid: map[string]bool{}}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "app", URL: srv.URL, OAuth2: &config.OAuth2{
		TokenURL: srv.URL + "/token", Grant: config.GrantClientCredentials, ClientID: "ezdash",
		ClientSecret: "${EZDASH_SECRET_IDP}", ClientAuth: config.ClientAuthPost}},
		map[string]string{"EZDASH_SECRET_IDP": "wrong-secret"})
	tr := &source.Trace{}
	_, err := c.Query(source.WithTrace(context.Background(), tr), "/api/a $.n")
	se := classOf(t, err)
	testutil.Eq(t, se.Class, source.ClassLogin)
	testutil.Eq(t, se.Msg, "oauth2 token request failed: HTTP 401 (invalid_client)")
	testutil.Eq(t, len(tr.Steps), 1)
	testutil.Eq(t, tr.Steps[0].Kind, source.StepLogin)
	testutil.Eq(t, tr.Steps[0].Path, "/token")
	_, queries := f.counts()
	testutil.Eq(t, queries, 0)
}

func TestOAuthClose(t *testing.T) {
	f := &fakeOAuth{}
	c := oauthClient(t, f)
	testutil.Require(t, c.Close() == nil, "close")
	_, err := c.fetch(context.Background(), "/api/a")
	testutil.Eq(t, classOf(t, err).Class, source.ClassLogin)
}
