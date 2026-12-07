package editor

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestCheckSecretsBinary(t *testing.T) {
	cases := []struct {
		name, path, secret string
		content            string
	}{
		{"sources.yaml", "sources.vm.headers", "abc", "sources:\n  vm:\n    type: prometheus\n    url: http://vm\n    headers:\n      !!binary " + b64("Authorization") + ": Bearer abc\n"},
		{"sources.yaml", "sources.vm.url", "pw", "sources:\n  vm:\n    type: prometheus\n    url: !!binary " + b64("https://u:pw@h") + "\n"},
		{"sources.yaml", "", "pw", "!!binary " + b64("sources") + ":\n  vm:\n    type: prometheus\n    url: https://u:pw@h\n"},
		{"ezdash.yaml", "auth.login.password_hash", "$2a$", "auth:\n  login:\n    username: a\n    password_hash: !!binary " + b64("$2a$10$x") + "\n"},
	}
	for _, c := range cases {
		err := CheckSecrets("", c.name, []byte(c.content))
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("%q: want ValidationError, got %v", c.content, err)
		}
		testutil.Require(t, strings.HasPrefix(ve.Msg, c.name+": "), ve.Msg)
		testutil.Require(t, c.path == "" || strings.Contains(ve.Msg, c.path), "path missing: ", ve.Msg)
		testutil.Require(t, strings.Contains(ve.Msg, "binary"), ve.Msg)
		testutil.Require(t, !strings.Contains(ve.Msg, c.secret) && !strings.Contains(ve.Msg, "QXV0"), "value leaked: ", ve.Msg)
	}
}

func TestValidationMessageScrubbed(t *testing.T) {
	s, _ := newTestStore(t, time.Second)
	_, v, _ := s.Read("sources.yaml")
	_, err := s.Write("sources.yaml", v, []byte(validSources+"    headers: hunter2\n"))
	var ve *ValidationError
	testutil.Require(t, errors.As(err, &ve), "want ValidationError, got ", err)
	testutil.Require(t, !strings.Contains(ve.Msg, "hunter2"), "value leaked: ", ve.Msg)
}

func TestMultiDocumentRejected(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	for _, n := range Files {
		cur, v, _ := s.Read(n)
		_, err := s.Write(n, v, append(append([]byte{}, cur...), "---\nfoo: bar\n"...))
		var ve *ValidationError
		testutil.Require(t, errors.As(err, &ve), n, ": want ValidationError, got ", err)
		testutil.Eq(t, readFile(t, filepath.Join(dir, n)), string(cur))
	}
}

func TestHistoryClockBackwards(t *testing.T) {
	s, _ := newTestStore(t, time.Second)
	for i := 1; i <= 50; i++ {
		write(t, s, "dashboard.yaml", rev(i))
	}
	// Clock jumps back an hour.
	var mu sync.Mutex
	back := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); back = back.Add(time.Second); return back }
	write(t, s, "dashboard.yaml", rev(51))
	write(t, s, "dashboard.yaml", rev(52))
	h, err := s.History("dashboard.yaml")
	must(t, err)
	testutil.Eq(t, len(h), 50)
	b, _ := s.HistoryRead("dashboard.yaml", h[0].ID)
	testutil.Eq(t, string(b), string(rev(51)))
	b, _ = s.HistoryRead("dashboard.yaml", h[1].ID)
	testutil.Eq(t, string(b), string(rev(50)))
}

func TestHistoryDirSymlinkRefused(t *testing.T) {
	s, dir := newTestStore(t, time.Second)
	other := t.TempDir()
	id := "20261207T100009.000000000Z-0123456789abcdef"
	must(t, os.MkdirAll(filepath.Join(other, "dashboard.yaml"), 0o700))
	must(t, os.WriteFile(filepath.Join(other, "dashboard.yaml", id+".yaml"), []byte("x"), 0o600))
	must(t, os.Symlink(other, filepath.Join(dir, ".history")))
	_, err := s.History("dashboard.yaml")
	testutil.Require(t, err != nil, "History followed symlinked .history")
	_, err = s.HistoryRead("dashboard.yaml", id)
	testutil.Require(t, err != nil, "HistoryRead followed symlinked .history")
}
