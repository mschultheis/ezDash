package config

import "time"

// History configures the on-disk history store.
type History struct {
	Retention, Raw, Resolution time.Duration
	Disabled                   bool
}

// HTTPOptions are the settings specific to type "http" sources.
type HTTPOptions struct {
	Method, Body string
	Format       string // "" or "json" (default), "prometheus"
	InsecureTLS  bool
}

// ScriptOptions are the settings specific to type "script" sources. Dir is
// the absolute <config-dir>/scripts directory, set at load time.
type ScriptOptions struct {
	Dir, Command string
	Args         []string
	Env          map[string]string
}

// rawHistory is the YAML shape of the history block in ezdash.yaml.
type rawHistory struct {
	Retention  string `yaml:"retention"`
	Raw        string `yaml:"raw"`
	Resolution string `yaml:"resolution"`
	Enabled    *bool  `yaml:"enabled"`
}

// rawSourceM2 holds the M2 source fields, inlined into the raw source.
type rawSourceM2 struct {
	Method      string            `yaml:"method"`
	Body        string            `yaml:"body"`
	InsecureTLS bool              `yaml:"insecure_tls"`
	Format      string            `yaml:"format"`
	Command     string            `yaml:"command"`
	Args        []string          `yaml:"args"`
	Env         map[string]string `yaml:"env"`
}
