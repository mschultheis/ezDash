package config

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/mschultheis/ezdash/internal/secrets"
)

func init() {
	sourceTypes["zabbix"] = true
	sourceTypes["netdata"] = true
	sourceTypes["influxdb"] = true
}

var tokenRef = regexp.MustCompile(`^\$\{[^}]+\}$`)

// checkToken accepts an empty token or exactly one secret reference. The
// returned error never contains the token value.
func checkToken(tok string, r secrets.Resolver) error {
	if tok == "" {
		return nil
	}
	if !tokenRef.MatchString(tok) || r.Check(tok) != nil {
		return errors.New("only a secret reference like ${EZDASH_SECRET_NAME} is allowed")
	}
	return nil
}

// checkDatabase validates the database field of a source of type typ: only
// influxdb sources take one, and it is a plain name (no secret references).
func checkDatabase(typ, db string) error {
	if db == "" {
		return nil
	}
	if typ != "influxdb" {
		return fmt.Errorf("database is not allowed for type %s", typ)
	}
	if strings.Contains(db, "${") {
		return errors.New("database: secret references are not allowed")
	}
	return nil
}

// CheckInfluxQuery reports whether q is a single InfluxQL SELECT or SHOW
// statement. It is checked at load time and again before every request, so
// a template cannot write or drop data.
func CheckInfluxQuery(q string) error { return checkInfluxQuery(q) }

var errInfluxQuery = errors.New("query: only a single SELECT or SHOW statement is allowed")

func checkInfluxQuery(q string) error {
	q = strings.TrimSpace(q)
	kw := q
	if i := strings.IndexFunc(q, unicode.IsSpace); i >= 0 {
		kw = q[:i]
	}
	if !strings.EqualFold(kw, "select") && !strings.EqualFold(kw, "show") {
		return errInfluxQuery
	}
	// Look at the statement outside of quoted strings and identifiers.
	var out strings.Builder
	var quote rune
	esc := false
	for _, c := range q {
		switch {
		case quote != 0:
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == quote {
				quote = 0
			}
			out.WriteByte(' ')
		case c == '\'' || c == '"':
			quote = c
			out.WriteByte(' ')
		default:
			out.WriteRune(c)
		}
	}
	bare := out.String()
	if strings.Contains(bare, ";") {
		return errInfluxQuery
	}
	for _, w := range strings.FieldsFunc(bare, func(c rune) bool { return !unicode.IsLetter(c) && c != '_' }) {
		if strings.EqualFold(w, "into") {
			return errors.New("query: SELECT ... INTO is not allowed")
		}
	}
	return nil
}
