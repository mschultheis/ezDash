package config

import (
	"fmt"
	"path/filepath"
	"regexp"
)

var themeNameRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// checkSettingsM5 validates the theme setting and fills Settings.Theme and
// Settings.ThemeLight.
func checkSettingsM5(r *rawSettings, s *Settings) error {
	t := r.Theme
	if t.Pair {
		if t.Dark == "" {
			return fmt.Errorf("ezdash.yaml: theme.dark is required")
		}
		if t.Light == "" {
			return fmt.Errorf("ezdash.yaml: theme.light is required")
		}
	}
	for _, n := range []struct{ key, name string }{{"theme.dark", t.Dark}, {"theme.light", t.Light}} {
		if n.name != "" && (!themeNameRe.MatchString(n.name) || len(n.name) > 64) {
			return fmt.Errorf("ezdash.yaml: %s: invalid theme name %q", n.key, n.name)
		}
	}
	s.Theme, s.ThemeLight = t.Dark, t.Light
	return nil
}

// snapshotM5 lists the extra files that trigger a reload when they change:
// user themes and custom.css.
func snapshotM5(dir string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "themes", "*.yaml"))
	return append(files, filepath.Join(dir, "custom.css"))
}
