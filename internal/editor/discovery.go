package editor

import (
	"net/http"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/discovery"
	"github.com/mschultheis/ezdash/internal/secrets"
)

// errDiscoveredTile answers edits of a tile that only exists through
// discovery (spec §6.7).
const errDiscoveredTile = "tile is discovered; edit its annotation or pin it"

// Discovery is the discovery state the editor shows in its Discovery panel:
// the providers and the discovered tiles with their merge results (Items
// and Status in the same order, see config.Store.Discovered).
type Discovery struct {
	Providers []discovery.ProviderStatus
	Items     []config.DiscoveredTile
	Status    []config.DiscoveredStatus
}

// discoveryFunc is stored in Store.discovery.
type discoveryFunc func() Discovery

// SetDiscovery makes the editor read the discovery state from f (nil: no
// discovery). Without it GET /api/editor/discovery answers empty lists.
func (s *Store) SetDiscovery(f func() Discovery) {
	if f == nil {
		s.discovery.Store(nil)
		return
	}
	df := discoveryFunc(f)
	s.discovery.Store(&df)
}

func (s *Store) discoveryState() Discovery {
	if f := s.discovery.Load(); f != nil {
		return (*f)()
	}
	return Discovery{}
}

// discoveredID reports whether id is a tile placed by discovery (not one
// of dashboard.yaml).
func (s *Store) discoveredID(id string) bool {
	for _, st := range s.discoveryState().Status {
		if st.ID == id && st.State == config.DiscoveredStateTile {
			return true
		}
	}
	return false
}

type refJSON struct {
	Provider  string `json:"provider"`
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"` // empty for kind-level issues (403, missing CRD)
}

type issueJSON struct {
	Ref    refJSON `json:"ref"`
	Object string  `json:"object"`
	Key    string  `json:"key,omitempty"`
	Error  string  `json:"error"`
}

type providerJSON struct {
	Name    string      `json:"name"`
	LastOK  *time.Time  `json:"lastOK,omitempty"`
	Error   string      `json:"error,omitempty"`
	Hint    string      `json:"hint,omitempty"`
	Objects int         `json:"objects"`
	Tiles   int         `json:"tiles"`
	Skipped int         `json:"skipped"`
	Issues  []issueJSON `json:"issues"`
}

// pinJSON is a discovered tile as dashboard.yaml would hold it, plus
// Discovered (the source object, dropped by the frontend when pinning).
// Params are the label values: secret params are references.
type pinJSON struct {
	ID         string            `json:"id"`
	Title      string            `json:"title,omitempty"`
	Icon       string            `json:"icon,omitempty"`
	Href       string            `json:"href,omitempty"`
	Widget     string            `json:"widget,omitempty"` // link for tiles without template
	Size       string            `json:"size,omitempty"`
	Template   string            `json:"template,omitempty"`
	Params     map[string]string `json:"params,omitempty"`
	Check      *checkJSON        `json:"check,omitempty"`
	Discovered string            `json:"discovered"`
}

type checkJSON struct {
	HTTP       string `json:"http,omitempty"`
	TCP        string `json:"tcp,omitempty"`
	Docker     string `json:"docker,omitempty"`
	Kubernetes string `json:"kubernetes,omitempty"`
}

type objectJSON struct {
	Ref    refJSON  `json:"ref"`
	Object string   `json:"object"`
	ID     string   `json:"id"`
	State  string   `json:"state"`
	Error  string   `json:"error,omitempty"`
	Stale  bool     `json:"stale,omitempty"`
	Tile   *pinJSON `json:"tile,omitempty"` // only for placed tiles (Pin)
}

func refOf(r config.ObjectRef) refJSON {
	return refJSON{Provider: r.Provider, Kind: r.Kind, Namespace: r.Namespace, Name: r.Name}
}

// redact removes secret values of the process from a provider or merge
// error; they should never carry one, this is the last line.
func redact(msg string) string {
	return secrets.RedactAll(secrets.Redact(msg), secrets.ProcessValues())
}

func (a *api) getDiscovery(w http.ResponseWriter, _ *http.Request) {
	d := a.st.discoveryState()
	providers := make([]providerJSON, 0, len(d.Providers))
	for _, p := range d.Providers {
		pj := providerJSON{Name: p.Name, Error: redact(p.Error), Hint: p.Hint,
			Objects: p.Objects, Tiles: p.Tiles, Skipped: p.Skipped, Issues: []issueJSON{}}
		if !p.LastOK.IsZero() {
			t := p.LastOK.UTC()
			pj.LastOK = &t
		}
		for _, is := range p.Issues {
			pj.Issues = append(pj.Issues, issueJSON{Ref: refOf(is.Ref), Object: is.Ref.String(),
				Key: is.Key, Error: redact(is.Error)})
		}
		providers = append(providers, pj)
	}
	objects := make([]objectJSON, 0, len(d.Status))
	for i, st := range d.Status {
		o := objectJSON{Ref: refOf(st.Ref), Object: st.Ref.String(), ID: st.ID, State: st.State,
			Error: redact(st.Error), Stale: st.Stale}
		// Items and Status are read under different locks: pair them only
		// if they still describe the same object.
		if st.State == config.DiscoveredStateTile && i < len(d.Items) &&
			d.Items[i].Ref == st.Ref && d.Items[i].ID == st.ID {
			o.Tile = pinOf(d.Items[i])
		}
		objects = append(objects, o)
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers, "objects": objects})
}

// pinOf is the dashboard.yaml form of a placed discovered tile.
func pinOf(t config.DiscoveredTile) *pinJSON {
	p := &pinJSON{ID: t.ID, Title: t.Title, Icon: t.Icon, Href: t.Href, Size: t.Size,
		Template: t.Template, Params: t.Params, Discovered: t.Ref.String()}
	if t.Template == "" {
		p.Widget = "link"
	}
	if c := t.PinCheck(); c != nil {
		p.Check = &checkJSON{HTTP: c.HTTP, TCP: c.TCP, Docker: c.Docker, Kubernetes: c.Kubernetes}
	}
	return p
}
