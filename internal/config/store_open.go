package config

// OpenStore is like NewStore but never fails: if the initial load is invalid,
// the Store starts degraded (Current returns a nil Config and the load
// error) and Watch adopts the first valid configuration.
func OpenStore(dir string) *Store {
	sig := snapshot(dir)
	c, err := Load(dir)
	return &Store{dir: dir, last: sig, file: c, cfg: c, err: err, watching: make(chan struct{})}
}
