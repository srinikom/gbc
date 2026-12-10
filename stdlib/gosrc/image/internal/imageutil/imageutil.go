// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package imageutil contains code shared by image-related packages.
//
// GBC standard library (M82): Go 1.26.2's imageutil.go and impl.go (the
// output of its gen.go, which is left out with the go:generate line),
// lowered by go run ./stdlib/lower; a library-only internal package
// (0014 amendment), imported by image/draw and image/jpeg. Edit: impl.go's
// dpix[x : x+4 : len(dpix)] is dpix[x : x+4] (a 3-index slice; views have
// no capacity, and Go's cap there is only a bounds-check hint).
package imageutil
