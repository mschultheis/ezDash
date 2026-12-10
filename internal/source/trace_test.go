package source

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestTraceContext(t *testing.T) {
	testutil.Require(t, TraceFrom(context.Background()) == nil, "trace without WithTrace")
	var nilTrace *Trace
	testutil.Eq(t, nilTrace.Add(TraceStep{Kind: StepValue}), -1) // untraced sources may call it
	nilTrace.UseBody("k")

	tr := &Trace{}
	ctx := WithTrace(context.Background(), tr)
	testutil.Require(t, TraceFrom(ctx) == tr, "trace lost")
	i := tr.Add(TraceStep{Kind: StepRequest, Path: "/a"})
	tr.KeepBody("k", i, "{}")
	tr.UseBody("other")
	testutil.Eq(t, tr.Snapshot()[0].Body, "")
	tr.UseBody("k")
	testutil.Eq(t, tr.Snapshot()[0].Body, "{}")
}

func TestExcerpt(t *testing.T) {
	redact := func(s string) string { return strings.ReplaceAll(s, "s3cret", "***") }
	long := strings.Repeat("a", 100)
	got := Excerpt([]byte(`{"t":"s3cret","long":"`+long+`","n":1}`), redact)
	testutil.Eq(t, got, `{"t":"***","long":"`+strings.Repeat("a", 80)+`…","n":1}`)

	// Cut at 2 KB after redaction: a secret across the cut is never half shown.
	body := strings.Repeat("ab ", 682) + "s3cret" + strings.Repeat(" x", 100)
	got = Excerpt([]byte(body), redact)
	testutil.Require(t, !strings.Contains(got, "s3c") && strings.HasSuffix(got, "…"), got)
	testutil.Require(t, len(got) <= 2048+len("…"), len(got))

	testutil.Eq(t, Excerpt([]byte("a\x1b[31mb\nc\td\xff"), redact), "a�[31mb\nc\td�")
}

// TestDefaultHintsMatchUI keeps the CLI hints in sync with the English UI.
func TestDefaultHintsMatchUI(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "messages", "en.json"))
	if err != nil {
		t.Fatal(err)
	}
	var msgs map[string]any
	if err := json.Unmarshal(b, &msgs); err != nil {
		t.Fatal(err)
	}
	for _, class := range []string{ClassUnreachable, ClassTLS, ClassRedirect, ClassAuth, ClassForbidden,
		ClassLogin, ClassNotFound, ClassFormat, ClassNoValue, ClassServer} {
		testutil.Eq(t, DefaultHints[class], msgs["error_hint_"+class])
	}
	testutil.Eq(t, len(DefaultHints), 10)
}
