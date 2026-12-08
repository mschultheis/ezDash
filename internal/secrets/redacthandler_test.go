package secrets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"testing"
)

type strer string

func (s strer) String() string { return "stringer " + string(s) }

type lv struct{}

func (lv) LogValue() slog.Value { return slog.StringValue("lazy s3cr3tv4l") }

func newTest(buf *bytes.Buffer, vals ...string) *slog.Logger {
	return slog.New(NewRedactHandler(slog.NewTextHandler(buf, nil), func() []string { return vals }))
}

func TestRedactHandler(t *testing.T) {
	var buf bytes.Buffer
	log := newTest(&buf, "s3cr3tv4l")
	log.Warn("token s3cr3tv4l",
		"err", errors.New("Bearer s3cr3tv4l"),
		"url", "https://u:pw@host/x",
		"str", strer("s3cr3tv4l"),
		"lazy", lv{},
		"list", []string{"a", "s3cr3tv4l"},
		slog.Group("g", "a", "s3cr3tv4l", slog.Group("h", "b", errors.New("s3cr3tv4l"))),
	)
	out := buf.String()
	if strings.Contains(out, "s3cr3tv4l") {
		t.Fatalf("secret leaked: %s", out)
	}
	if !strings.Contains(out, "***") {
		t.Fatalf("no redaction marker: %s", out)
	}
	if strings.Contains(out, "u:pw@") || !strings.Contains(out, "https://***@host/x") {
		t.Fatalf("userinfo not stripped: %s", out)
	}
}

func TestRedactHandlerWithAttrsAndGroup(t *testing.T) {
	var buf bytes.Buffer
	log := newTest(&buf, "s3cr3tv4l").With("k", "s3cr3tv4l").WithGroup("grp").With("e", errors.New("x s3cr3tv4l"))
	log.Info("hello", "n", 1)
	out := buf.String()
	if strings.Contains(out, "s3cr3tv4l") {
		t.Fatalf("secret leaked: %s", out)
	}
	for _, want := range []string{"k=***", "grp.e=", "grp.n=1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
}

// Values that become known after logger.With was called are still redacted.
func TestRedactHandlerLateValues(t *testing.T) {
	var buf bytes.Buffer
	var mu sync.Mutex
	var vals []string
	h := NewRedactHandler(slog.NewTextHandler(&buf, nil), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), vals...)
	})
	log := slog.New(h).With("k", "late-value-1")
	mu.Lock()
	vals = []string{"late-value-1"}
	mu.Unlock()
	log.Info("m")
	if strings.Contains(buf.String(), "late-value-1") {
		t.Fatalf("leaked: %s", buf.String())
	}
}

func TestRedactHandlerPercentEncoded(t *testing.T) {
	const sec = "a b/c&d=é+"
	var buf bytes.Buffer
	log := newTest(&buf, sec)
	log.Error("fail", "err", fmt.Errorf("get %s?t=%s", "http://h/"+url.PathEscape(sec), url.QueryEscape(sec)))
	out := buf.String()
	for _, bad := range []string{sec, url.QueryEscape(sec), url.PathEscape(sec)} {
		if strings.Contains(out, bad) {
			t.Fatalf("leaked %q: %s", bad, out)
		}
	}
}

func TestRedactHandlerEnabledAndNoSecrets(t *testing.T) {
	var buf bytes.Buffer
	h := NewRedactHandler(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}), func() []string { return nil })
	if h.Enabled(context.Background(), slog.LevelInfo) || !h.Enabled(context.Background(), slog.LevelError) {
		t.Fatal("Enabled must follow the wrapped handler")
	}
	slog.New(h).Error("plain", "n", 3)
	if !strings.Contains(buf.String(), "plain") || !strings.Contains(buf.String(), "n=3") {
		t.Fatalf("got %s", buf.String())
	}
}

func TestResolverSeen(t *testing.T) {
	dir := t.TempDir()
	r := Resolver{Env: func(k string) (string, bool) { return "envval-1", k == "EZDASH_SECRET_A" }, Dir: dir, seen: &seenSet{}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.Expand("${EZDASH_SECRET_A}"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := r.Seen(); len(got) != 1 || got[0] != "envval-1" {
		t.Fatalf("Seen = %v", got)
	}
	var zero Resolver
	zero.seen.add("x") // must not panic
	if got := (Resolver{Env: r.Env}).Seen(); len(got) != 0 {
		t.Fatalf("zero seen = %v", got)
	}
	if _, err := (Resolver{Env: r.Env}).Expand("${EZDASH_SECRET_A}"); err != nil {
		t.Fatal(err)
	}
}
