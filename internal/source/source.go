// Package source defines the data-source abstractions used by the engine.
package source

import (
	"context"
	"time"
)

// Sample is one instant-query result. A nil Value means no value (NaN/Inf).
type Sample struct {
	Labels map[string]string
	Value  *float64
}

// Point is one range-query data point; T is in Unix seconds.
type Point struct {
	T int64
	V *float64
}

// Series is one range-query series.
type Series struct {
	Labels map[string]string
	Points []Point
}

// Instant runs an instant query.
type Instant interface {
	Instant(ctx context.Context, query string) ([]Sample, error)
}

// Ranger runs a range query.
type Ranger interface {
	Range(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]Series, error)
}
