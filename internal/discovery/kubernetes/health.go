package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/mschultheis/ezdash/internal/discovery"
)

const sliceGroup = "/apis/discovery.k8s.io/v1"

// endpointSlice is the part of a discovery.k8s.io/v1 EndpointSlice the
// health poll reads.
type endpointSlice struct {
	Metadata struct {
		Namespace string            `json:"namespace"`
		Labels    map[string]string `json:"labels"`
	} `json:"metadata"`
	Endpoints []struct {
		Addresses  []string `json:"addresses"`
		Conditions struct {
			Ready       *bool `json:"ready"`
			Terminating *bool `json:"terminating"`
		} `json:"conditions"`
		TargetRef *struct {
			Kind      string `json:"kind"`
			Namespace string `json:"namespace"`
			Name      string `json:"name"`
		} `json:"targetRef"`
	} `json:"endpoints"`
}

// Health implements discovery.HealthProvider: the readiness of the
// endpoints behind every Service, keyed k8s:<namespace>/<service>, from
// the EndpointSlices of all namespaces or of the configured ones. All
// endpoints ready → ok, some → warn, none (or no endpoints) → error.
func (p *Provider) Health(ctx context.Context) (map[string]discovery.HealthStatus, error) {
	paths := []string{sliceGroup + "/endpointslices"}
	if len(p.cfg.Namespaces) > 0 {
		paths = paths[:0]
		for _, ns := range p.cfg.Namespaces {
			paths = append(paths, sliceGroup+"/namespaces/"+url.PathEscape(ns)+"/endpointslices")
		}
	}
	var all []endpointSlice
	for _, path := range paths {
		items, err := getItems[endpointSlice](ctx, p.c, path)
		var se *statusError
		switch {
		case errors.As(err, &se) && se.code == http.StatusForbidden:
			return nil, &hintError{msg: "kubernetes health: listing endpointslices: forbidden",
				hint: "allow list on endpointslices (apply deploy/kubernetes/discovery-rbac.yaml)"}
		case err != nil:
			return nil, fmt.Errorf("kubernetes health: %w", err)
		}
		all = append(all, items...)
	}
	return sliceHealth(all), nil
}

// sliceHealth merges the slices of each Service. An endpoint is counted
// once per pod (dual-stack Services have one slice per IP family) and is
// ready only if every slice says so; a nil ready condition counts as ready
// (Kubernetes semantics), terminating endpoints are not counted.
func sliceHealth(slices []endpointSlice) map[string]discovery.HealthStatus {
	type svc struct{ ready map[string]bool }
	byKey := map[string]*svc{}
	for _, s := range slices {
		name := s.Metadata.Labels["kubernetes.io/service-name"]
		if name == "" {
			continue // a slice not managed for a Service
		}
		key := "k8s:" + s.Metadata.Namespace + "/" + name
		v := byKey[key]
		if v == nil {
			v = &svc{ready: map[string]bool{}}
			byKey[key] = v
		}
		for _, e := range s.Endpoints {
			if c := e.Conditions.Terminating; c != nil && *c {
				continue
			}
			id := strings.Join(e.Addresses, ",")
			if r := e.TargetRef; r != nil && r.Name != "" {
				id = r.Kind + "/" + r.Namespace + "/" + r.Name
			}
			ready := e.Conditions.Ready == nil || *e.Conditions.Ready
			if old, seen := v.ready[id]; seen {
				ready = ready && old
			}
			v.ready[id] = ready
		}
	}
	out := make(map[string]discovery.HealthStatus, len(byKey))
	for key, v := range byKey {
		total, ready := len(v.ready), 0
		for _, r := range v.ready {
			if r {
				ready++
			}
		}
		st := discovery.HealthStatus{Status: discovery.StatusWarn, Detail: fmt.Sprintf("kubernetes: %d/%d ready", ready, total)}
		switch {
		case total == 0:
			st = discovery.HealthStatus{Status: discovery.StatusError, Detail: "kubernetes: no endpoints"}
		case ready == total:
			st.Status = discovery.StatusOK
		case ready == 0:
			st.Status = discovery.StatusError
		}
		out[key] = st
	}
	return out
}
