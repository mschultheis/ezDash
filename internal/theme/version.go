package theme

import (
	"bytes"
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"
)

// Version is the only supported theme file format.
const Version = 1

// checkVersion reads ezdash_theme before the strict decode, so a file of a
// different format version reports the version, not an unknown field.
func checkVersion(data []byte) error {
	var v struct {
		V *int `yaml:"ezdash_theme"`
	}
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&v); err != nil {
		return err
	}
	if v.V == nil {
		return errors.New("missing ezdash_theme: 1")
	}
	if *v.V != Version {
		return fmt.Errorf("unsupported ezdash_theme %d", *v.V)
	}
	return nil
}
