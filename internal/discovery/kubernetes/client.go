// Package kubernetes lists Ingresses, Traefik IngressRoutes and Services of
// the cluster ezDash runs in and turns annotated ones into discovered tiles
// (spec §6.4). It speaks plain HTTPS to the API server with the service
// account token; there is no client library.
package kubernetes

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
)

const (
	saDir      = "/var/run/secrets/kubernetes.io/serviceaccount"
	maxBody    = 32 << 20
	apiTimeout = 15 * time.Second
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

// statusError is a non-200 answer of the API server.
type statusError struct{ code int }

func (e *statusError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

// client is a minimal read-only Kubernetes API client.
type client struct {
	base  string
	token func() string
	httpc *http.Client
}

// getList GETs path and decodes the list answer into objects.
func (c *client) getList(ctx context.Context, path string) ([]object, error) {
	return getItems[object](ctx, c, path)
}

// getItems GETs path and decodes the items of the list answer. A non-200
// answer is a *statusError, a transport failure a hinted error.
func getItems[T any](ctx context.Context, c *client, path string) ([]T, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	t := c.token()
	if t == "" {
		return nil, &hintError{msg: "kubernetes discovery: service account token unreadable",
			hint: "set automountServiceAccountToken: true on the ezDash pod (see deploy/kubernetes/deployment.yaml)"}
	}
	req.Header.Set("Authorization", "Bearer "+t)
	resp, err := c.httpc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &hintError{msg: "kubernetes discovery: API server unreachable", err: err,
			hint: "API unreachable: check the NetworkPolicy egress to the API server"}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return nil, &statusError{code: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(body) > maxBody {
		return nil, &hintError{msg: "kubernetes discovery: response too large",
			hint: "limit discovery.kubernetes.namespaces or kinds"}
	}
	var list struct {
		Items []T `json:"items"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return list.Items, nil
}

// NewInCluster returns a provider using the pod's service account.
func NewInCluster(cfgK config.KubeDiscovery, homepageCompat bool) (*Provider, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	tokenPath := saDir + "/token"
	if _, err := os.ReadFile(tokenPath); err != nil || host == "" || port == "" {
		return nil, &hintError{msg: "kubernetes discovery: not running in a cluster (no service account token)",
			hint: "not running in a cluster: run ezDash in Kubernetes or disable discovery.kubernetes"}
	}
	ca, err := os.ReadFile(saDir + "/ca.crt")
	if err != nil {
		return nil, fmt.Errorf("kubernetes discovery: read CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("kubernetes discovery: no certificate in ca.crt")
	}
	httpc := &http.Client{Timeout: apiTimeout, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}}
	token := func() string { // projected tokens rotate: read on every poll
		b, err := os.ReadFile(tokenPath)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	return newProvider("https://"+net.JoinHostPort(host, port), token, httpc, cfgK, homepageCompat), nil
}
