// Package runtime embeds the C target runtime (gbc_rt.h) that is linked into
// every GBC program. The runtime has no garbage collector and depends only
// on the C standard library.
package runtime

import (
	_ "embed"
	"strings"
)

//go:embed gbc_rt.h
var header string

//go:embed gbc_uprint.h
var uprint string

// Header is the runtime source (gbc_rt.h with the generated Unicode print
// table of gbc_uprint.h spliced in).
var Header = strings.Replace(header, "/* @GBC_UPRINT@ */\n", uprint, 1)

// OneFile returns runtime source (Header or Std) for the one-file build
// (-release, emit-c): a definition marked `/* @unit-inline */` is
// `static inline` only so unit builds can inline it, and becomes plain
// `static` (docs/design/0027-build-cache.md decision 5).
func OneFile(src string) string {
	return strings.ReplaceAll(src, UnitInline+"\nstatic inline ", UnitInline+"\nstatic ")
}

// UnitInline marks a runtime function that is inline in unit builds only.
const UnitInline = "/* @unit-inline */"

// Std holds the C implementations of standard-library externs
// (docs/design/0014-stdlib.md), emitted only for programs that use them.
//
//go:embed gbc_std.h
var Std string

// Prelude is GBC source compiled into programs that use errors.New,
// fmt.Errorf, fmt.Fprint*, recover or fmt functions as values.
//
//go:embed prelude.go.txt
var Prelude string

// PreludeSyncMap is the prelude's second file, sync.Map (docs/design/
// 0072-translator-corpus-gaps-4.md decision 5), compiled only into
// programs that name sync.Map (its mutex and arc handles would otherwise
// make every program using the prelude a threaded one).
//
//go:embed prelude_syncmap.go.txt
var PreludeSyncMap string
