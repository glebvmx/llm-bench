// Package llmbench carries the versioned datasets used by the command line tool.
package llmbench

import "embed"

//go:embed tests.json datasets/*/*/*.json
var Data embed.FS
