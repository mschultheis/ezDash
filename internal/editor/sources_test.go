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
