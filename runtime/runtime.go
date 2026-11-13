// Package runtime embeds the C target runtime (gbc_rt.h) that is linked into
// every GBC program. The runtime has no garbage collector and depends only
// on the C standard library.
package runtime

import _ "embed"

//go:embed gbc_rt.h
var Header string

// Prelude is GBC source compiled into programs that use errors.New or
// fmt.Errorf.
//
//go:embed prelude.go.txt
var Prelude string
