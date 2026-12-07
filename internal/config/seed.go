package config

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// SeedIfEmpty copies example config files into configDir when it holds no
// *.yaml file. Files come from seedDir if it exists and is non-empty,
// otherwise from the root of fallback. It reports whether it seeded.
func SeedIfEmpty(configDir, seedDir string, fallback fs.FS) (bool, error) {
	existing, err := filepath.Glob(filepath.Join(configDir, "*.yaml"))
	if err != nil {
		return false, err
	}
	if len(existing) > 0 {
		return false, nil
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return false, fmt.Errorf("seed: %w", err)
	}
	src := fallback
	if seedDir != "" {
		if entries, err := os.ReadDir(seedDir); err == nil && len(entries) > 0 {
			src = os.DirFS(seedDir)
		}
	}
	entries, err := fs.ReadDir(src, ".")
	if err != nil {
		return false, fmt.Errorf("seed: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := fs.ReadFile(src, e.Name())
		if err != nil {
			return false, fmt.Errorf("seed: %w", err)
		}
		if err := os.WriteFile(filepath.Join(configDir, e.Name()), data, 0o644); err != nil {
			return false, fmt.Errorf("seed: %w", err)
		}
	}
	return true, nil
}
