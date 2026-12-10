// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package palette provides standard color palettes.
//
// GBC standard library (M82): Go 1.26.2's palette.go, lowered by go run
// ./stdlib/lower, unchanged; this file is Go's generate.go without its
// go:generate line. Plan9 and WebSafe are package-level slices of
// color.RGBA values (docs/design/0081-image.md decision 3); passing one
// where an owned palette is needed (image.NewPaletted) copies it
// (decision 5).
package palette
