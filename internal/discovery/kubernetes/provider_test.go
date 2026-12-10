package kubernetes

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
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
	files := map[string]string{"ingresses": "ingresses.json", "ingressroutes": "ingressroutes.json", "services": "services.json",
		"endpointslices": "endpointslices.json"}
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

func TestTLSForeignCARejected(t *testing.T) {
	f := newFakeAPI(t, "tok")
	// a client whose trust store lacks the server's CA must refuse it
	httpc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: x509.NewCertPool(), MinVersion: tls.VersionTLS12}}}
	p := newProvider(f.srv.URL, func() string { return "tok" }, httpc, allKinds(), false)
	if _, _, err := p.List(context.Background()); err == nil {
		t.Fatal("certificate of an unknown CA was accepted")
	}
	if len(f.paths) != 0 {
		t.Errorf("request reached the server: %v", f.paths)
	}
}

func TestTwoNamespacesUnionSorted(t *testing.T) {
	f := newFakeAPI(t, "tok")
	cfg := allKinds()
	cfg.Kinds = []string{"ingress"}
	cfg.Namespaces = []string{"zzz", "media"}
	tiles, _, err := f.provider(func() string { return "tok" }, cfg, false).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(f.paths) != 2 || !strings.Contains(f.paths[0], "/namespaces/zzz/") || !strings.Contains(f.paths[1], "/namespaces/media/") {
		t.Errorf("paths = %v", f.paths)
	}
	if _, ok := byID(tiles, "k8s.ingress.media.jellyfin"); !ok {
		t.Error("media tiles missing")
	}
	// both namespaces answer with the same fixture: results are the union, sorted
	f2 := newFakeAPI(t, "tok")
	cfg.Namespaces = []string{"media", "media"}
	tiles, _, err = f2.provider(func() string { return "tok" }, cfg, false).List(context.Background())
	if err != nil || len(tiles) != 4 {
		t.Fatalf("err=%v tiles=%d", err, len(tiles))
	}
	for i := 1; i < len(tiles); i++ {
		if tiles[i-1].Ref.Name > tiles[i].Ref.Name {
			t.Errorf("not sorted: %s before %s", tiles[i-1].Ref.Name, tiles[i].Ref.Name)
		}
	}
}

func TestIngressTLSOtherHostIsHTTP(t *testing.T) {
	href, _ := ingressInfo(mustObject(t, `{"spec":{"tls":[{"hosts":["other.home.example"]}],"rules":[{"host":"a.home.example"}]}}`))
	if href != "http://a.home.example" {
		t.Errorf("href = %q", href)
	}
}

func TestIngressRouteWithoutTLSIsHTTP(t *testing.T) {
	href, _ := routeInfo(mustObject(t, "{\"spec\":{\"routes\":[{\"match\":\"Host(`a.home.example`)\"}]}}"))
	if href != "http://a.home.example" {
		t.Errorf("href = %q", href)
	}
}

func mustObject(t *testing.T, s string) object {
	t.Helper()
	var o object
	if err := json.Unmarshal([]byte(s), &o); err != nil {
		t.Fatal(err)
	}
	return o
}

// I2: answers that say nothing about the kind (401, 429, 5xx) fail the
// poll, so the manager keeps the last snapshot instead of dropping tiles.
func TestTransientStatusFailsPoll(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		f := newFakeAPI(t, "tok")
		f.status["/api/v1/services"] = code
		tiles, issues, err := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", code)) || tiles != nil || issues != nil {
			t.Errorf("%d: err=%v tiles=%d issues=%v", code, err, len(tiles), issues)
		}
	}
	// 401 knows its fix.
	f := newFakeAPI(t, "tok")
	f.status["/api/v1/services"] = http.StatusUnauthorized
	_, _, err := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
	if hint := discovery.ErrorHint(err); !strings.Contains(hint, "token") {
		t.Errorf("401 hint = %q", hint)
	}
}

// I2: other refusals stay kind-level issues.
func TestGenericStatusIsIssue(t *testing.T) {
	f := newFakeAPI(t, "tok")
	f.status["/api/v1/services"] = http.StatusBadRequest
	_, issues, err := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, is := range issues {
		found = found || is.Error == "kind service: HTTP 400"
	}
	if !found {
		t.Errorf("issues = %+v", issues)
	}
}

// I2: a 403 in one configured namespace is an issue for that namespace; the
// other namespaces are still listed.
func TestForbiddenNamespaceKeepsOthers(t *testing.T) {
	f := newFakeAPI(t, "tok")
	f.status["/apis/networking.k8s.io/v1/namespaces/zzz/ingresses"] = http.StatusForbidden
	cfg := allKinds()
	cfg.Kinds = []string{"ingress"}
	cfg.Namespaces = []string{"media", "zzz"}
	tiles, issues, err := f.provider(func() string { return "tok" }, cfg, false).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := byID(tiles, "k8s.ingress.media.jellyfin"); !ok {
		t.Errorf("media tiles missing: %+v", tiles)
	}
	want := config.DiscoveryIssue{Ref: config.ObjectRef{Provider: config.ProviderKubernetes, Kind: "ingress", Namespace: "zzz"},
		Error: "kind ingress in namespace zzz: forbidden (apply deploy/kubernetes/discovery-rbac.yaml)"}
	if !slices.Contains(issues, want) {
		t.Errorf("issues = %+v", issues)
	}
}

func TestEmptyTokenIsHintedError(t *testing.T) {
	f := newFakeAPI(t, "tok")
	_, _, err := f.provider(func() string { return "" }, allKinds(), false).List(context.Background())
	var h discovery.Hinter
	if err == nil || !errors.As(err, &h) || !strings.Contains(h.Hint(), "automountServiceAccountToken") || len(f.paths) != 0 {
		t.Fatalf("err = %v paths = %v", err, f.paths)
	}
}

func TestIssueKeyOnlyForLabelKeys(t *testing.T) {
	f := newFakeAPI(t, "tok")
	_, issues, _ := f.provider(func() string { return "tok" }, allKinds(), false).List(context.Background())
	for _, is := range issues {
		if len(is.Key) > 64 || strings.Contains(is.Key, " ") {
			t.Errorf("bad key %q", is.Key)
		}
	}
}

var _ discovery.HealthProvider = (*Provider)(nil)

func TestEndpointSliceHealth(t *testing.T) {
	f := newFakeAPI(t, "tok")
	p := f.provider(func() string { return "tok" }, allKinds(), false)
	got, err := p.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]discovery.HealthStatus{
		"k8s:media/jellyfin": {Status: discovery.StatusWarn, Detail: "kubernetes: 1/3 ready"},
		"k8s:media/sonarr":   {Status: discovery.StatusError, Detail: "kubernetes: 0/2 ready"},
		// Two slices (IPv4 + IPv6) of one service merge; the same pod
		// counts once, a nil ready condition counts as ready, a
		// terminating endpoint not at all.
		"k8s:media/radarr": {Status: discovery.StatusOK, Detail: "kubernetes: 2/2 ready"},
		"k8s:media/empty":  {Status: discovery.StatusError, Detail: "kubernetes: no endpoints"},
	}
	if len(got) != len(want) {
		t.Fatalf("health = %+v", got)
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %+v, want %+v", k, got[k], w)
		}
	}
	f.mu.Lock()
	paths := f.paths
	f.mu.Unlock()
	if len(paths) != 1 || paths[0] != "/apis/discovery.k8s.io/v1/endpointslices" {
		t.Errorf("paths = %v", paths)
	}
}

func TestEndpointSliceHealthNamespaces(t *testing.T) {
	f := newFakeAPI(t, "tok")
	cfg := allKinds()
	cfg.Namespaces = []string{"media", "tools"}
	got, err := f.provider(func() string { return "tok" }, cfg, false).Health(context.Background())
	if err != nil || len(got) != 4 {
		t.Fatalf("health = %+v %v", got, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.paths) != 2 || f.paths[0] != "/apis/discovery.k8s.io/v1/namespaces/media/endpointslices" ||
		f.paths[1] != "/apis/discovery.k8s.io/v1/namespaces/tools/endpointslices" {
		t.Errorf("paths = %v", f.paths)
	}
}

func TestEndpointSliceHealthForbidden(t *testing.T) {
	f := newFakeAPI(t, "tok")
	f.status["/apis/discovery.k8s.io/v1/endpointslices"] = http.StatusForbidden
	_, err := f.provider(func() string { return "tok" }, allKinds(), false).Health(context.Background())
	var h discovery.Hinter
	if err == nil || !errors.As(err, &h) || !strings.Contains(h.Hint(), "endpointslices") {
		t.Fatalf("err = %v", err)
	}
}
