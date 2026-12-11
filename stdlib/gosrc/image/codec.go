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

// staticCodec is the codec of a format registered with RegisterFormat.
type staticCodec struct {
	decode       func(io.Reader) (Image, error)
	decodeConfig func(io.Reader) (Config, error)
}

//gbc:param r=ref
func (c staticCodec) Decode(r io.Reader) (Image, error) { return c.decode(r) }

//gbc:param r=ref
func (c staticCodec) DecodeConfig(r io.Reader) (Config, error) { return c.decodeConfig(r) }

// funcCodec is RegisterFormat's codec of decode and decodeConfig.
//
//gbc:param decode=func(ref)+static decodeConfig=func(ref)+static
func funcCodec(decode func(io.Reader) (Image, error), decodeConfig func(io.Reader) (Config, error)) Codec {
	return staticCodec{decode: decode, decodeConfig: decodeConfig}
}
