// Package web embeds the built frontend (web/dist).
package web

import "embed"

// Dist holds the built frontend. Only dist/.placeholder is committed; `just
// build` fills it before compiling the binary.
//
//go:embed all:dist
var Dist embed.FS
