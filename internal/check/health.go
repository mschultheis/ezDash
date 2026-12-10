package check

import (
	"errors"
	"fmt"
	"time"

	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/source"
)

// Check status values of docker/kubernetes checks (Result.Status).
const (
	StatusOK      = discovery.StatusOK
	StatusWarn    = discovery.StatusWarn
	StatusError   = discovery.StatusError
	StatusUnknown = "unknown"
)

// HealthSource serves the platform health a discovery provider polls
// (discovery.HealthCache), keyed docker:<name> or k8s:<namespace>/<service>.
type HealthSource interface {
	Get(key string) (discovery.HealthStatus, bool)
}

// healthErr is implemented by health sources that know why a key is
// missing: discovery.ErrHealthPending before the first poll, the poll error
// after a failed one.
type healthErr interface{ Err() error }

// Health holds the health sources of the enabled discovery providers; a nil
// field means that provider is not enabled. Now is the clock for the
// "since" in details (nil: time.Now).
type Health struct {
	Docker, Kubernetes HealthSource
	Now                func() time.Time
}

// platform answers a docker or kubernetes check from src.
func (h Health) platform(src HealthSource, provider, key, notFound string) Result {
	if src == nil {
		return Result{Status: StatusError, Detail: provider + " discovery is not enabled",
			Class: source.ClassUnreachable,
			Hint:  "set discovery." + provider + ".enabled: true in ezdash.yaml"}
	}
	st, ok := src.Get(key)
	if !ok {
		var err error
		if he, is := src.(healthErr); is {
			err = he.Err()
		}
		switch {
		case errors.Is(err, discovery.ErrHealthPending):
			return Result{Status: StatusUnknown, Detail: provider + ": waiting for the first poll"}
		case err != nil: // the cache logs the cause; details stay fixed phrases
			return Result{Status: StatusError, Detail: provider + ": health unavailable",
				Class: source.ClassUnreachable, Hint: "see the ezDash log for the " + provider + " discovery error"}
		}
		hint := "check the container name"
		if provider == "kubernetes" {
			hint = "check the namespace and Service name"
		}
		return Result{Status: StatusError, Detail: notFound, Class: source.ClassNotFound, Hint: hint}
	}
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	r := Result{Up: st.Status != StatusError, Status: st.Status, Detail: st.Detail}
	if !st.Since.IsZero() {
		r.Detail += " (since " + ago(now().Sub(st.Since)) + ")"
	}
	return r
}

// ago is a coarse duration: <1 min, N min, N h, N d.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "<1 min"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d/time.Hour))
	}
	return fmt.Sprintf("%d d", int(d/(24*time.Hour)))
}
