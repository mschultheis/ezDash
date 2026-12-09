package config

import "testing"

func TestBuildLanguage(t *testing.T) {
	for in, want := range map[string]string{"": "", "auto": "", "en": "en", "de": "de"} {
		got, err := buildLanguage(in)
		if err != nil || got != want {
			t.Errorf("buildLanguage(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"fr", "DE", "de-DE", " en"} {
		if _, err := buildLanguage(in); err == nil {
			t.Errorf("buildLanguage(%q): want error", in)
		}
	}
}
