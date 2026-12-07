package config

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// seedFiles lists the regular *.yaml files at the root of fsys. Symlinks are
// followed (Kubernetes ConfigMap files are symlinks into ..data); everything
// else (directories, README, lost+found, ..data, ...) is ignored. Subdirectories
// are intentionally not seeded in M1.
func seedFiles(fsys fs.FS) []string {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		if fi, err := fs.Stat(fsys, e.Name()); err == nil && fi.Mode().IsRegular() {
			out = append(out, e.Name())
		}
	}
	return out
}

// SeedIfEmpty copies example config files into configDir when it holds no
// *.yaml file. Files come from seedDir if it contains at least one regular
// *.yaml file, otherwise from the root of fallback. It reports whether it
// seeded. A failed seed leaves no partial file set behind.
func SeedIfEmpty(configDir, seedDir string, fallback fs.FS) (bool, error) {
	existing, err := filepath.Glob(filepath.Join(configDir, "*.yaml"))
	if err != nil {
		return false, err
	}
	if len(existing) > 0 {
		return false, nil
	}
	src := fallback
	names := seedFiles(fallback)
	if seedDir != "" {
		sd := os.DirFS(seedDir)
		if n := seedFiles(sd); len(n) > 0 {
			src, names = sd, n
		}
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return false, fmt.Errorf("seed: %w", err)
	}
	var written []string
	fail := func(err error) (bool, error) {
		for _, p := range written {
			os.Remove(p)
		}
		return false, fmt.Errorf("seed: %w", err)
	}
	for _, name := range names {
		data, err := fs.ReadFile(src, name)
		if err != nil {
			return fail(err)
		}
		tmp, err := os.CreateTemp(configDir, ".seed-*")
		if err != nil {
			return fail(err)
		}
		_, werr := tmp.Write(data)
		cerr := tmp.Close()
		if werr != nil || cerr != nil {
			os.Remove(tmp.Name())
			if werr == nil {
				werr = cerr
			}
			return fail(werr)
		}
		_ = os.Chmod(tmp.Name(), 0o644)
		dst := filepath.Join(configDir, name)
		if err := os.Rename(tmp.Name(), dst); err != nil {
			os.Remove(tmp.Name())
			return fail(err)
		}
		written = append(written, dst)
	}
	return true, nil
}
