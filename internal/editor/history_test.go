package editor

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func write(t *testing.T, s *Store, name string, content []byte) {
	t.Helper()
	_, v, err := s.Read(name)
	must(t, err)
	_, err = s.Write(name, v, content)
	must(t, err)
}

func TestWriteHistory(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	write(t, s, "dashboard.yaml", rev(1))
	write(t, s, "dashboard.yaml", rev(2))
	h, err := s.History("dashboard.yaml")
	must(t, err)
	testutil.Eq(t, len(h), 2)
	// newest first
	testutil.Require(t, h[0].Time.After(h[1].Time), "not newest first")
	b, err := s.HistoryRead("dashboard.yaml", h[0].ID)
	must(t, err)
	testutil.Eq(t, string(b), string(rev(1)))
	testutil.Eq(t, h[0].Version, Version(rev(1)))
	testutil.Eq(t, h[0].Size, len(rev(1)))
	b, err = s.HistoryRead("dashboard.yaml", h[1].ID)
	must(t, err)
	testutil.Eq(t, string(b), validDashboard)

	// Layout: <config>/.history/<file>/<UTC time>-<version>.yaml, dirs 0700.
	want := regexp.MustCompile(`^20261207T100\d{3}\.000000000Z-[0-9a-f]{16}$`)
	testutil.Require(t, want.MatchString(h[0].ID), "bad id ", h[0].ID)
	p := filepath.Join(dir, ".history", "dashboard.yaml", h[0].ID+".yaml")
	_, err = os.Stat(p)
	must(t, err)
	for _, d := range []string{filepath.Join(dir, ".history"), filepath.Join(dir, ".history", "dashboard.yaml")} {
		fi, err := os.Stat(d)
		must(t, err)
		testutil.Eq(t, fi.Mode().Perm(), os.FileMode(0o700))
	}
	// Other files have their own history.
	h2, err := s.History("sources.yaml")
	must(t, err)
	testutil.Eq(t, len(h2), 0)
}

func TestHistoryPrune(t *testing.T) {
	s, _ := newTestStore(t, time.Second)
	for i := 1; i <= 52; i++ {
		write(t, s, "dashboard.yaml", rev(i))
	}
	h, err := s.History("dashboard.yaml")
	must(t, err)
	testutil.Eq(t, len(h), 50)
	// Entries hold rev(51) (newest) back to rev(2); the original and rev(1) are gone.
	b, _ := s.HistoryRead("dashboard.yaml", h[0].ID)
	testutil.Eq(t, string(b), string(rev(51)))
	b, _ = s.HistoryRead("dashboard.yaml", h[49].ID)
	testutil.Eq(t, string(b), string(rev(2)))
}

func TestHistorySameInstant(t *testing.T) {
	s, _ := newTestStore(t, 0) // clock never advances
	write(t, s, "dashboard.yaml", []byte(validDashboard))
	write(t, s, "dashboard.yaml", []byte(validDashboard))
	write(t, s, "dashboard.yaml", []byte(validDashboard))
	h, err := s.History("dashboard.yaml")
	must(t, err)
	testutil.Eq(t, len(h), 3)
	testutil.Require(t, h[0].ID != h[1].ID && h[1].ID != h[2].ID, "duplicate ids")
}

func TestRestore(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	write(t, s, "dashboard.yaml", rev(1))
	write(t, s, "dashboard.yaml", rev(2))
	h, _ := s.History("dashboard.yaml")
	first := h[len(h)-1] // the original content
	_, v, _ := s.Read("dashboard.yaml")
	nv, err := s.Restore("dashboard.yaml", first.ID, v)
	must(t, err)
	testutil.Eq(t, nv, Version([]byte(validDashboard)))
	testutil.Eq(t, readFile(t, filepath.Join(dir, "dashboard.yaml")), validDashboard)
	h, _ = s.History("dashboard.yaml")
	testutil.Eq(t, len(h), 3)
	b, _ := s.HistoryRead("dashboard.yaml", h[0].ID)
	testutil.Eq(t, string(b), string(rev(2)))

	// Restore with a stale base version conflicts.
	_, err = s.Restore("dashboard.yaml", first.ID, v)
	var ce *ConflictError
	testutil.Require(t, errors.As(err, &ce), "want conflict, got ", err)
}

func TestNamesAndIDs(t *testing.T) {
	for _, n := range []string{"../x.yaml", "themes/a.yaml", "ezdash.yaml\x00", "", ".history", "EZDASH.yaml", "./ezdash.yaml"} {
		testutil.Require(t, !ValidName(n), "ValidName accepted ", n)
	}
	for _, n := range Files {
		testutil.Require(t, ValidName(n), "ValidName rejected ", n)
	}
	s, dir := newTestStore(t, time.Second)
	write(t, s, "dashboard.yaml", rev(1))
	for _, id := range []string{"../../sources", "", "x", "20261207T100001.000000000Z-0123456789abcdef/../x",
		"20261207T100001.000000000Z-0123456789ABCDEF"} {
		_, err := s.HistoryRead("dashboard.yaml", id)
		testutil.Require(t, err != nil, "HistoryRead accepted ", id)
		testutil.Require(t, errors.Is(err, ErrNotFound), "want ErrNotFound for ", id, " got ", err)
	}
	_, err := s.HistoryRead("dashboard.yaml", "20261207T100001.000000000Z-0123456789abcdef")
	testutil.Require(t, errors.Is(err, ErrNotFound), err)
	_, err = s.HistoryRead("../sources.yaml", "20261207T100001.000000000Z-0123456789abcdef")
	testutil.Require(t, errors.Is(err, ErrNotFound), err)

	// A symlinked history entry is not followed.
	secret := filepath.Join(t.TempDir(), "s")
	must(t, os.WriteFile(secret, []byte("top secret"), 0o600))
	id := "20261207T100009.000000000Z-0123456789abcdef"
	must(t, os.Symlink(secret, filepath.Join(dir, ".history", "dashboard.yaml", id+".yaml")))
	_, err = s.HistoryRead("dashboard.yaml", id)
	testutil.Require(t, err != nil, "followed symlink")
}
