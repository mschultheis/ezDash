package editor

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/testutil"
)

const validSources = "sources:\n  vm:\n    type: prometheus\n    url: http://vm:8428\n"

const validDashboard = `pages:
  - name: P
    groups:
      - name: G
        tiles:
          - title: L
            widget: link
            href: http://x
`

const invalidDashboard = `pages:
  - name: P
    groups:
      - name: G
        tiles:
          - title: bad
            widget: gauge
`

// fakeClock returns a clock that advances by step on every call.
func fakeClock(step time.Duration) func() time.Time {
	var mu sync.Mutex
	t := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	return func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		t = t.Add(step)
		return t
	}
}

func newTestStore(t *testing.T, step time.Duration) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "ezdash.yaml"), []byte("title: Home\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "sources.yaml"), []byte(validSources), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "dashboard.yaml"), []byte(validDashboard), 0o644))
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/secrets"}
	return NewStore(dir, r, fakeClock(step)), dir
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	must(t, err)
	return string(b)
}

func rev(n int) []byte { return []byte(validDashboard + "# rev " + itoa(n) + "\n") }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestVersion(t *testing.T) {
	// sha256("") = e3b0c44298fc1c149afbf4c8996fb924...
	testutil.Eq(t, Version(nil), "e3b0c44298fc1c14")
	testutil.Eq(t, len(Version([]byte("x"))), 16)
}

func TestReadWrite(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	c, v, err := s.Read("dashboard.yaml")
	must(t, err)
	testutil.Eq(t, string(c), validDashboard)
	testutil.Eq(t, v, Version([]byte(validDashboard)))
	nv, err := s.Write("dashboard.yaml", v, rev(1))
	must(t, err)
	testutil.Eq(t, nv, Version(rev(1)))
	testutil.Eq(t, readFile(t, filepath.Join(dir, "dashboard.yaml")), string(rev(1)))
	// No temp files are left in the config dir.
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		testutil.Require(t, e.Name() == ".history" || ValidName(e.Name()), "stray file ", e.Name())
	}
}

func TestUnknownName(t *testing.T) {
	s, _ := newTestStore(t, time.Second)
	_, _, err := s.Read("themes/a.yaml")
	testutil.Require(t, errors.Is(err, ErrNotFound), err)
	_, err = s.Write("../x.yaml", Version(nil), []byte("x"))
	testutil.Require(t, errors.Is(err, ErrNotFound), err)
	_, err = s.History("scripts.yaml")
	testutil.Require(t, errors.Is(err, ErrNotFound), err)
}

func TestWriteConflict(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	_, v, err := s.Read("dashboard.yaml")
	must(t, err)
	p := filepath.Join(dir, "dashboard.yaml")
	must(t, os.WriteFile(p, rev(7), 0o644))
	_, err = s.Write("dashboard.yaml", v, rev(8))
	var ce *ConflictError
	testutil.Require(t, errors.As(err, &ce), "want ConflictError, got ", err)
	testutil.Eq(t, string(ce.Current), string(rev(7)))
	testutil.Eq(t, ce.Version, Version(rev(7)))
	testutil.Eq(t, readFile(t, p), string(rev(7)))
	h, err := s.History("dashboard.yaml")
	must(t, err)
	testutil.Eq(t, len(h), 0)
}

func TestWriteInvalid(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	_, v, _ := s.Read("dashboard.yaml")
	_, err := s.Write("dashboard.yaml", v, []byte(invalidDashboard))
	var ve *ValidationError
	testutil.Require(t, errors.As(err, &ve), "want ValidationError, got ", err)
	testutil.Require(t, ve.Msg != "", "empty message")
	testutil.Require(t, !bytes.Contains([]byte(ve.Msg), []byte(os.TempDir())), "temp path leaked: ", ve.Msg)
	testutil.Eq(t, readFile(t, filepath.Join(dir, "dashboard.yaml")), validDashboard)
	h, _ := s.History("dashboard.yaml")
	testutil.Eq(t, len(h), 0)
}

func TestWriteValidatesAgainstOtherFiles(t *testing.T) {
	s, _ := newTestStore(t, time.Second)
	// Removing the source the dashboard does not use is fine; a dashboard
	// referencing an unknown source is not.
	_, v, _ := s.Read("dashboard.yaml")
	bad := validDashboard + `          - title: S
            widget: stat
            values:
              - source: nope
                query: up
`
	_, err := s.Write("dashboard.yaml", v, []byte(bad))
	var ve *ValidationError
	testutil.Require(t, errors.As(err, &ve), "want ValidationError, got ", err)
}

func TestWriteMissingEzdashYAML(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	must(t, os.Remove(filepath.Join(dir, "ezdash.yaml")))
	_, v, err := s.Read("ezdash.yaml")
	must(t, err)
	testutil.Eq(t, v, Version(nil))
	_, v, _ = s.Read("dashboard.yaml")
	_, err = s.Write("dashboard.yaml", v, rev(1))
	must(t, err)
	_, err = s.Write("ezdash.yaml", Version(nil), []byte("title: X\n"))
	must(t, err)
	testutil.Eq(t, readFile(t, filepath.Join(dir, "ezdash.yaml")), "title: X\n")
}

func TestSymlinkRefused(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	target := filepath.Join(t.TempDir(), "real.yaml")
	must(t, os.WriteFile(target, []byte(validDashboard), 0o644))
	p := filepath.Join(dir, "dashboard.yaml")
	must(t, os.Remove(p))
	must(t, os.Symlink(target, p))
	_, err := s.Write("dashboard.yaml", Version([]byte(validDashboard)), rev(1))
	testutil.Require(t, err != nil, "write through symlink succeeded")
	testutil.Eq(t, readFile(t, target), validDashboard)
	fi, err := os.Lstat(p)
	must(t, err)
	testutil.Require(t, fi.Mode()&os.ModeSymlink != 0, "symlink replaced")
	_, _, err = s.Read("dashboard.yaml")
	testutil.Require(t, err != nil, "read through symlink succeeded")
}

func TestAtomicMode(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	p := filepath.Join(dir, "dashboard.yaml")
	must(t, os.Chmod(p, 0o640))
	_, v, _ := s.Read("dashboard.yaml")
	_, err := s.Write("dashboard.yaml", v, rev(1))
	must(t, err)
	fi, err := os.Stat(p)
	must(t, err)
	testutil.Eq(t, fi.Mode().Perm(), os.FileMode(0o640))
}

func TestWriteSecretRefused(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	_, v, _ := s.Read("sources.yaml")
	bad := validSources + "    headers:\n      Authorization: Bearer hunter2\n"
	_, err := s.Write("sources.yaml", v, []byte(bad))
	var ve *ValidationError
	testutil.Require(t, errors.As(err, &ve), "want ValidationError, got ", err)
	testutil.Require(t, !bytes.Contains([]byte(ve.Msg), []byte("hunter2")), "secret leaked: ", ve.Msg)
	testutil.Eq(t, readFile(t, filepath.Join(dir, "sources.yaml")), validSources)
}

func TestConcurrentWritesSameBase(t *testing.T) {
	s, _ := newTestStore(t, time.Second)
	_, v, _ := s.Read("dashboard.yaml")
	var ok, conflict atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Write("dashboard.yaml", v, rev(i+1))
			var ce *ConflictError
			switch {
			case err == nil:
				ok.Add(1)
			case errors.As(err, &ce):
				conflict.Add(1)
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	testutil.Eq(t, ok.Load(), int32(1))
	testutil.Eq(t, conflict.Load(), int32(7))
}
