package engine

import "github.com/mschultheis/ezdash/internal/config"

// ValueStatus returns the status (ok, warn, error, unknown) the engine gives
// value v of binding b from its warn, crit and below thresholds. Template
// tests use it to check that a threshold marks the right values.
func ValueStatus(b config.Binding, v *float64) string { return valueStatus(b, v) }
