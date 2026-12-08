package config

import (
	"errors"

	"gopkg.in/yaml.v3"
)

// themeSpec is the `theme:` setting: a name, or {dark, light}.
type themeSpec struct {
	Dark, Light string
	Pair        bool // written as a mapping
}

func (t *themeSpec) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		return n.Decode(&t.Dark)
	case yaml.MappingNode:
		var m struct {
			Dark  string `yaml:"dark"`
			Light string `yaml:"light"`
		}
		dec := n.Decode // unknown keys are caught below
		if err := dec(&m); err != nil {
			return err
		}
		for i := 0; i < len(n.Content); i += 2 {
			if k := n.Content[i].Value; k != "dark" && k != "light" {
				return errors.New("theme: unknown field " + k)
			}
		}
		*t = themeSpec{Dark: m.Dark, Light: m.Light, Pair: true}
		return nil
	}
	return errors.New("theme must be a name or {dark, light}")
}
