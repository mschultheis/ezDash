package httpjson

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

const loginPW = "pw&s3cret"

// fakeAuth is a service that exchanges a password for a session id and
// accepts queries only with the current one (like Pi-hole v6).
type fakeAuth struct {
	mu        sync.Mutex
	sid       string // current valid session id, "" = none
	n         int    // issued sessions
	logins    int
	queries   int
	logouts   []string // sids sent with a logout
	loginBody string   // body of the last login
	loginCT   string   // Content-Type of the last login

	loginAnswer func(w http.ResponseWriter) bool // optional override; true = handled
	queryAnswer func(w http.ResponseWriter) bool // optional override
	sidOf       func(r *http.Request) string     // where queries send the sid
}

func (f *fakeAuth) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.URL.Path == "/api/auth" && r.Method == http.MethodDelete:
			f.logouts = append(f.logouts, r.Header.Get("X-FTL-SID"))
			if r.Header.Get("X-FTL-SID") == f.sid {
				f.sid = ""
			}
		case r.URL.Path == "/api/auth" || r.URL.Path == "/webapi/auth.cgi":
			f.logins++
			b, _ := io.ReadAll(r.Body)
			f.loginBody, f.loginCT = string(b), r.Header.Get("Content-Type")
			if f.loginAnswer != nil && f.loginAnswer(w) {
				return
			}
			pw := r.URL.Query().Get("passwd")
			if pw == "" {
				pw = strings.TrimSuffix(strings.TrimPrefix(f.loginBody, `{"password":"`), `"}`)
			}
			if pw != loginPW {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			f.n++
			f.sid = fmt.Sprintf("SID-%d-xyz", f.n)
			fmt.Fprintf(w, `{"session":{"valid":true,"sid":%q}}`, f.sid)
		default:
			f.queries++
			if f.queryAnswer != nil && f.queryAnswer(w) {
				return
			}
			sid := r.Header.Get("X-FTL-SID")
			if f.sidOf != nil {
				sid = f.sidOf(r)
			}
			if sid == "" || sid != f.sid {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprintf(w, `{"n":%d,"path":%q}`, f.n, r.URL.Path)
		}
	})
}

func (f *fakeAuth) counts() (logins, queries int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.logins, f.queries
}

// piholeLogin is the Pi-hole v6 login block.
func piholeLogin() *config.LoginOptions {
	return &config.LoginOptions{Path: "/api/auth", Method: "POST",
		Body:    `{"password":"${EZDASH_SECRET_PW}"}`,
		Headers: map[string]string{"Content-Type": "application/json"},
		Session: "$.session.sid", SendAs: config.LoginSendAs{Header: "X-FTL-SID"}}
}

// fakeClock is a settable clock.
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

// loginClient starts the fake service and a client with login lo.
func loginClient(t *testing.T, f *fakeAuth, lo *config.LoginOptions) (*Client, *fakeClock) {
	t.Helper()
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{Name: "ph", URL: srv.URL, Login: lo},
		map[string]string{"EZDASH_SECRET_PW": loginPW})
	clk := &fakeClock{t: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
	c.now = clk.Now
	return c, clk
}

func classOf(t *testing.T, err error) *source.Error {
	t.Helper()
	var se *source.Error
	testutil.Require(t, errors.As(err, &se), "not a *source.Error: ", err)
	return se
}

func TestLoginThenQuery(t *testing.T) {
	f := &fakeAuth{}
	c, _ := loginClient(t, f, piholeLogin())
	for _, p := range []string{"/api/a", "/api/b"} {
		res, err := c.Query(context.Background(), p+" $.n")
		testutil.Require(t, err == nil, err)
		testutil.Eq(t, *res.Samples[0].Value, 1.0)
	}
	logins, queries := f.counts()
	testutil.Eq(t, logins, 1)
	testutil.Eq(t, queries, 2)
	testutil.Eq(t, f.loginBody, `{"password":"`+loginPW+`"}`)
	testutil.Eq(t, f.loginCT, "application/json")
}

func TestLoginQueryParamVariant(t *testing.T) {
	f := &fakeAuth{sidOf: func(r *http.Request) string { return r.URL.Query().Get("_sid") }}
	lo := &config.LoginOptions{Path: "/webapi/auth.cgi?api=SYNO.API.Auth&passwd=${EZDASH_SECRET_PW}", Method: "GET",
		Session: "$.session.sid", SendAs: config.LoginSendAs{Query: "_sid"}}
	c, _ := loginClient(t, f, lo)
	res, err := c.Query(context.Background(), "/webapi/entry.cgi?api=SYNO.Core.System $.n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, *res.Samples[0].Value, 1.0)
	logins, _ := f.counts()
	testutil.Eq(t, logins, 1)
	testutil.Eq(t, f.loginBody, "")
}

func TestLoginHeaderPrefix(t *testing.T) {
	// Homebridge and Nginx Proxy Manager want "Authorization: Bearer <token>".
	f := &fakeAuth{sidOf: func(r *http.Request) string {
		v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			return ""
		}
		return v
	}}
	lo := piholeLogin()
	lo.SendAs = config.LoginSendAs{Header: "Authorization", Prefix: "Bearer "}
	c, _ := loginClient(t, f, lo)
	res, err := c.Query(context.Background(), "/api/a $.n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, *res.Samples[0].Value, 1.0)
}

func TestLoginSingleFlightOnExpiry(t *testing.T) {
	f := &fakeAuth{}
	c, _ := loginClient(t, f, piholeLogin())
	_, err := c.Instant(context.Background(), "/api/warm $.n")
	testutil.Require(t, err == nil, err)
	f.mu.Lock()
	f.sid = "" // the service expires the session
	f.mu.Unlock()

	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Distinct paths: each one is its own fetch (no response sharing).
			_, errs[i] = c.Instant(context.Background(), fmt.Sprintf("/api/p%d $.n", i))
		}()
	}
	wg.Wait()
	for _, err := range errs {
		testutil.Require(t, err == nil, err)
	}
	logins, _ := f.counts()
	testutil.Eq(t, logins, 2) // the first login plus exactly one re-login
}

func TestLoginRetryOnceThenError(t *testing.T) {
	f := &fakeAuth{}
	c, _ := loginClient(t, f, piholeLogin())
	_, err := c.Query(context.Background(), "/api/ok $.n")
	testutil.Require(t, err == nil, err)
	// From now on every query is rejected: the proven session is dropped,
	// one re-login, one retry, then the 401 is the error.
	f.mu.Lock()
	f.queryAnswer = func(w http.ResponseWriter) bool { w.WriteHeader(http.StatusUnauthorized); return true }
	f.mu.Unlock()
	_, err = c.Query(context.Background(), "/api/x $.n")
	testutil.Eq(t, classOf(t, err).Class, source.ClassAuth)
	logins, queries := f.counts()
	testutil.Eq(t, queries, 3) // ok + 2 attempts
	testutil.Eq(t, logins, 2)
}

// A 403 is a per-query error: no re-login, the session is kept.
func TestLoginForbiddenKeepsSession(t *testing.T) {
	f := &fakeAuth{}
	lo := piholeLogin()
	lo.Logout = &config.LoginLogout{Path: "/api/auth", Method: "DELETE"}
	c, _ := loginClient(t, f, lo)
	f.queryAnswer = func(w http.ResponseWriter) bool { w.WriteHeader(http.StatusForbidden); return true }
	for i := 0; i < 2; i++ { // two polls
		_, err := c.Query(context.Background(), fmt.Sprintf("/api/x%d $.n", i))
		se := classOf(t, err)
		testutil.Eq(t, se.Class, source.ClassForbidden)
		testutil.Eq(t, se.Msg, "HTTP 403: token lacks permission")
	}
	c.logouts.Wait()
	logins, queries := f.counts()
	testutil.Eq(t, logins, 1)
	testutil.Eq(t, queries, 2)
	f.mu.Lock()
	defer f.mu.Unlock()
	testutil.Eq(t, len(f.logouts), 0)
	testutil.Eq(t, f.sid, "SID-1-xyz")
}

// A permanently forbidden query B does not disturb query A of the same
// source.
func TestLoginForbiddenQueryDoesNotAffectOthers(t *testing.T) {
	f := &fakeAuth{}
	f.queryAnswer = func(w http.ResponseWriter) bool {
		if f.queries%2 == 0 { // every B request (A and B alternate)
			w.WriteHeader(http.StatusForbidden)
			return true
		}
		return false
	}
	lo := piholeLogin()
	lo.Logout = &config.LoginLogout{Path: "/api/auth", Method: "DELETE"}
	c, clk := loginClient(t, f, lo)
	for i := 0; i < 3; i++ {
		_, err := c.Query(context.Background(), fmt.Sprintf("/api/a%d $.n", i))
		testutil.Require(t, err == nil, err)
		_, err = c.Query(context.Background(), fmt.Sprintf("/api/b%d $.n", i))
		testutil.Eq(t, classOf(t, err).Class, source.ClassForbidden)
		clk.Add(30 * time.Second)
	}
	c.logouts.Wait()
	logins, queries := f.counts()
	testutil.Eq(t, logins, 1)
	testutil.Eq(t, queries, 6)
	testutil.Eq(t, len(f.logouts), 0)
}

// A session that is rejected before any query worked is not replaced on
// every poll (Pi-hole session seats): no re-login, backoff, and every
// session obtained is logged out.
func TestLoginRejectedFreshSession(t *testing.T) {
	f := &fakeAuth{queryAnswer: func(w http.ResponseWriter) bool { w.WriteHeader(http.StatusUnauthorized); return true }}
	lo := piholeLogin()
	lo.Logout = &config.LoginLogout{Path: "/api/auth", Method: "DELETE"}
	c, clk := loginClient(t, f, lo)
	for i := 0; i < 3; i++ {
		_, err := c.Query(context.Background(), fmt.Sprintf("/api/p%d $.n", i))
		testutil.Eq(t, classOf(t, err).Class, source.ClassAuth)
		clk.Add(30 * time.Second)
	}
	c.logouts.Wait()
	logins, queries := f.counts()
	testutil.Require(t, logins <= 2, "logins: ", logins)
	testutil.Eq(t, queries, logins) // one attempt per session, no retry
	f.mu.Lock()
	defer f.mu.Unlock()
	testutil.Eq(t, len(f.logouts), logins)
	testutil.Eq(t, f.sid, "")
}

// A dropped (expired) and a ttl-expired session are logged out.
func TestLogoutOfReplacedSessions(t *testing.T) {
	f := &fakeAuth{}
	lo := piholeLogin()
	lo.TTL = 20 * time.Minute
	lo.Logout = &config.LoginLogout{Path: "/api/auth", Method: "DELETE"}
	c, clk := loginClient(t, f, lo)
	_, err := c.Query(context.Background(), "/api/a $.n")
	testutil.Require(t, err == nil, err)
	clk.Add(20 * time.Minute) // SID-1 expires by ttl
	_, err = c.Query(context.Background(), "/api/b $.n")
	testutil.Require(t, err == nil, err)
	c.logouts.Wait()
	f.mu.Lock()
	testutil.Eq(t, f.logouts, []string{"SID-1-xyz"})
	f.sid = "" // the service forgets SID-2
	f.mu.Unlock()
	_, err = c.Query(context.Background(), "/api/c $.n")
	testutil.Require(t, err == nil, err)
	c.logouts.Wait()
	f.mu.Lock()
	testutil.Eq(t, f.logouts, []string{"SID-1-xyz", "SID-2-xyz"})
	f.mu.Unlock()
	testutil.Require(t, c.Close() == nil, "close")
	f.mu.Lock()
	testutil.Eq(t, f.logouts, []string{"SID-1-xyz", "SID-2-xyz", "SID-3-xyz"})
	f.mu.Unlock()
}

func TestLoginHTMLAnswer(t *testing.T) {
	f := &fakeAuth{loginAnswer: func(w http.ResponseWriter) bool {
		_, _ = w.Write([]byte("<html><body>Login</body></html>"))
		return true
	}}
	c, clk := loginClient(t, f, piholeLogin())
	query := func(p string) error {
		_, err := c.Query(context.Background(), p+" $.n")
		return err
	}
	err := query("/api/a")
	se := classOf(t, err)
	testutil.Eq(t, se.Class, source.ClassLogin)
	testutil.Eq(t, se.Msg, "login answer is not JSON")

	// An immediate second poll does not log in again (backoff) ...
	err = query("/api/b")
	testutil.Eq(t, classOf(t, err).Msg, "login answer is not JSON")
	logins, queries := f.counts()
	testutil.Eq(t, logins, 1)
	testutil.Eq(t, queries, 0)

	// ... after 30s it does, and the next wait doubles to 60s.
	clk.Add(30 * time.Second)
	_ = query("/api/c")
	logins, _ = f.counts()
	testutil.Eq(t, logins, 2)
	clk.Add(59 * time.Second)
	_ = query("/api/d")
	logins, _ = f.counts()
	testutil.Eq(t, logins, 2)
	clk.Add(time.Second)
	_ = query("/api/e")
	logins, _ = f.counts()
	testutil.Eq(t, logins, 3)
}

func TestLoginBackoffCapAndReset(t *testing.T) {
	fail := true
	f := &fakeAuth{}
	f.loginAnswer = func(w http.ResponseWriter) bool {
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
		}
		return fail
	}
	c, clk := loginClient(t, f, piholeLogin())
	var err error
	for i := 0; i < 8; i++ { // 30s, 1m, 2m, 4m, 8m, 10m, 10m ...
		_, err = c.Query(context.Background(), fmt.Sprintf("/api/%d $.n", i))
		clk.Add(10 * time.Minute)
	}
	se := classOf(t, err)
	testutil.Eq(t, se.Class, source.ClassLogin)
	testutil.Eq(t, se.Msg, "login failed: HTTP 500")
	logins, _ := f.counts()
	testutil.Eq(t, logins, 8)

	f.mu.Lock()
	fail = false
	f.mu.Unlock()
	_, err = c.Query(context.Background(), "/api/ok $.n")
	testutil.Require(t, err == nil, err)
	// Success resets the backoff: a later failure waits 30s again.
	f.mu.Lock()
	fail, f.sid = true, ""
	f.mu.Unlock()
	_, err = c.Query(context.Background(), "/api/x1 $.n")
	testutil.Eq(t, classOf(t, err).Class, source.ClassLogin)
	clk.Add(30 * time.Second)
	_, _ = c.Query(context.Background(), "/api/x2 $.n")
	logins, _ = f.counts()
	testutil.Eq(t, logins, 11) // 8 + ok + relogin after 401 + one after 30s
}

func TestLoginNoSessionInAnswer(t *testing.T) {
	f := &fakeAuth{loginAnswer: func(w http.ResponseWriter) bool {
		_, _ = w.Write([]byte(`{"session":{"valid":false,"sid":null}}`))
		return true
	}}
	c, _ := loginClient(t, f, piholeLogin())
	_, err := c.Query(context.Background(), "/api/a $.n")
	se := classOf(t, err)
	testutil.Eq(t, se.Class, source.ClassLogin)
	testutil.Eq(t, se.Msg, "login answer has no $.session.sid")
}

func TestLoginTTL(t *testing.T) {
	f := &fakeAuth{}
	lo := piholeLogin()
	lo.TTL = 20 * time.Minute
	c, clk := loginClient(t, f, lo)
	_, err := c.Query(context.Background(), "/api/a $.n")
	testutil.Require(t, err == nil, err)
	clk.Add(19 * time.Minute)
	_, err = c.Query(context.Background(), "/api/b $.n")
	testutil.Require(t, err == nil, err)
	logins, _ := f.counts()
	testutil.Eq(t, logins, 1)
	clk.Add(time.Minute)
	res, err := c.Query(context.Background(), "/api/c $.n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, *res.Samples[0].Value, 2.0)
	logins, _ = f.counts()
	testutil.Eq(t, logins, 2)
}

func TestLogoutOnClose(t *testing.T) {
	f := &fakeAuth{}
	lo := piholeLogin()
	lo.Logout = &config.LoginLogout{Path: "/api/auth", Method: "DELETE"}
	c, _ := loginClient(t, f, lo)
	// Without a session there is nothing to end.
	testutil.Require(t, c.Close() == nil, "close")
	testutil.Eq(t, len(f.logouts), 0)

	c, _ = loginClient(t, f, lo)
	_, err := c.Query(context.Background(), "/api/a $.n")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, c.Close() == nil, "close")
	f.mu.Lock()
	testutil.Eq(t, f.logouts, []string{"SID-1-xyz"})
	testutil.Eq(t, f.sid, "")
	f.mu.Unlock()
	// A second Close does nothing.
	testutil.Require(t, c.Close() == nil, "close")
	testutil.Eq(t, len(f.logouts), 1)

	// Without logout configured, Close sends nothing.
	c, _ = loginClient(t, f, piholeLogin())
	_, err = c.Query(context.Background(), "/api/a $.n")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, c.Close() == nil, "close")
	testutil.Eq(t, len(f.logouts), 1)
}

func TestSessionNeverInErrors(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	var out []string
	// 1. The sid goes in the query; the connection then drops (the transport
	// error text contains the full URL).
	f := &fakeAuth{sidOf: func(r *http.Request) string { return r.URL.Query().Get("_sid") }}
	f.queryAnswer = func(w http.ResponseWriter) bool {
		if hj, ok := w.(http.Hijacker); ok {
			conn, _, _ := hj.Hijack()
			_ = conn.Close()
		}
		return true
	}
	lo := &config.LoginOptions{Path: "/webapi/auth.cgi?passwd=${EZDASH_SECRET_PW}", Method: "GET",
		Session: "$.session.sid", SendAs: config.LoginSendAs{Query: "_sid"}}
	c, _ := loginClient(t, f, lo)
	_, err := c.Query(context.Background(), "/api/a $.n")
	testutil.Require(t, err != nil, "error expected")
	out = append(out, err.Error())

	// 2. A query answer that echoes the session id as a text value.
	f2 := &fakeAuth{}
	f2.queryAnswer = func(w http.ResponseWriter) bool {
		fmt.Fprintf(w, `{"echo":%q}`, f2.sid)
		return true
	}
	c2, _ := loginClient(t, f2, piholeLogin())
	res, err := c2.Query(context.Background(), "/api/a $.echo")
	testutil.Require(t, err == nil, err)
	out = append(out, res.Texts...)
	testutil.Eq(t, res.Texts, []string{"***"})

	// 3. A failing login, then a dropped login connection.
	f3 := &fakeAuth{loginAnswer: func(w http.ResponseWriter) bool { w.WriteHeader(http.StatusTeapot); return true }}
	c3, clk := loginClient(t, f3, lo)
	_, err = c3.Query(context.Background(), "/api/a $.n")
	testutil.Eq(t, classOf(t, err).Msg, "login failed: HTTP 418")
	out = append(out, err.Error())
	f3.loginAnswer = func(w http.ResponseWriter) bool {
		if hj, ok := w.(http.Hijacker); ok {
			conn, _, _ := hj.Hijack()
			_ = conn.Close()
		}
		return true
	}
	clk.Add(time.Hour)
	_, err = c3.Query(context.Background(), "/api/b $.n")
	testutil.Require(t, err != nil, "error expected")
	out = append(out, err.Error())

	all := strings.Join(out, "\n") + "\n" + logs.String()
	testutil.Require(t, strings.Contains(logs.String(), "source request failed"), "transport errors are logged: ", logs.String())
	for _, leak := range []string{"SID-1-xyz", loginPW, "pw%26s3cret", "s3cret"} {
		testutil.Require(t, !strings.Contains(all, leak), "leaked ", leak, " in ", all)
	}
}

const trickyPW = `p"w\x`

// TestLoginBodyEscaping checks that a secret in a login body is escaped for
// the content type, and that neither the raw nor the escaped value leaks.
func TestLoginBodyEscaping(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, r.Header.Get("Content-Type")+"|"+string(b))
		mu.Unlock()
		if r.URL.Path == "/api/auth" {
			// echo the password in the error to prove redaction
			var m map[string]string
			if err := json.Unmarshal(b, &m); err != nil || m["password"] != trickyPW {
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
		}
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	env := map[string]string{"EZDASH_SECRET_PW": trickyPW}

	c := newClient(t, config.SourceConfig{Name: "ph", URL: srv.URL, Login: &config.LoginOptions{
		Path: "/api/auth", Method: "POST", Body: `{"password":"${EZDASH_SECRET_PW}"}`,
		Session: "$.session.sid", SendAs: config.LoginSendAs{Header: "X-FTL-SID"}}}, env)
	_, err := c.Query(context.Background(), "$.x")
	testutil.Require(t, err != nil, "error expected")
	mu.Lock()
	testutil.Eq(t, got[0], `application/json|{"password":"p\"w\\x"}`)
	mu.Unlock()
	for _, bad := range []string{trickyPW, `p\"w\\x`} {
		testutil.Require(t, !strings.Contains(err.Error(), bad), err)
		testutil.Require(t, !strings.Contains(c.redact("x "+bad+" y"), bad), "not redacted: "+bad)
	}

	c = newClient(t, config.SourceConfig{Name: "ph", URL: srv.URL, Login: &config.LoginOptions{
		Path: "/api/auth", Method: "POST", Body: `pw=${EZDASH_SECRET_PW}&a=b c`,
		Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
		Session: "$.session.sid", SendAs: config.LoginSendAs{Header: "X-FTL-SID"}}}, env)
	_, _ = c.Query(context.Background(), "$.x")
	mu.Lock()
	testutil.Eq(t, got[len(got)-1], `application/x-www-form-urlencoded|pw=p%22w%5Cx&a=b c`)
	mu.Unlock()

	c = newClient(t, config.SourceConfig{Name: "ph", URL: srv.URL, Login: &config.LoginOptions{
		Path: "/api/auth", Method: "POST", Body: `<pw>${EZDASH_SECRET_PW}</pw>`,
		Headers: map[string]string{"content-type": "text/xml"},
		Session: "$.session.sid", SendAs: config.LoginSendAs{Header: "X-FTL-SID"}}}, env)
	_, _ = c.Query(context.Background(), "$.x")
	mu.Lock()
	testutil.Eq(t, got[len(got)-1], "text/xml|<pw>"+trickyPW+"</pw>")
	mu.Unlock()
}

// m2: a login header whose value expands to nothing is not sent.
func TestLoginEmptyHeaderNotSent(t *testing.T) {
	lo := piholeLogin()
	lo.Headers = map[string]string{"Content-Type": "application/json", "X-Opt": "${EZDASH_SECRET_EMPTY}"}
	l, _, err := newLogin(lo, resolver(map[string]string{"EZDASH_SECRET_EMPTY": "", "EZDASH_SECRET_PW": loginPW}))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, l.headers, map[string]string{"Content-Type": "application/json"})
}
