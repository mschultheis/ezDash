package source

import "context"

// Result is a rich query result. Texts and Points are optional; when set they
// are parallel to Samples. Status is "", "ok", "warn" or "error" as reported
// by the source.
type Result struct {
	Samples []Sample
	Texts   []string
	Status  string
	Message string
	// Points holds history points delivered by the source itself (script series).
	Points [][]Point
}

// Querier runs a query and returns a rich Result. The engine prefers it over
// Instant.
type Querier interface {
	Query(ctx context.Context, query string) (Result, error)
}
