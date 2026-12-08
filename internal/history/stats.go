package history

import "os"

// Stats is a snapshot of the store's size.
type Stats struct {
	Series, Points int
	FileBytes      int64
}

// Stats returns the number of series and points held and the size of the
// history file (0 if it does not exist).
func (s *Store) Stats() Stats {
	s.mu.RLock()
	st := Stats{Series: len(s.series)}
	for _, se := range s.series {
		st.Points += len(se.points)
	}
	s.mu.RUnlock()
	if fi, err := os.Stat(s.path); err == nil {
		st.FileBytes = fi.Size()
	}
	return st
}
