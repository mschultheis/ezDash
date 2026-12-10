// Package editor reads and writes the editable config files (ezdash.yaml,
// sources.yaml, dashboard.yaml) with optimistic versioning, a per-file
// history, a plaintext-secret guard and full-config validation.
package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
)

// Files are the only files the editor may read or write.
var Files = []string{"ezdash.yaml", "sources.yaml", "dashboard.yaml"}

// ErrNotFound is returned for unknown file names and history ids.
var ErrNotFound = errors.New("not found")

// newFileMode is used when a file that did not exist is created.
const newFileMode fs.FileMode = 0o600

// ValidName reports whether n is exactly one of Files.
func ValidName(n string) bool { return slices.Contains(Files, n) }

// Version is the first 16 hex characters of the SHA-256 of b.
func Version(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:16]
}

// ConflictError reports that the file changed since baseVersion was read.
type ConflictError struct {
	Current []byte
	Version string
}

func (e *ConflictError) Error() string {
	return "file was changed in the meantime (current version " + e.Version + ")"
}

// ValidationError reports content that was rejected. Msg never contains
// secret values.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// Store reads and writes the editable files of one config directory. It is
// safe for concurrent use.
type Store struct {
	dir string
	r   secrets.Resolver
	now func() time.Time

	mu sync.Mutex // guards read-check-write and history updates

	discovery atomic.Pointer[discoveryFunc] // nil: no discovery (SetDiscovery)
}

// NewStore returns a Store for dir. now supplies history timestamps (nil
// means time.Now).
func NewStore(dir string, r secrets.Resolver, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{dir: dir, r: r, now: now}
}

// Read returns the content and version of name. A missing file reads as
// empty content.
func (s *Store) Read(name string) ([]byte, string, error) {
	if !ValidName(name) {
		return nil, "", ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _, _, err := readRegular(filepath.Join(s.dir, name))
	if err != nil {
		return nil, "", err
	}
	return b, Version(b), nil
}

// Write replaces name with content if its current version is baseVersion.
// The content must pass the secret guard, leave the script sources of
// sources.yaml unchanged and pass the full config validation; the
// previous content is kept in the history. Returns the new version.
func (s *Store) Write(name, baseVersion string, content []byte) (string, error) {
	if !ValidName(name) {
		return "", ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeLocked(name, baseVersion, content)
}

// Restore writes the content of history entry id back to name; see Write.
func (s *Store) Restore(name, id, baseVersion string) (string, error) {
	if !ValidName(name) {
		return "", ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.historyReadLocked(name, id)
	if err != nil {
		return "", err
	}
	return s.writeLocked(name, baseVersion, old)
}

func (s *Store) writeLocked(name, baseVersion string, content []byte) (string, error) {
	p := filepath.Join(s.dir, name)
	cur, mode, exists, err := readRegular(p)
	if err != nil {
		return "", err
	}
	if v := Version(cur); v != baseVersion {
		return "", &ConflictError{Current: cur, Version: v}
	}
	if err := checkSingleDocument(name, content); err != nil {
		return "", err
	}
	if err := checkCoreTags(name, content); err != nil {
		return "", err
	}
	if err := CheckSecrets(s.dir, name, content); err != nil {
		return "", err
	}
	cand, err := s.validate(name, content)
	if err != nil {
		return "", err
	}
	// Every file is checked: script sources live in sources.yaml, but the
	// comparison is on the whole loaded candidate.
	if err := s.checkScriptsUnchanged(cand); err != nil {
		return "", err
	}
	if exists {
		if err := s.addHistory(name, cur); err != nil {
			return "", err
		}
	} else {
		mode = newFileMode
	}
	if err := writeAtomic(p, content, mode); err != nil {
		return "", err
	}
	return Version(content), nil
}

// readRegular reads p, which must be a regular file (not a symlink). A
// missing file yields empty content and exists=false.
func readRegular(p string) (b []byte, mode fs.FileMode, exists bool, err error) {
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return []byte{}, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	if !fi.Mode().IsRegular() {
		return nil, 0, false, fmt.Errorf("%s is not a regular file", filepath.Base(p))
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, 0, false, err
	}
	defer f.Close()
	// Guard against the path being swapped between Lstat and Open.
	fi2, err := f.Stat()
	if err != nil {
		return nil, 0, false, err
	}
	if !os.SameFile(fi, fi2) {
		return nil, 0, false, fmt.Errorf("%s changed while reading", filepath.Base(p))
	}
	b, err = io.ReadAll(f)
	if err != nil {
		return nil, 0, false, err
	}
	return b, fi.Mode().Perm(), true, nil
}

// writeAtomic writes content to a temp file next to p, syncs it and renames
// it over p. The temp name does not end in .yaml so config watchers ignore it.
func writeAtomic(p string, content []byte, mode fs.FileMode) (err error) {
	dir := filepath.Dir(p)
	f, err := os.CreateTemp(dir, "."+filepath.Base(p)+".tmp-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if err = f.Chmod(mode); err != nil {
		return err
	}
	if _, err = f.Write(content); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, p); err != nil {
		return err
	}
	syncDir(dir)
	return nil
}

// syncDir makes a rename durable; errors are ignored (not all platforms
// support syncing directories).
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}
