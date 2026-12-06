//go:build gbc

// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textproto

// GBC syntax (M75 T2, docs/design/0069-net-extras.md decision 2): a
// Writer owns the bufio.Writer it is given. DotWriter is not provided
// (docs/limitations.md).

import (
	"bufio"
	"fmt"
)

// A Writer implements convenience methods for writing
// requests or responses to a text protocol network connection.
type Writer[a lifetime] struct {
	W bufio.Writer[a]
}

// NewWriter returns a new [Writer] writing to w, which it owns (GBC:
// Go keeps the *bufio.Writer).
func NewWriter[a lifetime](w bufio.Writer[a]) Writer[a] {
	return Writer[a]{W: w}
}

// PrintfLine writes the formatted output followed by \r\n.
func (w mut[Writer[a]]) PrintfLine(format ref[string], args ...any) error {
	s := fmt.Sprintf(*format, args...)
	w.W.WriteString(&s)
	w.W.WriteString(&"\r\n")
	return w.W.Flush()
}
