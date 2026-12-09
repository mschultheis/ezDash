// Package check performs HTTP and TCP reachability checks and reads platform
// health (Docker healthchecks, Kubernetes readiness) for docker/kubernetes
// checks. Result details are short fixed phrases and never contain the
// target URL (it may embed credentials).
package check

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/netdesc"
)

// Result is the outcome of one reachability check.
type Result struct {
	Up        bool   `json:"up"`
	LatencyMs int64  `json:"latencyMs"`
	Detail    string `json:"detail,omitempty"`
	// Status is set by docker/kubernetes checks: ok, warn, error, or
	// unknown while the provider has not answered yet. Empty for http/tcp,
	// where Up decides.
	Status string `json:"status,omitempty"`
	// Class (a source.Class*) and Hint explain a check that could not be
	// answered, e.g. a disabled discovery provider; the engine shows them
	// as the tile's error class and hint.
	Class string `json:"-"`
	Hint  string `json:"-"`
}

// Run executes the configured check without platform health: docker and
// kubernetes checks report that their provider is not enabled.
func Run(ctx context.Context, c config.Check, timeout time.Duration) Result {
	return Health{}.Run(ctx, c, timeout)
}

// Run executes the configured check; docker and kubernetes checks read h.
func (h Health) Run(ctx context.Context, c config.Check, timeout time.Duration) Result {
	switch {
	case c.Docker != "":
		return h.platform(h.Docker, "docker", "docker:"+c.Docker, fmt.Sprintf("container %q not found", c.Docker))
	case c.Kubernetes != "":
		return h.platform(h.Kubernetes, "kubernetes", "k8s:"+c.Kubernetes, "service "+c.Kubernetes+" not found")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	var r Result
	switch {
	case c.HTTP != "":
		r = runHTTP(ctx, c.HTTP, timeout)
	case c.TCP != "":
		r = runTCP(ctx, c.TCP, timeout)
	default:
		return Result{Up: false, Detail: "no check configured"}
	}
	r.LatencyMs = time.Since(start).Milliseconds()
	return r
}

func runHTTP(ctx context.Context, url string, timeout time.Duration) Result {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Result{Detail: "invalid url"}
	}
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{Detail: describe(err)}
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 4096)
	if resp.StatusCode >= 500 {
		return Result{Detail: "HTTP " + strconv.Itoa(resp.StatusCode)}
	}
	return Result{Up: true}
}

func runTCP(ctx context.Context, addr string, timeout time.Duration) Result {
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return Result{Detail: describe(err)}
	}
	conn.Close()
	return Result{Up: true}
}

// describe maps an error to a short generic phrase; never the raw error text.
func describe(err error) string { return netdesc.Describe(err) }
