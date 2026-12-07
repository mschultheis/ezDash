// Package secrets resolves restricted secret references and redacts secret
// values from messages.
//
// Only two reference forms are allowed: ${EZDASH_SECRET_<NAME>} (environment
// variable) and ${file:<path>} (file below the secrets directory).
package secrets

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Resolver looks up secret values. Env has the signature of os.LookupEnv.
type Resolver struct {
	Env func(string) (string, bool)
	Dir string
}

// FromEnv returns a Resolver using the process environment and
// $EZDASH_SECRETS_DIR (default /secrets).
func FromEnv() Resolver {
	dir := os.Getenv("EZDASH_SECRETS_DIR")
	if dir == "" {
		dir = "/secrets"
	}
	return Resolver{Env: os.LookupEnv, Dir: dir}
}

var envName = regexp.MustCompile(`^EZDASH_SECRET_[A-Za-z0-9_]+$`)

// walk calls fn for every ${...} reference in s and returns the text with
// each reference replaced by fn's result. Errors name the reference only.
func walk(s string, fn func(ref, body string) (string, error)) (string, error) {
	var out strings.Builder
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			out.WriteString(s)
			return out.String(), nil
		}
		out.WriteString(s[:i])
		j := strings.IndexByte(s[i:], '}')
		if j < 0 {
			return "", fmt.Errorf("unterminated secret reference %q", s[i:])
		}
		ref := s[i : i+j+1]
		v, err := fn(ref, ref[2:len(ref)-1])
		if err != nil {
			return "", err
		}
		out.WriteString(v)
		s = s[i+j+1:]
	}
}

func (r Resolver) filePath(ref, body string) (string, error) {
	p, ok := strings.CutPrefix(body, "file:")
	if !ok || p == "" {
		return "", fmt.Errorf("secret reference %s not allowed", ref)
	}
	p = filepath.Clean(p)
	if !strings.HasPrefix(p, filepath.Clean(r.Dir)+string(filepath.Separator)) {
		return "", fmt.Errorf("secret reference %s: path outside secrets directory", ref)
	}
	return p, nil
}

// Check verifies that every reference in s is syntactically valid and in an
// allowed namespace. It does NOT require the variable or file to exist;
// existence is verified by Expand at use time.
func (r Resolver) Check(s string) error {
	_, err := walk(s, func(ref, body string) (string, error) {
		if strings.HasPrefix(body, "file:") {
			_, err := r.filePath(ref, body)
			return "", err
		}
		if !envName.MatchString(body) {
			return "", fmt.Errorf("secret reference %s not allowed", ref)
		}
		return "", nil
	})
	return err
}

// Expand replaces every reference in s with its value. A missing variable or
// file is an error naming the reference.
func (r Resolver) Expand(s string) (string, error) {
	if err := r.Check(s); err != nil {
		return "", err
	}
	return walk(s, func(ref, body string) (string, error) {
		if strings.HasPrefix(body, "file:") {
			p, _ := r.filePath(ref, body)
			b, err := os.ReadFile(p)
			if err != nil {
				return "", fmt.Errorf("secret reference %s: file not readable", ref)
			}
			return strings.TrimRight(string(b), "\r\n"), nil
		}
		v, ok := r.Env(body)
		if !ok {
			return "", fmt.Errorf("secret reference %s: variable not set", ref)
		}
		return v, nil
	})
}

var userinfo = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/\s@"]+@`)

// Redact replaces every occurrence of each non-empty secret with *** and
// strips userinfo from URLs (https://u:p@h -> https://***@h).
func Redact(msg string, secrets ...string) string {
	for _, s := range secrets {
		if s != "" {
			msg = strings.ReplaceAll(msg, s, "***")
		}
	}
	return userinfo.ReplaceAllString(msg, "${1}***@")
}
