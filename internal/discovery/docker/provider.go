// Package docker lists the containers of a Docker host and turns labelled
// ones into discovered tiles (spec §6.4). It speaks the Engine API over a
// Unix socket or plain TCP (a socket proxy); there is no Docker SDK and the
// only endpoint used is GET /containers/json, for both the tiles and their
// health (spec §6.6).
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
)

const (
	maxBody    = 32 << 20
	apiTimeout = 15 * time.Second
	// listPath asks for all containers, not only running ones, so a stopped
	// container keeps its tile (its health turns red instead of the tile
	// vanishing). No inspect calls: a socket proxy with CONTAINERS=1 suffices.
	listPath = "/containers/json?all=1"
)

// hintError is an error that knows how to fix itself (discovery.Hinter).
type hintError struct {
	msg, hint string
	err       error
}

func (e *hintError) Error() string {
	if e.err != nil {
		return e.msg + ": " + e.err.Error()
	}
	return e.msg
}
func (e *hintError) Unwrap() error { return e.err }
func (e *hintError) Hint() string  { return e.hint }

// Provider is the Docker discovery provider.
type Provider struct {
	endpoint string
	base     string
	httpc    *http.Client
	compat   bool
	tcp      bool
}

// New returns a provider for cfg.Endpoint: unix:///path or tcp://host:port.
func New(cfg config.DockerDiscovery, compat bool) (*Provider, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("docker discovery: bad endpoint %q: %w", cfg.Endpoint, err)
	}
	p := &Provider{endpoint: cfg.Endpoint, compat: compat}
	tr := &http.Transport{DisableKeepAlives: true}
	switch u.Scheme {
	case "unix":
		if u.Path == "" || u.Host != "" {
			return nil, fmt.Errorf("docker discovery: endpoint %q: use unix:///path/to/socket", cfg.Endpoint)
		}
		sock := u.Path
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		}
		p.base = "http://docker"
	case "tcp":
		if u.Host == "" || u.Path != "" && u.Path != "/" {
			return nil, fmt.Errorf("docker discovery: endpoint %q: use tcp://host:port", cfg.Endpoint)
		}
		p.base, p.tcp = "http://"+u.Host, true
	default:
		return nil, fmt.Errorf("docker discovery: endpoint %q: scheme must be unix or tcp", cfg.Endpoint)
	}
	p.httpc = &http.Client{Timeout: apiTimeout, Transport: tr}
	return p, nil
}

// Name implements discovery.Provider.
func (*Provider) Name() string { return config.ProviderDocker }

type container struct {
	Names  []string          `json:"Names"`
	Labels map[string]string `json:"Labels"`
	// State is running, exited, ...; Status the human text that carries
	// the healthcheck result, e.g. "Up 3 hours (healthy)".
	State  string `json:"State"`
	Status string `json:"Status"`
}

// name is the container name without the leading slash ("" if unnamed).
func (c container) name() string {
	if len(c.Names) == 0 {
		return ""
	}
	return strings.TrimPrefix(c.Names[0], "/")
}

// Health implements discovery.HealthProvider: the health of every
// container, labelled or not, keyed docker:<container name>. It uses the
// same list call as List, so a socket proxy with CONTAINERS=1 suffices.
func (p *Provider) Health(ctx context.Context) (map[string]discovery.HealthStatus, error) {
	cs, err := p.containers(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]discovery.HealthStatus, len(cs))
	for _, c := range cs {
		if n := c.name(); n != "" {
			out["docker:"+n] = discovery.ParseDockerStatus(c.State, c.Status)
		}
	}
	return out, nil
}

// List implements discovery.Provider. A transport failure or non-200 answer
// fails the whole poll (the manager keeps the last snapshot).
func (p *Provider) List(ctx context.Context) ([]config.DiscoveredTile, []config.DiscoveryIssue, error) {
	cs, err := p.containers(ctx)
	if err != nil {
		return nil, nil, err
	}
	type named struct {
		name string
		c    container
	}
	var all []named
	for _, c := range cs {
		if n := c.name(); n != "" {
			all = append(all, named{n, c})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].name < all[j].name })
	var tiles []config.DiscoveredTile
	var issues []config.DiscoveryIssue
	for _, n := range all {
		ref := config.ObjectRef{Provider: config.ProviderDocker, Kind: "container", Name: n.name}
		t, ok, err := discovery.FromLabels(discovery.DockerPrefix, n.c.Labels, ref, "", p.compat)
		if err != nil {
			msg := err.Error()
			key, _, _ := strings.Cut(msg, ":")
			if len(key) > 64 || strings.ContainsAny(key, " \t") || key == msg {
				key = ""
			}
			issues = append(issues, config.DiscoveryIssue{Ref: ref, Key: key, Error: msg})
			continue
		}
		if !ok {
			continue
		}
		t.HealthRef = "docker:" + n.name
		tiles = append(tiles, t)
	}
	return tiles, issues, nil
}

func (p *Provider) containers(ctx context.Context) ([]container, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+listPath, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, p.transportError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		e := &hintError{msg: fmt.Sprintf("docker discovery: %s answered HTTP %d", p.endpoint, resp.StatusCode)}
		if resp.StatusCode == http.StatusForbidden {
			e.hint = "enable CONTAINERS=1 on the socket proxy"
		}
		return nil, e
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("docker discovery: read answer: %w", err)
	}
	if len(body) > maxBody {
		return nil, &hintError{msg: "docker discovery: response too large",
			hint: "run fewer containers per Docker host or put a filtering proxy in front"}
	}
	var cs []container
	if err := json.Unmarshal(body, &cs); err != nil {
		return nil, fmt.Errorf("docker discovery: decode answer: %w", err)
	}
	return cs, nil
}

func (p *Provider) transportError(err error) error {
	msg := fmt.Sprintf("docker discovery: cannot reach %s (mount the socket or use a socket proxy)", p.endpoint)
	switch {
	case errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EACCES):
		return &hintError{msg: msg, err: err,
			hint: "permission denied: mount /var/run/docker.sock read-only or use a socket proxy"}
	case p.tcp:
		return &hintError{msg: msg, err: err, hint: "check the socket proxy address"}
	default:
		return &hintError{msg: msg, err: err,
			hint: "mount /var/run/docker.sock read-only or use a socket proxy"}
	}
}
