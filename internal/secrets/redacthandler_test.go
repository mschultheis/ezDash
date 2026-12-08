package secrets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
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

type textM struct{ s string }

func (t textM) MarshalText() ([]byte, error) { return []byte("tm:" + t.s), nil }

type ptrS struct {
	Name string
	P    *string
}

func handlers(buf *bytes.Buffer, vals ...string) map[string]*slog.Logger {
	f := func() []string { return vals }
	return map[string]*slog.Logger{
		"text": slog.New(NewRedactHandler(slog.NewTextHandler(buf, nil), f)),
		"json": slog.New(NewRedactHandler(slog.NewJSONHandler(buf, nil), f)),
	}
}

func TestRedactHandlerRenderings(t *testing.T) {
	const sec = `tok"SEC-\é-<&>`
	sp := sec
	_, perr := time.ParseDuration(sec)
	cases := map[string]any{
		"bytes":     []byte("x " + sec),
		"marshaler": textM{sec},
		"ptrfield":  ptrS{Name: "n", P: &sp},
		"ptrstruct": &ptrS{Name: sec},
		"parsedur":  perr,
		"quoted":    fmt.Errorf("bad %q", sec),
		"slice":     []string{sec},
		"map":       map[string]string{"k": sec},
	}
	for name, v := range cases {
		for format := range handlers(new(bytes.Buffer)) {
			var buf bytes.Buffer
			log := handlers(&buf, sec)[format]
			log.Info("m", "v", v)
			out := buf.String()
			for _, f := range variants(sec) {
				if strings.Contains(out, f) {
					t.Errorf("%s/%s: leaked %q in %s", name, format, f, out)
				}
			}
			if !strings.Contains(out, "***") {
				t.Errorf("%s/%s: no marker: %s", name, format, out)
			}
		}
	}
	if perr == nil || !strings.Contains(perr.Error(), `\"`) {
		t.Fatalf("test premise: %v", perr)
	}
}

func TestRedactAll(t *testing.T) {
	got := RedactAll("a q%20x b "+url.PathEscape("q x")+" c https://u:p@h", []string{"q x", "", "ab"})
	if strings.Contains(got, "q x") || strings.Contains(got, "q%20x") || strings.Contains(got, "u:p@") {
		t.Fatalf("got %q", got)
	}
}

func TestProcessValues(t *testing.T) {
	resetSeenForTest()
	t.Cleanup(resetSeenForTest)
	t.Setenv("EZDASH_SECRET_PV", "pvvalue1")
	t.Setenv("EZDASH_SECRET_PS", "ab")
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/f", []byte("filevalue\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EZDASH_SECRETS_DIR", dir)
	if _, err := FromEnv().Expand("${file:" + dir + "/f}"); err != nil {
		t.Fatal(err)
	}
	vals := ProcessValues()
	has := func(v string) bool {
		for _, x := range vals {
			if x == v {
				return true
			}
		}
		return false
	}
	if !has("pvvalue1") || !has("filevalue") || has("ab") {
		t.Fatalf("ProcessValues = %v", vals)
	}
}

func TestRedactHandlerKeysAndGroupNames(t *testing.T) {
	var buf bytes.Buffer
	log := newTest(&buf, "s3cr3tv4l")
	log.Warn("m", "key-s3cr3tv4l", 1, slog.Group("grp-s3cr3tv4l", "inner-s3cr3tv4l", 2))
	log.WithGroup("wg-s3cr3tv4l").With("wa-s3cr3tv4l", 3).Info("m2", "x", 4)
	out := buf.String()
	if strings.Contains(out, "s3cr3tv4l") {
		t.Fatalf("secret leaked via key or group name: %s", out)
	}
	if !strings.Contains(out, "key-***=1") {
		t.Fatalf("key not redacted as expected: %s", out)
	}
}
