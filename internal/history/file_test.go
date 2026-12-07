package history

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func recordMinutes(e *env, s *Store, from, n int) {
	for i := from; i < from+n; i++ {
		at := t0.Add(time.Duration(i) * time.Minute)
		e.clock.Set(at)
		s.Record("p", "q", at, val(nil, float64(i)))
	}
}

func TestTornTailTruncated(t *testing.T) {
	for _, tc := range []struct {
		name   string
		damage func(t *testing.T, path string)
		points int // complete points expected after reopening
	}{
		{"cut", func(t *testing.T, path string) {
			st, err := os.Stat(path)
			testutil.Require(t, err == nil, err)
			testutil.Require(t, os.Truncate(path, st.Size()-7) == nil, "truncate")
		}, 9},
		{"garbage", func(t *testing.T, path string) {
			fh, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
			testutil.Require(t, err == nil, err)
			_, _ = fh.Write([]byte{2, 0xff, 0xff})
			_ = fh.Close()
		}, 10},
		{"crc", func(t *testing.T, path string) {
			b, err := os.ReadFile(path)
			testutil.Require(t, err == nil, err)
			b[len(b)-1] ^= 0xff
			testutil.Require(t, os.WriteFile(path, b, 0o600) == nil, "write")
		}, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			s := e.open(t)
			recordMinutes(e, s, 0, 10)
			testutil.Require(t, s.Close() == nil, "close")
			tc.damage(t, e.path)

			s = e.open(t)
			testutil.Require(t, strings.Contains(e.log.String(), "level=WARN"), "expected a truncation warning: ", e.log.String())
			testutil.Eq(t, len(s.snapshot()["p\x00q\x00"]), tc.points)
			recordMinutes(e, s, 10, 5)
			testutil.Require(t, s.Close() == nil, "close")

			e.log = &syncBuf{}
			e.opts.Log = newEnvLog(e.log)
			s = e.open(t)
			testutil.Eq(t, e.log.String(), "")
			testutil.Eq(t, len(s.snapshot()["p\x00q\x00"]), tc.points+5)
		})
	}
}

func TestBadHeaderMovedAside(t *testing.T) {
	e := newEnv(t)
	testutil.Require(t, os.MkdirAll(filepath.Dir(e.path), 0o700) == nil, "mkdir")
	testutil.Require(t, os.WriteFile(e.path, []byte("JUNK and more junk"), 0o600) == nil, "write")
	s := e.open(t)
	testutil.Eq(t, len(s.snapshot()), 0)
	testutil.Require(t, strings.Contains(e.log.String(), "level=ERROR"), "expected an error log: ", e.log.String())
	m, _ := filepath.Glob(e.path + ".corrupt-*")
	testutil.Eq(t, len(m), 1)
	b, _ := os.ReadFile(m[0])
	testutil.Eq(t, string(b), "JUNK and more junk")
	// The store works on a fresh file.
	recordMinutes(e, s, 0, 3)
	testutil.Require(t, s.Close() == nil, "close")
	s = e.open(t)
	testutil.Eq(t, len(s.snapshot()["p\x00q\x00"]), 3)
}

func TestLocked(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	_, err := Open(e.path, e.opts)
	testutil.Require(t, errors.Is(err, ErrLocked), "want ErrLocked, got ", err)
	testutil.Require(t, s.Close() == nil, "close")
	s2, err := Open(e.path, e.opts)
	testutil.Require(t, err == nil, "open after close: ", err)
	_ = s2.Close()
}

func TestKeyRoundTrip(t *testing.T) {
	for _, l := range []map[string]string{nil, {"a": "b"}, {"k=v,": "\x00x", "": "", "z": "a=b"}} {
		k := seriesKey("s\x00rc", "q,=", l)
		src, q, got, err := decodeKey(k)
		testutil.Require(t, err == nil, err)
		testutil.Eq(t, src, "s\x00rc")
		testutil.Eq(t, q, "q,=")
		if l == nil {
			l = map[string]string{}
		}
		testutil.Eq(t, got, l)
	}
	_, _, _, err := decodeKey("\x05\x00\x00\x00ab")
	testutil.Require(t, err != nil, "short key must fail")
}

func TestWriteErrorKeepsMemory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	e := newEnv(t)
	s := e.open(t)
	recordMinutes(e, s, 0, 3)
	dir := filepath.Dir(e.path)
	testutil.Require(t, os.Chmod(dir, 0o500) == nil, "chmod")
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	testutil.Require(t, s.Compact() != nil, "compaction in a read-only dir must fail")
	testutil.Require(t, s.Compact() != nil, "compaction in a read-only dir must fail")
	testutil.Eq(t, strings.Count(e.log.String(), "write failed"), 1)
	recordMinutes(e, s, 3, 2)
	testutil.Eq(t, len(s.snapshot()["p\x00q\x00"]), 5)

	// Close rewrites the file because the append handle was lost.
	testutil.Require(t, os.Chmod(dir, 0o700) == nil, "chmod")
	testutil.Require(t, s.Close() == nil, "close")
	s = e.open(t)
	testutil.Eq(t, len(s.snapshot()["p\x00q\x00"]), 5)
}

func TestPolicyClamp(t *testing.T) {
	testutil.Eq(t, Policy{}.clamp(), Policy{Retention: 7 * 24 * time.Hour, Raw: 24 * time.Hour, Resolution: 5 * time.Minute})
	testutil.Eq(t, Policy{Retention: time.Second, Raw: time.Millisecond, Resolution: -time.Hour}.clamp(),
		Policy{Retention: time.Second, Raw: time.Second, Resolution: time.Second})
	testutil.Eq(t, Policy{Retention: time.Hour, Raw: 2 * time.Hour, Resolution: 1500 * time.Millisecond}.clamp(),
		Policy{Retention: time.Hour, Raw: time.Hour, Resolution: time.Second})
	// A resolution beyond raw shrinks; retention and raw are never grown.
	testutil.Eq(t, Policy{Retention: 7 * 24 * time.Hour, Raw: time.Hour, Resolution: 365 * 24 * time.Hour}.clamp(),
		Policy{Retention: 7 * 24 * time.Hour, Raw: time.Hour, Resolution: time.Hour})
	testutil.Eq(t, Policy{Retention: 24 * time.Hour, Raw: 48 * time.Hour, Resolution: time.Minute}.clamp(),
		Policy{Retention: 24 * time.Hour, Raw: 24 * time.Hour, Resolution: time.Minute})
}

func TestUnchangedPointNotAppended(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	recordMinutes(e, s, 0, 3)
	s.mu.Lock()
	n := len(s.pending)
	s.mu.Unlock()
	recordMinutes(e, s, 0, 3) // same seconds, same values (backfill re-send)
	s.mu.Lock()
	testutil.Eq(t, len(s.pending), n)
	s.mu.Unlock()
	s.Record("p", "q", t0, val(nil, 42)) // changed value is appended
	s.mu.Lock()
	testutil.Eq(t, len(s.pending), n+recOverhead+pointPayload)
	s.mu.Unlock()
}

func TestLongKeyRejected(t *testing.T) {
	e := newEnv(t)
	s := e.open(t)
	huge := map[string]string{"k": strings.Repeat("x", maxKeyLen)}
	for range 3 {
		s.Record("p", "q", t0, val(huge, 1))
	}
	s.Record("p", "q", t0, val(map[string]string{"k": "small"}, 1))
	testutil.Eq(t, len(s.snapshot()), 1)
	testutil.Eq(t, strings.Count(e.log.String(), "key too long"), 1)
}
