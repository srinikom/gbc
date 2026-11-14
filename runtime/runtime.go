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

// Std holds the C implementations of standard-library externs
// (docs/design/0014-stdlib.md), emitted only for programs that use them.
//
//go:embed gbc_std.h
var Std string

// Prelude is GBC source compiled into programs that use errors.New or
// fmt.Errorf.
//
//go:embed prelude.go.txt
var Prelude string
