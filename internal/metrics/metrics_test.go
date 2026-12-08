package metrics

import (
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func text(t *testing.T, r *Registry) string {
	t.Helper()
	var sb strings.Builder
	if err := r.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

func mustContain(t *testing.T, out, sub string) {
	t.Helper()
	if !strings.Contains(out, sub) {
		t.Fatalf("output missing %q:\n%s", sub, out)
	}
}

func TestCounterText(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("ezdash_x_total", "X things.", "source")
	c.Inc("a")
	c.Inc("a")
	out := text(t, r)
	mustContain(t, out, "# HELP ezdash_x_total X things.\n# TYPE ezdash_x_total counter\nezdash_x_total{source=\"a\"} 2\n")
}

func TestLabelEscaping(t *testing.T) {
	r := NewRegistry()
	g := r.Gauge("ezdash_g", "g", "l")
	g.Set(1, "a\"b\\c\nd")
	mustContain(t, text(t, r), `ezdash_g{l="a\"b\\c\nd"} 1`)
}

func TestHistogramText(t *testing.T) {
	r := NewRegistry()
	h := r.Histogram("ezdash_h", "h", []float64{0.01, 1})
	h.Observe(0.003)
	h.Observe(0.2)
	h.Observe(40)
	out := text(t, r)
	for _, s := range []string{
		"# TYPE ezdash_h histogram\n",
		`ezdash_h_bucket{le="0.01"} 1`,
		`ezdash_h_bucket{le="1"} 2`,
		`ezdash_h_bucket{le="+Inf"} 3`,
		"ezdash_h_sum 40.203",
		"ezdash_h_count 3",
	} {
		mustContain(t, out, s)
	}
}

func TestHistogramLabeled(t *testing.T) {
	r := NewRegistry()
	h := r.Histogram("ezdash_hl", "h", []float64{1}, "src")
	h.Observe(0.5, "a")
	mustContain(t, text(t, r), `ezdash_hl_bucket{src="a",le="1"} 1`)
	mustContain(t, text(t, r), `ezdash_hl_count{src="a"} 1`)
}

func TestGaugeFunc(t *testing.T) {
	r := NewRegistry()
	v := 1.0
	r.GaugeFunc("ezdash_f", "f", func() float64 { return v })
	mustContain(t, text(t, r), "ezdash_f 1\n")
	v = 7.5
	mustContain(t, text(t, r), "ezdash_f 7.5\n")
}

func TestRetainFirst(t *testing.T) {
	r := NewRegistry()
	g := r.Gauge("ezdash_r", "r", "src", "k")
	g.Set(1, "gone", "x")
	g.Set(2, "kept", "x")
	g.RetainFirst(map[string]bool{"kept": true})
	out := text(t, r)
	if strings.Contains(out, "gone") {
		t.Fatalf("gone still present:\n%s", out)
	}
	mustContain(t, out, `src="kept"`)
}

func TestDelete(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("ezdash_d_total", "d", "a")
	c.Inc("x")
	c.Inc("y")
	c.Delete("x")
	out := text(t, r)
	if strings.Contains(out, `a="x"`) {
		t.Fatalf("x still present:\n%s", out)
	}
	mustContain(t, out, `a="y"`)
}

func TestDeterministicOrder(t *testing.T) {
	r := NewRegistry()
	b := r.Counter("ezdash_b_total", "b", "l")
	a := r.Counter("ezdash_a_total", "a", "l")
	b.Inc("z")
	b.Inc("m")
	a.Inc("q")
	out := text(t, r)
	ia := strings.Index(out, "ezdash_a_total{")
	ib := strings.Index(out, "ezdash_b_total{")
	im := strings.Index(out, `l="m"`)
	iz := strings.Index(out, `l="z"`)
	if !(ia < ib && im < iz) {
		t.Fatalf("order wrong:\n%s", out)
	}
	if out != text(t, r) {
		t.Fatal("output not stable")
	}
}

func TestConcurrent(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("ezdash_c_total", "c")
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				c.Inc()
			}
		}()
	}
	wg.Wait()
	mustContain(t, text(t, r), "ezdash_c_total 100000\n")
}

func TestDuplicateNamePanics(t *testing.T) {
	r := NewRegistry()
	r.Counter("ezdash_dup_total", "d")
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	r.Gauge("ezdash_dup_total", "d")
}

func TestWrongLabelCountPanics(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("ezdash_w_total", "w", "a", "b")
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	c.Inc("only-one")
}

func TestInvalidNamePanics(t *testing.T) {
	r := NewRegistry()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	r.Counter("bad-name", "x")
}

func TestHandler(t *testing.T) {
	r := NewRegistry()
	r.Counter("ezdash_h_total", "h").Inc()
	rec := newRecorder()
	r.Handler().ServeHTTP(rec, nil)
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("content type %q", ct)
	}
	mustContain(t, rec.Body.String(), "ezdash_h_total 1\n")
}

func newRecorder() *httptest.ResponseRecorder { return httptest.NewRecorder() }
