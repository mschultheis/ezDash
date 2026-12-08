package history

import (
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestStoreStats(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	testutil.Eq(t, s.Stats().Series, 0)
	for i := range 2 {
		at := t0.Add(time.Duration(i*30) * time.Second)
		e.clock.Set(at)
		s.Record("prom", "up", at, val(map[string]string{"job": "a"}, float64(i)))
	}
	s.Record("prom", "up", t0, val(map[string]string{"job": "b"}, 1))
	s.mu.Lock()
	err := s.flush()
	s.mu.Unlock()
	testutil.Require(t, err == nil, err)
	st := s.Stats()
	testutil.Eq(t, st.Series, 2)
	testutil.Eq(t, st.Points, 3)
	testutil.Require(t, st.FileBytes > 0, "file bytes ", st.FileBytes)
}
