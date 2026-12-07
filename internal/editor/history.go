package editor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	historyDir  = ".history"
	historyKeep = 50
	idTime      = "20060102T150405.000000000Z"
)

var idRe = regexp.MustCompile(`^\d{8}T\d{6}\.\d{9}Z-[0-9a-f]{16}$`)

// HistoryEntry describes one saved previous version of a file.
type HistoryEntry struct {
	ID      string
	Time    time.Time
	Version string
	Size    int
}

// History lists the saved versions of name, newest first.
func (s *Store) History(name string) ([]HistoryEntry, error) {
	if !ValidName(name) {
		return nil, ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok, err := s.historyDirsOK(name); err != nil {
		return nil, err
	} else if !ok {
		return []HistoryEntry{}, nil
	}
	ids, err := s.historyIDs(name)
	if err != nil {
		return nil, err
	}
	out := make([]HistoryEntry, 0, len(ids))
	dir := s.historyPath(name)
	for _, id := range slices.Backward(ids) {
		fi, err := os.Lstat(filepath.Join(dir, id+".yaml"))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		t, _ := time.Parse(idTime, id[:len(idTime)])
		out = append(out, HistoryEntry{ID: id, Time: t, Version: id[len(idTime)+1:], Size: int(fi.Size())})
	}
	return out, nil
}

// HistoryRead returns the content of history entry id of name.
func (s *Store) HistoryRead(name, id string) ([]byte, error) {
	if !ValidName(name) {
		return nil, ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.historyReadLocked(name, id)
}

func (s *Store) historyReadLocked(name, id string) ([]byte, error) {
	if !idRe.MatchString(id) {
		return nil, fmt.Errorf("%w: invalid history id", ErrNotFound)
	}
	if ok, err := s.historyDirsOK(name); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	b, _, exists, err := readRegular(filepath.Join(s.historyPath(name), id+".yaml"))
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}
	return b, nil
}

func (s *Store) historyPath(name string) string {
	return filepath.Join(s.dir, historyDir, name)
}

// historyIDs returns the ids of name's history, oldest first. A missing
// history directory yields no ids.
func (s *Store) historyIDs(name string) ([]string, error) {
	ents, err := os.ReadDir(s.historyPath(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range ents {
		id, ok := strings.CutSuffix(e.Name(), ".yaml")
		if ok && idRe.MatchString(id) && e.Type().IsRegular() {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids) // the id layout sorts chronologically
	return ids, nil
}

// historyDirsOK reports whether name's history directory exists, refusing
// .history or .history/<name> if either is not a real directory (e.g. a
// symlink).
func (s *Store) historyDirsOK(name string) (bool, error) {
	for _, d := range []string{filepath.Join(s.dir, historyDir), s.historyPath(name)} {
		fi, err := os.Lstat(d)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !fi.IsDir() {
			return false, fmt.Errorf("%s is not a directory", filepath.Base(d))
		}
	}
	return true, nil
}

// ensureDir creates dir with mode 0700 if missing and refuses anything that
// is not a real directory (e.g. a symlink).
func ensureDir(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", filepath.Base(dir))
	}
	return nil
}

// addHistory saves old (the content being replaced) and prunes name's
// history to the newest historyKeep entries. Must be called with s.mu held.
func (s *Store) addHistory(name string, old []byte) error {
	if err := ensureDir(filepath.Join(s.dir, historyDir)); err != nil {
		return err
	}
	dir := s.historyPath(name)
	if err := ensureDir(dir); err != nil {
		return err
	}
	v := Version(old)
	t := s.now().UTC()
	// Keep ids strictly increasing even if the clock steps back, so pruning
	// (oldest ids first) never removes the entry written now.
	ids, err := s.historyIDs(name)
	if err != nil {
		return err
	}
	if len(ids) > 0 {
		last := ids[len(ids)-1]
		if newest, perr := time.Parse(idTime, last[:len(idTime)]); perr == nil && !t.After(newest) {
			t = newest.Add(time.Nanosecond)
		}
	}
	var f *os.File
	for range 1000 {
		p := filepath.Join(dir, t.Format(idTime)+"-"+v+".yaml")
		f, err = os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
		t = t.Add(time.Nanosecond) // same instant (e.g. fake clock): next free slot
	}
	if err != nil {
		return err
	}
	_, err = f.Write(old)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return err
	}
	return s.prune(name)
}

func (s *Store) prune(name string) error {
	ids, err := s.historyIDs(name)
	if err != nil {
		return err
	}
	for len(ids) > historyKeep {
		if err := os.Remove(filepath.Join(s.historyPath(name), ids[0]+".yaml")); err != nil {
			return err
		}
		ids = ids[1:]
	}
	return nil
}
