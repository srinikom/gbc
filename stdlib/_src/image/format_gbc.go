//go:build gbc

// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

// GBC syntax (M82 T3, docs/design/0081-image.md decision 4): Decode and
// DecodeConfig lend the caller's stream to a bufReader (Go's asReader
// wraps it in a bufio.Reader) and the bufReader to the codec, whose
// Decode borrows it (an io.Reader Go code cannot lend from a borrowing
// struct of its own package).

import "io"

// bufReader is Go's bufio.Reader over the stream Decode and
// DecodeConfig are given: Read, ReadByte and Peek's comparison with a
// magic string. Its buffer is behind a mutex, so Read takes a shared
// receiver and a bufReader is an io.Reader.
type bufReader[a lifetime] struct {
	rd ref[io.Reader, a]
	mu mutex[bufState]
}

func (b ref[bufReader[a]]) Read(p mutview[byte]) (int, error) {
	g := b.mu.Lock()
	return g.read(b.rd, p)
}

func (b ref[bufReader[a]]) ReadByte() (byte, error) {
	g := b.mu.Lock()
	return g.readByte(b.rd)
}

// sniff determines the format of r's data. (GBC: ok reports whether one
// matched; Go returns the zero format, whose decode is nil.)
func sniff[a lifetime](r ref[bufReader[a]]) (format, bool) {
	fs := snapshot()
	for i := 0; i < len(fs); i++ {
		g := r.mu.Lock()
		ok := g.peekMatch(r.rd, &fs[i].magic)
		g.Unlock()
		if ok {
			return take(fs[i]), true
		}
	}
	return format{}, false
}

// Decode decodes an image that has been encoded in a registered format.
// The string returned is the format name used during format registration.
// Format registration is typically done by an init function in the codec-
// specific package.
func Decode(r ref[io.Reader]) (Image, string, error) {
	rr := bufReader{rd: r}
	f, ok := sniff(&rr)
	if !ok {
		return nil, "", ErrFormat
	}
	m, err := f.codec.Decode(&rr)
	return m, f.name, err
}

// DecodeConfig decodes the color model and dimensions of an image that has
// been encoded in a registered format. The string returned is the format name
// used during format registration. Format registration is typically done by
// an init function in the codec-specific package.
func DecodeConfig(r ref[io.Reader]) (Config, string, error) {
	rr := bufReader{rd: r}
	f, ok := sniff(&rr)
	if !ok {
		return Config{}, "", ErrFormat
	}
	c, err := f.codec.DecodeConfig(&rr)
	return c, f.name, err
}
