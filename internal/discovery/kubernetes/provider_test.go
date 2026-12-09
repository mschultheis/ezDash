package kubernetes

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
)

var _ discovery.Provider = (*Provider)(nil)

// fakeAPI serves testdata for the list paths and records requests.
type fakeAPI struct {
	srv    *httptest.Server
	mu     sync.Mutex
	paths  []string
	tokens []string
	status map[string]int // path -> forced status
}

func newFakeAPI(t *testing.T, token string) *fakeAPI {
	t.Helper()
	f := &fakeAPI{status: map[string]int{}}
	files := map[string]string{"ingresses": "ingresses.json", "ingressroutes": "ingressroutes.json", "services": "services.json"}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.paths = append(f.paths, r.URL.Path)
		f.tokens = append(f.tokens, r.Header.Get("Authorization"))
		code := f.status[r.URL.Path]
		f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+token && !strings.HasPrefix(token, "rot") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if code != 0 {
			http.Error(w, "nope", code)
			return
		}
		name := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		file, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile("testdata/" + file)
		if err != nil {
			t.Error(err)
		}
		if strings.Contains(r.URL.Path, "/namespaces/") && !strings.Contains(r.URL.Path, "/namespaces/media/") {
			b = []byte(`{"items":[]}`)
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPI) provider(token func() string, cfg config.KubeDiscovery, compat bool) *Provider {
	pool := x509.NewCertPool()
	pool.AddCert(f.srv.Certificate())
	httpc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	return newProvider(f.srv.URL, token, httpc, cfg, compat)
}

func allKinds() config.KubeDiscovery {
	return config.KubeDiscovery{Enabled: true, Kinds: []string{"ingress", "ingressroute", "service"}}
}

func byID(tiles []config.DiscoveredTile, id string) (config.DiscoveredTile, bool) {
	for _, t := range tiles {
		if t.ID == id {
			return t, true
		}
	}
	return config.DiscoveredTile{}, false
}

func TestIngressDiscovered(t *testing.T) {
	f := newFakeAPI(t, "tok")
	tiles, issues, err := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	j, ok := byID(tiles, "k8s.ingress.media.jellyfin")
	if !ok {
		t.Fatalf("jellyfin missing: %+v", tiles)
	}
	if j.Href != "https://jellyfin.home.example" || j.Group != "Media" || j.Template != "jellyfin" ||
		j.Params["url"] != "http://jellyfin.media.svc:8096" || j.HealthRef != "k8s:media/jellyfin-web" {
		t.Errorf("jellyfin = %+v", j)
	}
	if p, _ := byID(tiles, "k8s.ingress.media.plain"); p.Href != "http://plain.home.example" {
		t.Errorf("plain href = %q", p.Href)
	}
	if _, ok := byID(tiles, "k8s.ingress.media.ignored"); ok {
		t.Error("unannotated ingress became a tile")
	}
	if len(issues) != 1 || issues[0].Ref.Name != "bad" || issues[0].Key != "ezdash.io/order" {
		t.Errorf("issues = %+v", issues)
	}
}

func TestIngressRouteHostParsed(t *testing.T) {
	f := newFakeAPI(t, "tok")
	tiles, _, err := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	g, ok := byID(tiles, "k8s.ingressroute.monitoring.grafana")
	if !ok || g.Href != "https://grafana.home.example" || g.HealthRef != "k8s:monitoring/grafana" {
		t.Errorf("grafana = %+v ok=%v", g, ok)
	}
}

func TestServiceWithoutHref(t *testing.T) {
	f := newFakeAPI(t, "tok")
	tiles, _, err := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	d, ok := byID(tiles, "k8s.service.tools.dozzle")
	if !ok || d.Href != "" || d.Title != "Dozzle" || d.HealthRef != "k8s:tools/dozzle" {
		t.Errorf("dozzle = %+v ok=%v", d, ok)
	}
}

func TestNamespacesFilter(t *testing.T) {
	f := newFakeAPI(t, "tok")
	cfg := allKinds()
	cfg.Namespaces = []string{"media"}
	if _, _, err := f.provider(func() string { return "tok" }, cfg, false).List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.paths) != 3 {
		t.Fatalf("paths = %v", f.paths)
	}
	for _, p := range f.paths {
		if !strings.Contains(p, "/namespaces/media/") {
			t.Errorf("non-namespaced request %q", p)
		}
	}
}

func TestKindsRespected(t *testing.T) {
	f := newFakeAPI(t, "tok")
	cfg := allKinds()
	cfg.Kinds = []string{"service"}
	if _, _, err := f.provider(func() string { return "tok" }, cfg, false).List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.paths) != 1 || f.paths[0] != "/api/v1/services" {
		t.Errorf("paths = %v", f.paths)
	}
}

func TestForbiddenKindIsIssue(t *testing.T) {
	f := newFakeAPI(t, "tok")
	f.status["/api/v1/services"] = http.StatusForbidden
	tiles, issues, err := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := byID(tiles, "k8s.ingress.media.jellyfin"); !ok {
		t.Error("other kinds must still be listed")
	}
	want := "kind service: forbidden (apply deploy/kubernetes/discovery-rbac.yaml)"
	var found bool
	for _, is := range issues {
		found = found || is.Error == want
	}
	if !found {
		t.Errorf("issues = %+v", issues)
	}
}

func TestMissingCRDIsIssue(t *testing.T) {
	f := newFakeAPI(t, "tok")
	f.status["/apis/traefik.io/v1alpha1/ingressroutes"] = http.StatusNotFound
	tiles, issues, err := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := byID(tiles, "k8s.service.tools.dozzle"); !ok {
		t.Error("other kinds must still be listed")
	}
	var found bool
	for _, is := range issues {
		found = found || is.Error == "kind ingressroute: CRD not installed"
	}
	if !found {
		t.Errorf("issues = %+v", issues)
	}
}

func TestTokenReReadEachPoll(t *testing.T) {
	f := newFakeAPI(t, "rot")
	n := 0
	p := f.provider(func() string { n++; return "rot" + string(rune('0'+n)) }, config.KubeDiscovery{Kinds: []string{"service"}}, false)
	for range 2 {
		if _, _, err := p.List(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.tokens) != 2 || f.tokens[0] != "Bearer rot1" || f.tokens[1] != "Bearer rot2" {
		t.Errorf("tokens = %v", f.tokens)
	}
}

func TestHomepageCompatAnnotations(t *testing.T) {
	f := newFakeAPI(t, "tok")
	for _, compat := range []bool{false, true} {
		tiles, _, err := f.provider(func() string { return "tok" }, allKinds(), compat).List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		hp, ok := byID(tiles, "k8s.ingress.media.hp")
		if ok != compat {
			t.Fatalf("compat=%v: hp present = %v", compat, ok)
		}
		if compat && (hp.Title != "Homepage Name" || hp.Group != "Apps" || hp.Href != "http://hp.home.example" || len(hp.Params) != 0) {
			t.Errorf("hp = %+v", hp)
		}
	}
}

func TestUnreachableIsHintedError(t *testing.T) {
	f := newFakeAPI(t, "tok")
	p := f.provider(func() string { return "tok" }, allKinds(), false)
	f.srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err := p.List(ctx)
	var h discovery.Hinter
	if err == nil || !errors.As(err, &h) || !strings.Contains(h.Hint(), "NetworkPolicy") {
		t.Fatalf("err = %v", err)
	}
}

func TestNotInClusterIsHintedError(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	_, err := NewInCluster(allKinds(), false)
	var h discovery.Hinter
	if err == nil || !errors.As(err, &h) || !strings.Contains(err.Error(), "not running in a cluster") {
		t.Fatalf("err = %v", err)
	}
}
