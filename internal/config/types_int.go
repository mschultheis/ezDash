package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/mschultheis/ezdash/internal/secrets"
)

// Default icon settings (see Settings.Icons).
const (
	defaultIconStyle  = "mono"
	defaultIconRemote = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons"
)

// IconSettings is the icons section of ezdash.yaml.
type IconSettings struct {
	// Remote allows the server to fetch icons that are not bundled or
	// provided by the user.
	Remote bool
	// RemoteBase is the absolute https base URL of the dashboard-icons
	// layout (<base>/svg/<name>.svg, <base>/png/<name>.png).
	RemoteBase string
}

type rawIcons struct {
	Remote     *bool  `yaml:"remote"`
	RemoteBase string `yaml:"remote_base"`
}

// buildIcons validates icon_style and icons and fills the Settings fields.
func buildIcons(style string, r rawIcons, s *Settings) error {
	switch style {
	case "":
		style = defaultIconStyle
	case "mono", "brand":
	default:
		return fmt.Errorf("ezdash.yaml: icon_style: must be mono or brand")
	}
	s.IconStyle = style
	s.Icons = IconSettings{Remote: r.Remote == nil || *r.Remote, RemoteBase: defaultIconRemote}
	if r.RemoteBase != "" {
		u, err := url.Parse(r.RemoteBase)
		if err != nil || u.Host == "" || !strings.EqualFold(u.Scheme, "https") {
			return fmt.Errorf("ezdash.yaml: icons.remote_base: must be an absolute https URL")
		}
		s.Icons.RemoteBase = strings.TrimRight(r.RemoteBase, "/")
	}
	return nil
}

// BasicAuth is HTTP basic authentication for an http source. Both fields are
// unexpanded: they may be literals or ${EZDASH_SECRET_<NAME>} references.
type BasicAuth struct {
	User     string `yaml:"user"`
	Password string `yaml:"password"`
}

// checkBasicAuth validates the basic_auth block of a source of type typ with
// the given (unexpanded) headers.
func checkBasicAuth(typ string, ba *BasicAuth, headers map[string]string, r secrets.Resolver) error {
	if ba == nil {
		return nil
	}
	if typ != "http" {
		return fmt.Errorf("basic_auth: not allowed for type %s", typ)
	}
	for h := range headers {
		if strings.EqualFold(h, "Authorization") {
			return errors.New("basic_auth: cannot be combined with an Authorization header")
		}
	}
	if ba.User == "" && ba.Password == "" {
		return errors.New("basic_auth: user or password required")
	}
	if err := r.Check(ba.User); err != nil {
		return fmt.Errorf("basic_auth.user: %w", err)
	}
	if err := r.Check(ba.Password); err != nil {
		return fmt.Errorf("basic_auth.password: %w", err)
	}
	return nil
}
