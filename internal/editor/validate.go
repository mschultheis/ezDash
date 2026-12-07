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
// private temp directory. Loader errors become *ValidationError.
func (s *Store) validate(name string, content []byte) error {
	tmp, err := os.MkdirTemp("", "ezdash-validate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, f := range Files {
		b := content
		if f != name {
			b, err = os.ReadFile(filepath.Join(s.dir, f))
			if errors.Is(err, fs.ErrNotExist) {
				continue // the loader decides whether the file is optional
			}
			if err != nil {
				return err
			}
		}
		if err := os.WriteFile(filepath.Join(tmp, f), b, 0o600); err != nil {
			return err
		}
	}
	if _, err := config.LoadWith(tmp, s.r); err != nil {
		msg := strings.ReplaceAll(err.Error(), tmp+string(filepath.Separator), "")
		msg = strings.ReplaceAll(msg, tmp, "")
		msg = quoted.ReplaceAllString(msg, "…")
		return &ValidationError{Msg: secrets.Redact(msg)}
	}
	return nil
}
