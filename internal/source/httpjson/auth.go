package httpjson

import (
	"fmt"
	"net/http"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
)

// basicCreds are the expanded basic_auth credentials of a source.
type basicCreds struct{ user, password string }

// expandBasicAuth expands the basic_auth references and returns the
// credentials plus every value that must be redacted from errors and texts.
func expandBasicAuth(ba *config.BasicAuth, r secrets.Resolver) (*basicCreds, []string, error) {
	if ba == nil {
		return nil, nil, nil
	}
	user, err := r.Expand(ba.User)
	if err != nil {
		return nil, nil, fmt.Errorf("basic_auth.user: %w", err)
	}
	pw, err := r.Expand(ba.Password)
	if err != nil {
		return nil, nil, fmt.Errorf("basic_auth.password: %w", err)
	}
	var redact []string
	for _, v := range []string{user, pw} {
		if v != "" {
			redact = append(redact, v)
		}
	}
	redact = append(redact, secretValues(ba.User, r)...)
	redact = append(redact, secretValues(ba.Password, r)...)
	return &basicCreds{user: user, password: pw}, redact, nil
}

// apply sets the Authorization header on req.
func (b *basicCreds) apply(req *http.Request) {
	if b != nil {
		req.SetBasicAuth(b.user, b.password)
	}
}
