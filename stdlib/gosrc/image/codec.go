//go:build !gbc

package image

import "io"

// Go's spelling of codec_gbc.go, which GBC compiles instead: GBC's
// Codec is cloneable (0039), which Go cannot say.

// Codec decodes one image format: the object a codec registers with
// [RegisterCodec] (GBC only).
type Codec interface {
	// Decode decodes an image from r.
	//
	//gbc:param r=ref
	Decode(r io.Reader) (Image, error)
	// DecodeConfig decodes the color model and dimensions of an image
	// from r.
	//
	//gbc:param r=ref
	DecodeConfig(r io.Reader) (Config, error)
}

func clone(c Codec) Codec { return c }
