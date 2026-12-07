// Package examples embeds the example configuration used to seed an empty config dir.
package examples

import "embed"

// Config holds the example yaml files under the "config" directory.
//
//go:embed config
var Config embed.FS
