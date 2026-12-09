package testutil

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// FakeSessionID is the session id handed out by FakeService.
const FakeSessionID = "sid-0001-fake"

// FakeTemplate is a widget template for FakeService: login with the secret
// param pw, one stat value read from /api/x, logout on close.
const FakeTemplate = `ezdash_template: 1
description: Fake service for tests
params:
  url: { required: true, description: base URL }
  pw: { required: true, secret: true, description: password }
sources:
  s:
    type: http
    url: "{{url}}"
    login:
      path: /api/auth
      body: '{"password":"{{pw}}"}'
      session: "$.session.sid"
      send_as: { header: X-SID }
      logout: { path: /api/auth, method: DELETE }
tile:
  title: Fake
  widget: stat
  values:
    - { label: V, source: s, query: "/api/x $.v" }
`

// FakeService is a service with a session login (POST /api/auth with
// {"password": Password}, session id in $.session.sid, sent back as
// X-SID) and one data endpoint GET /api/x whose answer is configurable.
type FakeService struct {
	*httptest.Server
	Password string
	Logouts  atomic.Int32

	mu     sync.Mutex
	status int
	ctype  string
	body   string
}

// NewFakeService starts a FakeService; it is closed with the test.
func NewFakeService(t testing.TB, password string) *FakeService {
	f := &FakeService{Password: password, status: 200, ctype: "application/json", body: `{"v": 42}`}
	m := http.NewServeMux()
	m.HandleFunc("POST /api/auth", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"password":"`+f.Password+`"`) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"session":{"sid":"`+FakeSessionID+`"}}`)
	})
	m.HandleFunc("DELETE /api/auth", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-SID") == FakeSessionID {
			f.Logouts.Add(1)
		}
	})
	m.HandleFunc("GET /api/x", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-SID") != FakeSessionID {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		status, ctype, body := f.status, f.ctype, f.body
		f.mu.Unlock()
		w.Header().Set("Content-Type", ctype)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
	f.Server = httptest.NewServer(m)
	t.Cleanup(f.Close)
	return f
}

// Answer sets the answer of GET /api/x.
func (f *FakeService) Answer(status int, contentType, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.ctype, f.body = status, contentType, body
}
