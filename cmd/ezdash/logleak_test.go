package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/engine"
	"github.com/mschultheis/ezdash/internal/secrets"
)

const (
	secHdr  = "hdr-SECRET-1"
	secQ    = "q-SECRET-2"
	secPW   = "pw-SECRET-3"
	secZbx  = "zbx-SECRET-4"
	secFile = "file-SECRET-5"
)

var allSecrets = []string{secHdr, secQ, secPW, secZbx, secFile}

// syncBuffer lets the logger and the test goroutine share one buffer.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func leakWrite(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestNoSecretInLogs(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) { leakScenario(t, format) })
	}
}

func leakScenario(t *testing.T, format string) {
	root := t.TempDir()
	secretsDir := filepath.Join(root, "secrets")
	cfgDir := filepath.Join(root, "config")
	leakWrite(t, filepath.Join(secretsDir, "script_token"), secFile+"\n", 0o600)

	hash, err := bcrypt.GenerateFromPassword([]byte("the-real-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("EZDASH_SECRET_HDR", secHdr)
	t.Setenv("EZDASH_SECRET_Q", secQ)
	t.Setenv("EZDASH_SECRET_PW", secPW)
	t.Setenv("EZDASH_SECRET_ZBX", secZbx)
	t.Setenv("EZDASH_SECRET_ADMIN_HASH", string(hash))
	t.Setenv("EZDASH_SECRETS_DIR", secretsDir)

	// http source: answers 500 and echoes the request headers in the body.
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_ = r.Header.Write(w)
	}))
	defer echo.Close()
	// Drops the connection after reading the request: a transport error, which
	// the http source logs (HTTP statuses are not logged, only shown in tiles).
	drop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			c.Close()
		}
	}))
	defer drop.Close()
	// zabbix source: garbage that also echoes the Authorization header and body.
	zbx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_ = r.Header.Write(w)
		fmt.Fprint(w, "not json")
	}))
	defer zbx.Close()

	leakWrite(t, filepath.Join(cfgDir, "ezdash.yaml"), `auth:
  login: { username: admin, password_hash: "${EZDASH_SECRET_ADMIN_HASH}" }
`, 0o644)
	leakWrite(t, filepath.Join(cfgDir, "sources.yaml"), fmt.Sprintf(`sources:
  hdr:
    type: http
    url: %s
    headers:
      Authorization: "Bearer ${EZDASH_SECRET_HDR}"
  hdrdrop:
    type: http
    url: %s
    headers:
      Authorization: "Bearer ${EZDASH_SECRET_HDR}"
  query:
    type: http
    url: "http://127.0.0.1:1/x?token=${EZDASH_SECRET_Q}"
  prom:
    type: prometheus
    url: "http://monitor:${EZDASH_SECRET_PW}@127.0.0.1:1"
  zbx:
    type: zabbix
    url: %s
    token: ${EZDASH_SECRET_ZBX}
  broken:
    type: http
    url: "http://127.0.0.1:1/${EZDASH_SECRET_NOPE}"
  script:
    type: script
    command: leak.sh
    env:
      TOKEN: "${file:%s}"
`, echo.URL, drop.URL, zbx.URL, filepath.Join(secretsDir, "script_token")), 0o644)
	leakWrite(t, filepath.Join(cfgDir, "scripts", "leak.sh"),
		"#!/bin/sh\necho \"token=$TOKEN\" >&2\necho \"urlish=http://x:$TOKEN@h/?t=$TOKEN\" >&2\nexit 1\n", 0o755)
	tile := func(title, src, q string) string {
		return fmt.Sprintf("          - {title: %s, widget: stat, interval: 1h, values: [{label: v, source: %s, query: %q}]}\n", title, src, q)
	}
	leakWrite(t, filepath.Join(cfgDir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		tile("hdr", "hdr", "$.x")+tile("hdrdrop", "hdrdrop", "$.x")+tile("query", "query", "$.x")+tile("prom", "prom", "up")+
		tile("zbx", "zbx", "host:key")+tile("script", "script", "v"), 0o644)

	buf := &syncBuffer{}
	t.Setenv("EZDASH_LOG_FORMAT", format)
	t.Setenv("EZDASH_LOG_LEVEL", "debug")
	log, err := newLogger(buf, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	prev := slog.Default()
	slog.SetDefault(log) // sources and the std log package log through the default
	t.Cleanup(func() { slog.SetDefault(prev) })

	store := config.OpenStore(cfgDir)
	cfg, loadErr := store.Current()
	if cfg == nil {
		t.Fatalf("config invalid: %v", loadErr)
	}
	resolver := secrets.FromEnv()

	// Sources and one engine round (the real polling path).
	eng := engine.New(time.Now)
	eng.Apply(cfg, buildSources(log, cfg, resolver))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { eng.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	var tiles []engine.TileState
	deadline := time.Now().Add(20 * time.Second)
	for {
		tiles = eng.Snapshot()
		n := 0
		for _, s := range tiles {
			if s.Error != "" {
				n++
			}
		}
		if n == len(tiles) && n == 6 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("tiles did not update: %+v", tiles)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, s := range tiles {
		if s.Error == "" {
			t.Errorf("tile %s has no error: %+v", s.ID, s)
		}
	}
	snap, _ := json.Marshal(tiles)

	// A failed login with a wrong password that equals a source secret.
	authSvc, err := auth.New(authSettings(store, cfgDir, resolver, time.Now), resolver, filepath.Join(root, "session.key"), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"username": "admin", "password": secPW})
	req := httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.168.1.5:4000"
	rec := httptest.NewRecorder()
	authSvc.LoginHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login status = %d", rec.Code)
	}
	// The login scenario only checks the HTTP response: the login handler
	// does not log, so there is nothing of it in the buffer to inspect.

	// Kiosk tokens: create one, log in with it and with a wrong token, revoke
	// it, then start on a malformed store that contains the token and its
	// hash (the one kiosk path that logs). Neither may reach the log.
	kioskFile := filepath.Join(root, "kiosk-tokens.json")
	if err := authSvc.EnableKiosk(kioskFile); err != nil {
		t.Fatal(err)
	}
	kt, kioskToken, err := authSvc.CreateKioskToken("Rack", "rack")
	if err != nil {
		t.Fatal(err)
	}
	kioskSum := sha256.Sum256([]byte(kioskToken))
	kioskHash := hex.EncodeToString(kioskSum[:])
	for _, c := range []struct {
		token string
		want  int
	}{{kioskToken, http.StatusNoContent}, {kioskToken[:len(kioskToken)-1] + "x", http.StatusUnauthorized}} {
		kb, _ := json.Marshal(map[string]string{"token": c.token})
		kreq := httptest.NewRequest("POST", "/api/kiosk/session", bytes.NewReader(kb))
		kreq.Header.Set("Content-Type", "application/json")
		kreq.RemoteAddr = "192.168.1.6:4000"
		krec := httptest.NewRecorder()
		authSvc.KioskSessionHandler().ServeHTTP(krec, kreq)
		if krec.Code != c.want {
			t.Fatalf("kiosk login status = %d, want %d", krec.Code, c.want)
		}
	}
	if err := authSvc.RevokeKioskToken(kt.ID); err != nil {
		t.Fatal(err)
	}
	leakWrite(t, kioskFile, `{"version":1,"tokens":[{"id":"zz","hash":"`+kioskHash+`","token":"`+kioskToken+`"`, 0o600)
	if err := authSvc.EnableKiosk(kioskFile); err != nil {
		t.Fatal(err)
	}

	// Config reload with an invalid file (a pasted secret in a bad field).
	reloaded := make(chan struct{}, 1)
	wctx, wcancel := context.WithCancel(context.Background())
	wdone := make(chan struct{})
	go func() {
		store.Watch(wctx, 20*time.Millisecond, nil, func(error) { reloaded <- struct{}{} })
		close(wdone)
	}()
	leakWrite(t, filepath.Join(cfgDir, "ezdash.yaml"), "default_interval: "+secHdr+"\n", 0o644)
	select {
	case <-reloaded:
	case <-time.After(5 * time.Second):
		t.Fatal("reload error not reported")
	}
	wcancel()
	<-wdone

	out := buf.String()
	for _, sec := range allSecrets {
		for _, f := range forms(sec) {
			if strings.Contains(out, f) {
				t.Errorf("secret %q leaked into the log:\n%s", f, out)
			}
			// Tile errors reach every viewer. The zabbix source has no slog
			// call, so its only observable output is this tile state.
			if strings.Contains(string(snap), f) {
				t.Errorf("secret %q leaked into tile state: %s", f, snap)
			}
		}
	}
	// Proof that each path logged. Lines carry source=<name> (text) or
	// "source":"<name>" (json).
	for _, c := range []struct{ source, msg string }{
		{"hdrdrop", "source request failed"},
		{"query", "source request failed"},
		{"prom", "source request failed"},
		{"broken", "source unavailable"},
		{"script", "script failed"},
	} {
		if !logged(out, c.source, c.msg) {
			t.Errorf("no %q line for source %s:\n%s", c.msg, c.source, out)
		}
	}
	for _, k := range []string{kioskToken, kioskHash} {
		for _, f := range forms(k) {
			if strings.Contains(out, f) {
				t.Errorf("kiosk token or hash %q leaked into the log:\n%s", f, out)
			}
		}
	}
	if !strings.Contains(out, "kiosk token store is malformed") {
		t.Errorf("malformed kiosk store not logged:\n%s", out)
	}
	if !strings.Contains(out, "config reload failed") {
		t.Errorf("config reload failure not logged:\n%s", out)
	}
	if !strings.Contains(out, `invalid duration \"***\"`) && !strings.Contains(out, `invalid duration "***"`) {
		t.Errorf("reload error not redacted as expected:\n%s", out)
	}
	if !strings.Contains(out, "***") {
		t.Errorf("no redaction marker in the log:\n%s", out)
	}
}

func forms(s string) []string {
	return []string{s, url.QueryEscape(s), url.PathEscape(s), strconv.Quote(s)}
}

// logged reports whether one log line carries msg and source=name.
func logged(out, name, msg string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, msg) && (strings.Contains(line, "source="+name+" ") || strings.Contains(line, `"source":"`+name+`"`)) {
			return true
		}
	}
	return false
}
