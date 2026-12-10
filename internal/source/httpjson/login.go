package httpjson

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/jsonpath"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
)

// Login backoff after a failed login: loginBackoffMin, doubling up to
// loginBackoffMax, so a wrong password does not hammer the service or lock
// the account.
const (
	loginBackoffMin = 30 * time.Second
	loginBackoffMax = 10 * time.Minute
	logoutTimeout   = 2 * time.Second
	// keptSessionIDs is how many recent session ids stay in the redaction
	// list (an in-flight request may still carry the previous one).
	keptSessionIDs = 4
)

// login is the expanded login step of a source.
type login struct {
	path, method, body string
	headers            map[string]string
	session            *jsonpath.Expr
	sessionText        string // the jsonpath as written, for error messages
	header, query      string // send_as
	prefix             string // send_as.prefix, before the id in header
	ttl                time.Duration
	logout             *config.LoginLogout
}

// session is the current login session of a Client. mu is held during a
// login, so concurrent queries share one login (single-flight).
type session struct {
	mu        sync.Mutex
	id        string
	at        time.Time // when id was obtained
	failUntil time.Time // no login before this time (backoff)
	fails     int       // consecutive failed logins
	lastErr   error     // returned while backing off
	proven    bool      // a query was accepted with id
	closed    bool
}

// newLogin expands the login block and returns it plus every value that must
// be redacted from errors and texts.
func newLogin(lo *config.LoginOptions, r secrets.Resolver) (*login, []string, error) {
	if lo == nil {
		return nil, nil, nil
	}
	expr, err := jsonpath.Parse(lo.Session)
	if err != nil {
		return nil, nil, fmt.Errorf("login.session: %w", err)
	}
	l := &login{method: lo.Method, headers: map[string]string{}, session: expr, sessionText: lo.Session,
		header: lo.SendAs.Header, query: lo.SendAs.Query, prefix: lo.SendAs.Prefix, ttl: lo.TTL, logout: lo.Logout}
	if l.method == "" {
		l.method = http.MethodPost
	}
	if l.path, err = expandQueryRefs(lo.Path, r); err != nil {
		return nil, nil, fmt.Errorf("login.path: %w", err)
	}
	if l.body, err = expandBody(lo.Body, headerValue(lo.Headers, "Content-Type"), r); err != nil {
		return nil, nil, fmt.Errorf("login.body: %w", err)
	}
	redact := append(secretValues(lo.Path, r), secretValues(lo.Body, r)...)
	for k, v := range lo.Headers {
		ev, err := r.Expand(v)
		if err != nil {
			return nil, nil, fmt.Errorf("login.headers.%s: %w", k, err)
		}
		if strings.TrimSpace(ev) == "" {
			continue // an empty header (unset optional secret) is not sent
		}
		l.headers[k] = ev
		redact = append(redact, secretValues(v, r)...)
	}
	return l, redact, nil
}

// headerValue returns the value of header name (any case) or "".
func headerValue(h map[string]string, name string) string {
	for k, v := range h {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// jsonEscape escapes v for the inside of a JSON string (no HTML escaping, so
// "&" stays "&").
func jsonEscape(v string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // a string always encodes
	q := strings.TrimSuffix(b.String(), "\n")
	return q[1 : len(q)-1]
}

// expandBody expands the secret references of a request body. Only the
// expanded values are escaped for the effective content type: JSON string
// escaping for application/json (also the default), URL encoding for
// application/x-www-form-urlencoded, raw otherwise. Literal text is untouched.
func expandBody(body, contentType string, r secrets.Resolver) (string, error) {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	var esc func(string) string
	switch ct {
	case "", "application/json":
		esc = jsonEscape
	case "application/x-www-form-urlencoded":
		esc = url.QueryEscape
	default:
		return r.Expand(body)
	}
	var err error
	out := refPattern.ReplaceAllStringFunc(body, func(ref string) string {
		v, e := r.Expand(ref)
		if e != nil && err == nil {
			err = e
		}
		return esc(v)
	})
	return out, err
}

// expandQueryRefs expands the secret references of a login path. They may
// only appear in the query part (checked at load time) and are inserted
// query-escaped, so a password with "&" or "#" stays one parameter value.
func expandQueryRefs(p string, r secrets.Resolver) (string, error) {
	seg, query, ok := strings.Cut(p, "?")
	if !ok {
		return r.Expand(p)
	}
	var err error
	query = refPattern.ReplaceAllStringFunc(query, func(ref string) string {
		v, e := r.Expand(ref)
		if e != nil && err == nil {
			err = e
		}
		return url.QueryEscape(v)
	})
	if err != nil {
		return "", err
	}
	seg, err = r.Expand(seg)
	return seg + "?" + query, err
}

// resolve builds the request URL for key (relative path + query, "" for
// the base URL) and returns it with the query-free path for errors.
func (c *Client) resolve(key string) (*url.URL, string, error) {
	u := *c.base
	rel, rawQuery, _ := strings.Cut(key, "?")
	if key == "" {
		return &u, rel, nil
	}
	// rel is taken as an already-escaped path: %2F stays %2F.
	relPath, err := url.PathUnescape(rel)
	if err != nil {
		return nil, rel, errors.New("http: invalid request")
	}
	u.RawPath = strings.TrimRight(u.EscapedPath(), "/") + rel
	u.Path = strings.TrimRight(u.Path, "/") + relPath
	addQuery(&u, rawQuery)
	return &u, rel, nil
}

func addQuery(u *url.URL, rawQuery string) {
	switch {
	case rawQuery == "":
	case u.RawQuery == "":
		u.RawQuery = rawQuery
	default:
		u.RawQuery += "&" + rawQuery
	}
}

// withSession adds the session id to the URL (send_as.query); header
// carries it in the request (send_as.header), see setSession.
func (c *Client) withSession(u *url.URL, sid string) {
	if sid != "" && c.login.query != "" {
		addQuery(u, url.QueryEscape(c.login.query)+"="+url.QueryEscape(sid))
	}
}

func (c *Client) setSession(req *http.Request, sid string) {
	if sid != "" && c.login.header != "" {
		req.Header.Set(c.login.header, c.login.prefix+sid)
	}
}

// fetchWithLogin runs fetchOnce with a session. A query answered with 401
// with a session that has worked before (it expired) drops it and is
// retried once after one re-login. A 403 is a per-query error (that
// endpoint is forbidden); the session is kept. A session rejected before any query was
// accepted with it is not retried: the account, not the session, is the
// problem, and logging in on every poll would only use up session seats.
func (c *Client) fetchWithLogin(ctx context.Context, key string) (any, error) {
	sid, err := c.ensureSession(ctx)
	if err != nil {
		return nil, err
	}
	doc, err := c.fetchOnce(ctx, key, sid)
	if !rejected(err) {
		c.acceptSession(sid, err)
		return doc, err
	}
	if c.rejectSession(sid, err) {
		return nil, err
	}
	if sid, err = c.ensureSession(ctx); err != nil {
		return nil, err
	}
	doc, err = c.fetchOnce(ctx, key, sid)
	if rejected(err) {
		c.rejectSession(sid, err)
	} else {
		c.acceptSession(sid, err)
	}
	return doc, err
}

// rejected reports whether err is a 401 answer: the session is not valid.
func rejected(err error) bool {
	var se *source.Error
	return errors.As(err, &se) && se.Class == source.ClassAuth
}

// ensureSession returns a valid session id, logging in if there is none or
// it is older than the ttl. Concurrent callers share one login; after a
// failed login (or a fresh session that was rejected), callers get that
// error until the backoff ends.
func (c *Client) ensureSession(ctx context.Context) (string, error) {
	s := &c.sess
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", &source.Error{Class: source.ClassLogin, Msg: "login: source closed"}
	}
	now := c.now()
	if s.id != "" && (c.login.ttl <= 0 || now.Sub(s.at) < c.login.ttl) {
		return s.id, nil
	}
	if s.id != "" { // expired by ttl
		c.logoutAsync(s.id)
		s.id = ""
	}
	if now.Before(s.failUntil) {
		return "", s.lastErr
	}
	id, err := c.doLogin(ctx)
	if err != nil {
		// Only answered logins back off: an unreachable service does not
		// see the password, and backing off would delay recovery.
		var se *source.Error
		if errors.As(err, &se) && se.Class == source.ClassLogin {
			s.backoffLocked(now, err)
		}
		return "", err
	}
	c.keepSessionID(id)
	// fails is reset only once a query is accepted (acceptSession).
	s.id, s.at, s.proven, s.failUntil, s.lastErr = id, now, false, time.Time{}, nil
	return id, nil
}

func (s *session) backoffLocked(now time.Time, err error) {
	s.fails++
	s.failUntil, s.lastErr = now.Add(loginBackoff(s.fails)), err
}

// loginBackoff is the wait after the n-th consecutive failed login.
func loginBackoff(n int) time.Duration {
	d := loginBackoffMin
	for i := 1; i < n && d < loginBackoffMax; i++ {
		d *= 2
	}
	return min(d, loginBackoffMax)
}

// acceptSession records that a query with session id worked (err == nil):
// the session is proven and the login backoff starts over.
func (c *Client) acceptSession(id string, err error) {
	if err != nil {
		return
	}
	c.sess.mu.Lock()
	if c.sess.id == id {
		c.sess.proven, c.sess.fails = true, 0
	}
	c.sess.mu.Unlock()
}

// rejectSession handles a 401 (err) answered to session id. If id is
// still current it is dropped and logged out. It returns true if id had
// never been accepted: then no re-login follows, and err is returned to
// callers until the login backoff ends. Only the first of several
// concurrent callers rejected with the same id drops it; the others go on
// to ensureSession and share its outcome.
func (c *Client) rejectSession(id string, err error) (final bool) {
	s := &c.sess
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id != id {
		return false
	}
	s.id = ""
	c.logoutAsync(id)
	if s.proven {
		return false
	}
	s.backoffLocked(c.now(), err)
	return true
}

// keepSessionID adds id to the redaction list, keeping the last few ids.
func (c *Client) keepSessionID(id string) {
	c.sidMu.Lock()
	defer c.sidMu.Unlock()
	c.sids = append(c.sids, id, url.QueryEscape(id), url.PathEscape(id))
	if n := len(c.sids) - 3*keptSessionIDs; n > 0 {
		c.sids = slices.Delete(c.sids, 0, n)
	}
}

func (c *Client) sessionIDs() []string {
	c.sidMu.Lock()
	defer c.sidMu.Unlock()
	return slices.Clone(c.sids)
}

// doLogin sends the login request and extracts the session id. Errors never
// contain the answer, the session id or secrets.
func (c *Client) doLogin(ctx context.Context) (string, error) {
	u, rel, err := c.resolve(c.login.path)
	if err != nil {
		return "", err
	}
	var body io.Reader
	if c.login.body != "" {
		body = strings.NewReader(c.login.body)
	}
	req, err := http.NewRequestWithContext(ctx, c.login.method, u.String(), body)
	if err != nil {
		return "", errors.New("http: invalid request")
	}
	req.Header.Set("Accept", "application/json")
	if c.login.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	for k, v := range c.login.headers {
		req.Header.Set(k, v)
	}
	c.basic.apply(req)
	tr := source.TraceFrom(ctx)
	step := c.newStep(tr, source.StepLogin, req)
	status, data, err := c.do(req, step)
	var id string
	if err == nil {
		id, err = c.loginAnswer(status, data, rel)
	}
	if step != nil {
		if err == nil {
			step.Result = "session found"
		}
		c.record(tr, step, err, nil) // never the answer: it holds the session id
	}
	return id, err
}

// loginAnswer checks a login answer and extracts the session id.
func (c *Client) loginAnswer(status int, data []byte, rel string) (string, error) {
	fail := func(msg string) (string, error) {
		return "", &source.Error{Class: source.ClassLogin, Msg: msg, Path: rel}
	}
	if status < 200 || status > 299 {
		return fail(fmt.Sprintf("login failed: HTTP %d", status))
	}
	doc, ok := decodeJSON(data)
	if !ok {
		return fail("login answer is not JSON")
	}
	matches, err := c.login.session.Eval(doc)
	if err != nil || len(matches) == 0 {
		return fail("login answer has no " + c.login.sessionText)
	}
	id, ok := matches[0].Value.(string)
	if !ok || id == "" {
		return fail("login answer has no " + c.login.sessionText)
	}
	return id, nil
}

// Close ends the session with the logout request, if one is configured
// (best effort, short timeout), and waits for pending logouts. The client
// does not log in again afterwards.
func (c *Client) Close() error {
	if c.oauth != nil {
		c.oauth.Close()
	}
	if c.login == nil {
		return nil
	}
	c.sess.mu.Lock()
	if c.sess.id != "" {
		c.logoutAsync(c.sess.id)
	}
	c.sess.id, c.sess.closed = "", true
	c.sess.mu.Unlock()
	c.logouts.Wait()
	return nil
}

// logoutAsync ends session id in the background if a logout is configured.
func (c *Client) logoutAsync(id string) {
	if c.login.logout == nil {
		return
	}
	c.logouts.Add(1)
	go func() {
		defer c.logouts.Done()
		c.logout(id)
	}()
}

// logout sends the logout request for session id (best effort, short
// timeout; failures are logged redacted at debug level).
func (c *Client) logout(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), logoutTimeout)
	defer cancel()
	u, _, err := c.resolve(c.login.logout.Path)
	if err != nil {
		return
	}
	c.withSession(u, id)
	req, err := http.NewRequestWithContext(ctx, c.login.logout.Method, u.String(), nil)
	if err != nil {
		return
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	c.basic.apply(req)
	c.setSession(req, id)
	resp, err := c.http.Do(req)
	if err != nil {
		slog.Debug("source logout failed", "source", c.name, "err", c.redact(err.Error()))
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
	_ = resp.Body.Close()
}
