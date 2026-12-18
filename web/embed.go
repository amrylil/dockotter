package web

import "embed"

// DistFS embeds the compiled static frontend assets from web/dist.
//
//go:embed all:dist
var DistFS embed.FS
