package templatetest

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const piholePW = `p"w\\x&1`

const piholeSID = "SID-pihole-GOOD-0123456789="

// piholeFake emulates the Pi-hole v6 API: POST /api/auth, then data calls with
// the X-FTL-SID header, DELETE /api/auth to log out.
type piholeFake struct {
	srv             *httptest.Server
	mu              sync.Mutex
	logins, logouts int
	logoutSID       string
}

func newPihole(t *testing.T) *piholeFake {
	t.Helper()
	p := &piholeFake{}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "pihole", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth" {
			switch r.Method {
			case http.MethodPost:
				b, _ := io.ReadAll(r.Body)
				var m map[string]string
				if json.Unmarshal(b, &m) != nil || m["password"] != piholePW {
					http.Error(w, `{"error":{"key":"unauthorized"}}`, http.StatusUnauthorized)
					return
				}
				p.mu.Lock()
				p.logins++
				p.mu.Unlock()
				_, _ = w.Write(read("auth.json"))
			case http.MethodDelete:
				p.mu.Lock()
				p.logouts++
				p.logoutSID = r.Header.Get("X-FTL-SID")
				p.mu.Unlock()
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
		if r.Header.Get("X-FTL-SID") != piholeSID {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/stats/summary":
			_, _ = w.Write(read("summary.json"))
		case "/api/dns/blocking":
			_, _ = w.Write(read("blocking.json"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func TestPihole(t *testing.T) {
	p := newPihole(t)
	tile := "template: pihole\nparams:\n  url: " + p.srv.URL + "\n  password: \"${EZDASH_SECRET_PIHOLE}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_PIHOLE": piholePW})
	eqMap(t, values(t, tl, srcs), map[string]string{
		"Blocking": "enabled", "Queries": "7497", "Blocked": "3465", "Blocked share": "46.2", "Blocklist": "104756"})
	p.mu.Lock()
	logins := p.logins
	p.mu.Unlock()
	if logins != 1 {
		t.Errorf("logins = %d, want 1", logins)
	}
	for _, s := range srcs {
		if c, ok := s.(io.Closer); ok {
			_ = c.Close()
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.logouts != 1 || p.logoutSID != piholeSID {
		t.Errorf("logouts = %d with sid %q, want 1 with the session id", p.logouts, p.logoutSID)
	}
}

func TestPiholeLoginFailureAndHint(t *testing.T) {
	p := newPihole(t)
	tile := "template: pihole\nparams:\n  url: " + p.srv.URL + "\n  password: \"${EZDASH_SECRET_PIHOLE}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_PIHOLE": "wrongpw"})
	for l, v := range values(t, tl, srcs) {
		if !strings.HasPrefix(v, "error: login ") || strings.Contains(v, "wrongpw") {
			t.Errorf("%s = %q", l, v)
		}
	}
	if !strings.Contains(tl.Hints["login"], "v6") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestAdGuard(t *testing.T) {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("monitor:"+goodToken))
	hdr := map[string]string{"Authorization": want}
	srv := fake(t, map[string]fakeRoute{
		"/control/status": {File: "adguard/status.json", WantHeader: hdr},
		"/control/stats":  {File: "adguard/stats.json", WantHeader: hdr},
	})
	tile := "template: adguard\nparams:\n  url: " + srv.URL + "\n  user: monitor\n  password: \"${EZDASH_SECRET_AG}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_AG": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{
		"Protection": "1", "Queries": "24567", "Blocked": "5432", "Avg time": "0.0123"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_AG": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestAdGuardHint(t *testing.T) {
	tl, _ := load(t, "template: adguard\nparams:\n  url: http://ag.home.example:3000\n  user: u\n  password: \"${EZDASH_SECRET_AG}\"\n",
		map[string]string{"EZDASH_SECRET_AG": "p"})
	if !strings.Contains(tl.Hints["not_found"], "/control") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestJellyfin(t *testing.T) {
	hdr := map[string]string{"Authorization": `MediaBrowser Token="` + goodToken + `"`}
	srv := fake(t, map[string]fakeRoute{
		"/Sessions":     {File: "jellyfin/sessions.json", WantHeader: hdr},
		"/Items/Counts": {File: "jellyfin/counts.json", WantHeader: hdr},
	})
	tile := "template: jellyfin\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_JF}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_JF": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Streams": "2", "Movies": "312", "Series": "48", "Episodes": "1893"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_JF": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestJellyfinHint(t *testing.T) {
	tl, _ := load(t, "template: jellyfin\nparams:\n  url: http://jf.home.example:8096\n  api_key: \"${EZDASH_SECRET_JF}\"\n",
		map[string]string{"EZDASH_SECRET_JF": "k"})
	if !strings.Contains(tl.Hints["auth"], "API Keys") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestPlex(t *testing.T) {
	hdr := map[string]string{"X-Plex-Token": goodToken, "Accept": "application/json"}
	srv := fake(t, map[string]fakeRoute{
		"/status/sessions":        {File: "plex/sessions.json", WantHeader: hdr},
		"/library/sections":       {File: "plex/sections.json", WantHeader: hdr},
		"/library/sections/1/all": {File: "plex/all.json", WantHeader: hdr, WantQuery: "X-Plex-Container-Start=0&X-Plex-Container-Size=0"},
		"/identity":               {File: "plex/identity.json", WantHeader: hdr},
	})
	tile := "template: plex\nparams:\n  url: " + srv.URL + "\n  token: \"${EZDASH_SECRET_PLEX}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_PLEX": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{
		"Streams": "2", "Libraries": "3", "Items": "312", "Version": "1.41.3.9314-a0bfb8370"})

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_PLEX": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestPlexHint(t *testing.T) {
	tl, _ := load(t, "template: plex\nparams:\n  url: http://plex.home.example:32400\n  token: \"${EZDASH_SECRET_PLEX}\"\n",
		map[string]string{"EZDASH_SECRET_PLEX": "t"})
	if !strings.Contains(tl.Hints["auth"], "X-Plex-Token") {
		t.Errorf("hints = %v", tl.Hints)
	}
}

func TestUptimeKuma(t *testing.T) {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+goodToken))
	var mu sync.Mutex
	var accept []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		accept = append(accept, r.Header.Get("Accept"))
		mu.Unlock()
		if r.URL.Path != "/metrics" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != want {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		data, err := os.ReadFile(filepath.Join("testdata", "uptime-kuma", "metrics.txt"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	tile := "template: uptime-kuma\nparams:\n  url: " + srv.URL + "\n  api_key: \"${EZDASH_SECRET_KUMA}\"\n"
	tl, srcs := load(t, tile, map[string]string{"EZDASH_SECRET_KUMA": goodToken})
	eqMap(t, values(t, tl, srcs), map[string]string{"Up": "2", "Down": "1", "Pending": "1", "Monitors": "5"})
	mu.Lock()
	for _, a := range accept {
		if !strings.HasPrefix(a, "text/plain") {
			t.Errorf("Accept = %q", a)
		}
	}
	mu.Unlock()

	tl, srcs = load(t, tile, map[string]string{"EZDASH_SECRET_KUMA": badToken})
	allUnauthorized(t, values(t, tl, srcs), 4, badToken, goodToken)
}

func TestUptimeKumaHint(t *testing.T) {
	tl, _ := load(t, "template: uptime-kuma\nparams:\n  url: http://kuma.home.example:3001\n  api_key: \"${EZDASH_SECRET_KUMA}\"\n",
		map[string]string{"EZDASH_SECRET_KUMA": "k"})
	if !strings.Contains(tl.Hints["auth"], "API key") {
		t.Errorf("hints = %v", tl.Hints)
	}
}
