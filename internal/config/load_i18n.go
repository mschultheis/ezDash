package config

import (
	"fmt"
	"slices"
)

// UILanguages are the locales the web UI ships translations for.
var UILanguages = []string{"en", "de"}

// buildLanguage validates ezdash.yaml `language:`. "" and "auto" mean: follow
// the browser; the result is then "".
func buildLanguage(v string) (string, error) {
	if v == "" || v == "auto" {
		return "", nil
	}
	if !slices.Contains(UILanguages, v) {
		return "", fmt.Errorf("ezdash.yaml: language: %q is not supported (auto, en, de)", v)
	}
	return v, nil
}
