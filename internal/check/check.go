// Package check performs HTTP and TCP reachability checks. Result details are
// short fixed phrases and never contain the target URL (it may embed credentials).
package check

import (
	"context"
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
}

// Run executes the configured check. HTTP wins if both are set.
func Run(ctx context.Context, c config.Check, timeout time.Duration) Result {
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
