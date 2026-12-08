package examples_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/examples"
	"github.com/mschultheis/ezdash/internal/config"
)

var homelabFiles = []string{"ezdash.yaml", "sources.yaml", "dashboard.yaml"}

var secretRefRe = regexp.MustCompile(`\$\{(EZDASH_SECRET_[A-Za-z0-9_]+)\}`)

// copyHomelab copies the homelab example into a temp dir and returns it.
func copyHomelab(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range homelabFiles {
		b, err := os.ReadFile(filepath.Join("homelab", n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestHomelabLoads(t *testing.T) {
	dir := copyHomelab(t)
	refs := map[string]bool{}
	for _, n := range homelabFiles {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range secretRefRe.FindAllStringSubmatch(string(b), -1) {
			refs[m[1]] = true
		}
	}
	if len(refs) == 0 {
		t.Fatal("no secret references found")
	}
	for name := range refs {
		t.Setenv(name, "dummy")
	}
	c, err := config.Load(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	tiles := 0
	services := map[string]bool{"Infrastructure": true, "Monitoring": true, "Home automation": true, "Other": true}
	seen := map[string]bool{}
	for _, p := range c.Pages {
		for _, g := range p.Groups {
			seen[g.Name] = true
			for _, tl := range g.Tiles {
				tiles++
				if services[g.Name] && tl.Href == "" {
					t.Errorf("group %s: tile %q has no href", g.Name, tl.Title)
				}
				if services[g.Name] && tl.Check == nil && len(tl.Values) == 0 {
					t.Errorf("group %s: tile %q has neither check nor values", g.Name, tl.Title)
				}
			}
		}
	}
	for _, g := range []string{"Cluster", "Network & NAS", "Infrastructure", "Monitoring", "Home automation", "Other"} {
		if !seen[g] {
			t.Errorf("group %q missing", g)
		}
	}
	if tiles < 25 {
		t.Errorf("got %d tiles, want >= 25", tiles)
	}
}

// secretKeys are YAML keys whose value must be a secret reference.
var secretKeys = map[string]bool{
	"token": true, "key": true, "authorization": true, "x-api-key": true,
	"password": true, "password_hash": true, "api_key": true, "apikey": true,
}

var keyLine = regexp.MustCompile(`^\s*#?\s*-?\s*([A-Za-z0-9_-]+):\s*(.*?)\s*$`)

var onlyRef = regexp.MustCompile(`^(Bearer )?\$\{(EZDASH_SECRET_[A-Za-z0-9_]+|file:[^}]+)\}$`)

func TestHomelabNoPlaintextSecrets(t *testing.T) {
	for _, n := range homelabFiles {
		b, err := os.ReadFile(filepath.Join("homelab", n))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			m := keyLine.FindStringSubmatch(line)
			if m == nil || !secretKeys[strings.ToLower(m[1])] || m[2] == "" {
				continue
			}
			v := strings.Trim(m[2], `"'`)
			if !onlyRef.MatchString(v) {
				t.Errorf("%s:%d: %s is not a secret reference", n, i+1, m[1])
			}
		}
	}
}

func TestHomelabNotEmbedded(t *testing.T) {
	if _, err := fs.Stat(examples.Config, "homelab"); err == nil {
		t.Fatal("examples/homelab must not be embedded")
	}
}
