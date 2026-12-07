package config

import (
	"errors"
	"regexp"

	"github.com/mschultheis/ezdash/internal/secrets"
)

func init() { sourceTypes["zabbix"] = true; sourceTypes["netdata"] = true }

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
