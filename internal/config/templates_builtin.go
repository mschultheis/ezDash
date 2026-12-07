package config

import "embed"

// builtinTemplates holds the widget templates shipped with ezDash. A file of
// the same name in <config>/widgets/ takes precedence.
//
//go:embed widgets/*.yaml
var builtinTemplates embed.FS
