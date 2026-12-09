package config

import (
	"fmt"
	"net/url"
	"strings"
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
