package config

// Metrics is the validated metrics section of ezdash.yaml.
type Metrics struct {
	// Disabled switches /metrics off (404 on every listener).
	Disabled bool
	// Public serves /metrics on the main listener without sign-in even when
	// auth is configured.
	Public bool
}

type rawMetrics struct {
	Enabled *bool `yaml:"enabled"`
	Public  bool  `yaml:"public"`
}

func loadMetrics(r rawMetrics, s *Settings) {
	s.Metrics = Metrics{Disabled: r.Enabled != nil && !*r.Enabled, Public: r.Public}
}
