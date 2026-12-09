package docker

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
)

var _ discovery.Provider = (*Provider)(nil)

const containersJSON = `[
 {"Id":"b","Names":["/zeta"],"Labels":{"ezdash.enable":"true","ezdash.title":"Zeta","ezdash.href":"https://zeta.home.example","ezdash.group":"Apps"},"Status":"Up 2 hours (healthy)"},
 {"Id":"a","Names":["/alpha"],"Labels":{"ezdash.enable":"true","ezdash.id":"custom"},"Status":"Exited (0) 1 hour ago"},
 {"Id":"c","Names":["/plain"],"Labels":{"com.example.x":"y"}},
 {"Id":"d","Names":["/bad"],"Labels":{"ezdash.enable":"true","ezdash.order":"first"}},
 {"Id":"e","Names":[],"Labels":{"ezdash.enable":"true"}}
]`

type recorder struct {
	mu    sync.Mutex
	paths []string
}

func (r *recorder) handler(status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.paths = append(r.paths, req.URL.RequestURI())
		r.mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

func check(t *testing.T, p *Provider) {
	t.Helper()
	tiles, issues, err := p.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tiles) != 2 || tiles[0].Ref.Name != "alpha" || tiles[1].Ref.Name != "zeta" {
		t.Fatalf("tiles = %+v", tiles)
	}
	a, z := tiles[0], tiles[1]
	if a.ID != "custom" || a.HealthRef != "docker:alpha" || a.Ref.Provider != config.ProviderDocker {
		t.Errorf("alpha = %+v", a)
	}
	if z.ID != "docker.zeta" || z.Title != "Zeta" || z.Href != "https://zeta.home.example" ||
		z.Group != "Apps" || z.HealthRef != "docker:zeta" {
		t.Errorf("zeta = %+v", z)
	}
	if len(issues) != 1 || issues[0].Ref.Name != "bad" || issues[0].Key != "ezdash.order" {
		t.Errorf("issues = %+v", issues)
	}
}

func TestUnixSocketDiscovery(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "docker.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix sockets unavailable: %v", err)
	}
	rec := &recorder{}
	srv := &http.Server{Handler: rec.handler(200, containersJSON)}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	p, err := New(config.DockerDiscovery{Endpoint: "unix://" + sock}, false)
	if err != nil {
		t.Fatal(err)
	}
	check(t, p)
}

func TestTCPDiscovery(t *testing.T) {
	srv := httptest.NewServer((&recorder{}).handler(200, containersJSON))
	t.Cleanup(srv.Close)
	p, err := New(config.DockerDiscovery{Endpoint: "tcp://" + strings.TrimPrefix(srv.URL, "http://")}, false)
	if err != nil {
		t.Fatal(err)
	}
	check(t, p)
}

func TestOnlyContainersEndpointCalled(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(rec.handler(200, "[]"))
	t.Cleanup(srv.Close)
	p, _ := New(config.DockerDiscovery{Endpoint: "tcp://" + strings.TrimPrefix(srv.URL, "http://")}, false)
	for range 2 {
		if _, _, err := p.List(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range rec.paths {
		if path != "/containers/json?all=1" {
			t.Errorf("unexpected request %q", path)
		}
	}
	if len(rec.paths) != 2 {
		t.Errorf("requests = %v", rec.paths)
	}
}

func TestBadEndpointScheme(t *testing.T) {
	for _, ep := range []string{"http://x:2375", "https://x", "ssh://x", "unix://", "unix://host/x", "tcp://", "x"} {
		if _, err := New(config.DockerDiscovery{Endpoint: ep}, false); err == nil {
			t.Errorf("endpoint %q accepted", ep)
		}
	}
}

func TestHomepageLabelsCompat(t *testing.T) {
	body := `[{"Names":["/wiki"],"Labels":{"homepage.group":"Docs","homepage.name":"Wiki","homepage.href":"https://wiki.home.example","homepage.widget.key":"secret"}}]`
	srv := httptest.NewServer((&recorder{}).handler(200, body))
	t.Cleanup(srv.Close)
	ep := "tcp://" + strings.TrimPrefix(srv.URL, "http://")
	off, _ := New(config.DockerDiscovery{Endpoint: ep}, false)
	if tiles, _, _ := off.List(context.Background()); len(tiles) != 0 {
		t.Fatalf("compat off: %+v", tiles)
	}
	on, _ := New(config.DockerDiscovery{Endpoint: ep}, true)
	tiles, _, err := on.List(context.Background())
	if err != nil || len(tiles) != 1 {
		t.Fatalf("compat on: %+v %v", tiles, err)
	}
	if tl := tiles[0]; tl.Title != "Wiki" || tl.Group != "Docs" || tl.Href != "https://wiki.home.example" || tl.HealthRef != "docker:wiki" {
		t.Errorf("tile = %+v", tl)
	}
}

func hint(err error) string {
	var h discovery.Hinter
	if errors.As(err, &h) {
		return h.Hint()
	}
	return ""
}

func TestErrors(t *testing.T) {
	p, _ := New(config.DockerDiscovery{Endpoint: "unix://" + filepath.Join(t.TempDir(), "none.sock")}, false)
	_, _, err := p.List(context.Background())
	if err == nil || !strings.Contains(err.Error(), "cannot reach unix://") ||
		!strings.Contains(err.Error(), "(mount the socket or use a socket proxy)") || !strings.Contains(hint(err), "read-only") {
		t.Errorf("socket missing: %v / %q", err, hint(err))
	}

	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	_ = l.Close()
	p, _ = New(config.DockerDiscovery{Endpoint: "tcp://" + addr}, false)
	if _, _, err = p.List(context.Background()); err == nil || !strings.Contains(hint(err), "socket proxy address") {
		t.Errorf("refused: %v / %q", err, hint(err))
	}

	srv := httptest.NewServer((&recorder{}).handler(403, "forbidden"))
	t.Cleanup(srv.Close)
	p, _ = New(config.DockerDiscovery{Endpoint: "tcp://" + strings.TrimPrefix(srv.URL, "http://")}, false)
	if _, _, err = p.List(context.Background()); err == nil || !strings.Contains(hint(err), "CONTAINERS=1") {
		t.Errorf("403: %v / %q", err, hint(err))
	}

	big := httptest.NewServer((&recorder{}).handler(200, "["+strings.Repeat(" ", maxBody+1)+"]"))
	t.Cleanup(big.Close)
	p, _ = New(config.DockerDiscovery{Endpoint: "tcp://" + strings.TrimPrefix(big.URL, "http://")}, false)
	if _, _, err = p.List(context.Background()); err == nil || !strings.Contains(err.Error(), "response too large") || hint(err) == "" {
		t.Errorf("too large: %v", err)
	}
}

var _ discovery.HealthProvider = (*Provider)(nil)

func TestHealthFromContainerList(t *testing.T) {
	body := `[
 {"Names":["/web"],"State":"running","Status":"Up 3 hours (healthy)"},
 {"Names":["/db"],"State":"running","Status":"Up 2 hours (unhealthy)"},
 {"Names":["/job"],"State":"exited","Status":"Exited (0) 1 hour ago","Labels":{"ezdash.enable":"true"}},
 {"Names":["/new"],"State":"running","Status":"Up 5 seconds (health: starting)"},
 {"Names":[],"State":"running","Status":"Up 1 minute"}
]`
	rec := &recorder{}
	srv := httptest.NewServer(rec.handler(200, body))
	t.Cleanup(srv.Close)
	p, _ := New(config.DockerDiscovery{Endpoint: "tcp://" + strings.TrimPrefix(srv.URL, "http://")}, false)
	got, err := p.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"docker:web": "ok", "docker:db": "error", "docker:job": "error", "docker:new": "warn"}
	if len(got) != len(want) {
		t.Fatalf("health = %+v", got)
	}
	for k, st := range want {
		if got[k].Status != st {
			t.Errorf("%s = %+v, want %s", k, got[k], st)
		}
	}
	if got["docker:db"].Detail != "docker: unhealthy" {
		t.Errorf("detail = %q", got["docker:db"].Detail)
	}
	if len(rec.paths) != 1 || rec.paths[0] != "/containers/json?all=1" {
		t.Errorf("requests = %v", rec.paths)
	}

	bad := httptest.NewServer((&recorder{}).handler(403, "forbidden"))
	t.Cleanup(bad.Close)
	p, _ = New(config.DockerDiscovery{Endpoint: "tcp://" + strings.TrimPrefix(bad.URL, "http://")}, false)
	if _, err := p.Health(context.Background()); err == nil || !strings.Contains(hint(err), "CONTAINERS=1") {
		t.Errorf("403: %v", err)
	}
}
