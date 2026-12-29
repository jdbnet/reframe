// Package ui embeds the built Angular app.
package ui

import "embed"

// dist/.gitkeep keeps this compiling before the UI has been built.
//
//go:embed all:dist
var FS embed.FS
