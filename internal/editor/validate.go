package editor

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
)

// quoted matches backtick-quoted spans, in which yaml.v3 type errors echo
// (possibly secret) values.
var quoted = regexp.MustCompile("`[^`]*`")

// validate loads the whole config with name replaced by content, using a
// private temp directory, and returns the loaded candidate config. The temp
// directory links to the real widgets/ directory, so templates resolve
// exactly as in production (custom templates, also those shadowing a
// built-in). Loader errors become *ValidationError.
// dashboard.yaml is loaded strictly (config.LoadStrictWith).
func (s *Store) validate(name string, content []byte) (*config.Config, error) {
	tmp, err := os.MkdirTemp("", "ezdash-validate-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp) // removes the link, never the linked directory
	if err := linkWidgets(s.dir, tmp); err != nil {
		return nil, err
	}
	for _, f := range Files {
		b := content
		if f != name {
			b, err = os.ReadFile(filepath.Join(s.dir, f))
			if errors.Is(err, fs.ErrNotExist) {
				continue // the loader decides whether the file is optional
			}
			if err != nil {
				return nil, err
			}
		}
		if err := os.WriteFile(filepath.Join(tmp, f), b, 0o600); err != nil {
			return nil, err
		}
	}
	// Writes of dashboard.yaml use the strict loader: tile checks the
	// loader only keeps for compatibility (with a warning) are not written.
	load := config.LoadWith
	if name == "dashboard.yaml" {
		load = config.LoadStrictWith
	}
	c, err := load(tmp, s.r)
	if err != nil {
		msg := strings.ReplaceAll(err.Error(), tmp+string(filepath.Separator), "")
		msg = strings.ReplaceAll(msg, tmp, "")
		msg = quoted.ReplaceAllString(msg, "…")
		return nil, &ValidationError{Msg: secrets.Redact(msg)}
	}
	return c, nil
}

// linkWidgets makes <tmp>/widgets a symlink to <dir>/widgets if that
// exists. The loader only reads templates, so nothing is written through
// the link.
func linkWidgets(dir, tmp string) error {
	src, err := filepath.Abs(filepath.Join(dir, "widgets"))
	if err != nil {
		return err
	}
	if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return os.Symlink(src, filepath.Join(tmp, "widgets"))
}
