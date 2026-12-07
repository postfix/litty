// Package packs embeds the rule packs, one file per agent program.
package packs

import "embed"

// FS holds the <agent>.rules files.
//
//go:embed *.rules
var FS embed.FS
