package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"

	"github.com/mschultheis/ezdash/internal/secrets"
	"gopkg.in/yaml.v3"
)

// SingleTileID is the id of a tile loaded by LoadTile that has none.
const SingleTileID = "test"

// LoadTile loads one tile, written as in dashboard.yaml, against c the way
// the loader does (template expansion and validation), without changing c
// or writing anything. It returns a copy of c whose Sources include the
// tile's implicit sources and whose only page holds the tile. dir is the
// config directory (for widgets/).
func LoadTile(dir string, c *Config, r secrets.Resolver, data []byte) (*Config, Tile, error) {
	var rt rawTile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&rt); err != nil {
		if errors.Is(err, io.EOF) {
			err = errors.New("empty tile")
		}
		return nil, Tile{}, fmt.Errorf("tile: %w", err)
	}
	cc := *c
	cc.Sources = maps.Clone(c.Sources)
	if cc.Sources == nil {
		cc.Sources = map[string]SourceConfig{}
	}
	tplName := rt.Template
	rt, err := expandTemplate(dir, &cc, r, rt, map[string]*template{})
	if err != nil {
		return nil, Tile{}, fmt.Errorf("tile: %w", err)
	}
	t, err := buildTile(&cc, rt, SingleTileID)
	if err != nil && tplName != "" {
		err = fmt.Errorf("template %q: %w", tplName, err)
	}
	if err != nil {
		return nil, Tile{}, fmt.Errorf("tile: %w", err)
	}
	cc.Pages = []Page{{Groups: []Group{{Tiles: []Tile{t}}}}}
	cc.Kiosks = nil
	return &cc, t, nil
}
