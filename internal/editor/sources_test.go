package editor

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const sourcesDoc = `# Data sources
sources:
  # VictoriaMetrics
  vm:
    type: prometheus
    url: http://vm:8428 # local
    timeout: 5s

  ha:
    type: homeassistant
    url: http://ha:8123
    headers:
      Authorization: ${EZDASH_SECRET_HA}
# end of file
`

func TestSources(t *testing.T) {
	doc := []byte(sourcesDoc)

	t.Run("list and get", func(t *testing.T) {
		names, err := ListSources(doc)
		if err != nil || !reflect.DeepEqual(names, []string{"vm", "ha"}) {
			t.Fatalf("%v %v", names, err)
		}
		s, err := GetSource(doc, "ha")
		if err != nil || s["url"] != "http://ha:8123" {
			t.Fatalf("%v %v", s, err)
		}
		if _, err := GetSource(doc, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
		names, err = ListSources([]byte("# nothing\n"))
		if err != nil || len(names) != 0 {
			t.Fatalf("%v %v", names, err)
		}
	})
	t.Run("put changes only the block", func(t *testing.T) {
		out, err := PutSource(doc, "vm", map[string]any{"type": "prometheus", "url": "http://vm2:8428", "timeout": "5s"})
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Replace(sourcesDoc, "url: http://vm:8428 # local", "url: http://vm2:8428 # local", 1)
		if string(out) != want {
			t.Fatalf("got\n%s", out)
		}
		if _, err := PutSource(doc, "x", map[string]any{"type": "prometheus"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("create appends and keeps end comment", func(t *testing.T) {
		out, err := CreateSource(doc, "new", map[string]any{"url": "http://n/", "type": "prometheus",
			"headers": map[string]any{}, "timeout": ""})
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Replace(sourcesDoc, "# end of file", "  new:\n    type: prometheus\n    url: http://n/\n# end of file", 1)
		if string(out) != want {
			t.Fatalf("got\n%s", out)
		}
	})
	t.Run("create existing", func(t *testing.T) {
		if _, err := CreateSource(doc, "vm", map[string]any{"type": "x"}); !errors.Is(err, ErrExists) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("delete", func(t *testing.T) {
		out, err := DeleteSource(doc, "vm")
		if err != nil {
			t.Fatal(err)
		}
		want := "# Data sources\nsources:\n  ha:\n" + sourcesDoc[strings.Index(sourcesDoc, "    type: homeassistant"):]
		if string(out) != want {
			t.Fatalf("got\n%s", out)
		}
		out, err = DeleteSource(out, "ha")
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != "# Data sources\nsources: {}\n# end of file\n" {
			t.Fatalf("got %q", out)
		}
		if _, err := DeleteSource(doc, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("sources missing is created", func(t *testing.T) {
		for _, in := range []string{"", "# only a comment\n", "sources:\n", "sources: {}\n", "other: 1\n"} {
			out, err := CreateSource([]byte(in), "vm", map[string]any{"type": "prometheus", "url": "http://vm/"})
			if err != nil {
				t.Fatalf("%q: %v", in, err)
			}
			s, err := GetSource(out, "vm")
			if err != nil || s["url"] != "http://vm/" {
				t.Fatalf("%q: %v %v\n%s", in, s, err, out)
			}
			if strings.HasPrefix(in, "#") && !strings.Contains(string(out), "# only a comment") {
				t.Fatalf("comment lost: %q", out)
			}
		}
	})
	t.Run("crlf", func(t *testing.T) {
		crlf := []byte(strings.ReplaceAll(sourcesDoc, "\n", "\r\n"))
		out, err := CreateSource(crlf, "new", map[string]any{"type": "prometheus"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(out), "\n") != strings.Count(string(out), "\r\n") {
			t.Fatalf("mixed: %q", out)
		}
	})
}

func TestSourcesFlowCloserAtKeyColumn(t *testing.T) {
	head := "sources:\n"
	tail := "  ha:\n    type: homeassistant\n# end\n"
	doc := []byte(head + "  vm: {\n    type: prom\n  }\n" + tail)
	noFallback(t)
	out, err := PutSource(doc, "vm", map[string]any{"type": "prometheus"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.HasPrefix(s, head) || !strings.HasSuffix(s, tail) || strings.Count(s, "}") != 1 {
		t.Fatalf("got\n%s", s)
	}
	if got, _ := GetSource(out, "vm"); got["type"] != "prometheus" {
		t.Fatalf("got %v", got)
	}
}

func TestCreateSourceAfterFootComment(t *testing.T) {
	doc := []byte("sources:\n  vm:\n    type: prometheus\n    # foot of vm\n\n# end\n")
	out, err := CreateSource(doc, "nn", map[string]any{"type": "prometheus"})
	if err != nil {
		t.Fatal(err)
	}
	want := "sources:\n  vm:\n    type: prometheus\n    # foot of vm\n  nn:\n    type: prometheus\n\n# end\n"
	if string(out) != want {
		t.Fatalf("got\n%s", out)
	}
}

func TestSourceAnchorsRefused(t *testing.T) {
	doc := []byte("sources:\n  vm:\n    type: prometheus\n    headers: &h\n      X: y\n  b:\n    type: prometheus\n    headers: *h\n  c:\n    type: prometheus\n")
	for _, name := range []string{"vm", "b"} {
		if _, err := PutSource(doc, name, map[string]any{"type": "x"}); !errors.Is(err, ErrUnsafeEdit) ||
			!strings.Contains(err.Error(), "anchors/aliases") {
			t.Errorf("put %s: err = %v", name, err)
		}
		if _, err := DeleteSource(doc, name); !errors.Is(err, ErrUnsafeEdit) {
			t.Errorf("delete %s: err = %v", name, err)
		}
	}
	if _, err := PutSource(doc, "c", map[string]any{"type": "x"}); err != nil {
		t.Errorf("c: %v", err)
	}
}

func TestPutSourceNoOpIsByteIdentical(t *testing.T) {
	doc := []byte(sourcesDoc)
	for _, name := range []string{"vm", "ha"} {
		s, _ := GetSource(doc, name)
		out, err := PutSource(doc, name, s)
		if err != nil || string(out) != sourcesDoc {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
}

// noFallback fails the test if the whole document is re-encoded.
func noFallback(t *testing.T) {
	t.Helper()
	onFallback = func() { t.Error("whole-document fallback used") }
	t.Cleanup(func() { onFallback = nil })
}

func TestPutSourceKeepsLoginAndBasicAuth(t *testing.T) {
	noFallback(t)
	const doc = `sources:
  ph:
    type: http
    url: http://pihole
    basic_auth: {user: key, password: "${EZDASH_SECRET_B}"}
    login:
      path: /api/auth
      body: '{"password":"${EZDASH_SECRET_PW}"}'
      headers: {Content-Type: application/json}
      session: $.session.sid
      send_as: {header: X-FTL-SID}
      ttl: 20m
      logout: {path: /api/auth, method: DELETE}
`
	s, err := GetSource([]byte(doc), "ph")
	if err != nil {
		t.Fatal(err)
	}
	out, err := PutSource([]byte(doc), "ph", s)
	if err != nil || string(out) != doc {
		t.Fatalf("no-op put changed the file: %v\n%s", err, out)
	}
	// The editor sends the whole source back with one field changed; the
	// block is re-encoded (canonical flow style), nothing is dropped.
	s["url"] = "http://pihole2"
	out, err = PutSource([]byte(doc), "ph", s)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(doc, "url: http://pihole", "url: http://pihole2", 1)
	if string(out) != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
}
