//go:build gbc

package png

// GBC syntax (M82 T3, docs/design/0081-image.md decision 4): png
// registers a codec object with image.RegisterCodec (Go:
// image.RegisterFormat("png", pngHeader, Decode, DecodeConfig)).

import (
	"image"
	"io"
)

// codec is png's entry in image's format table.
type codec struct{}

func (codec) Decode(r ref[io.Reader]) (image.Image, error) { return Decode(r) }

func (codec) DecodeConfig(r ref[io.Reader]) (image.Config, error) { return DecodeConfig(r) }

func init() {
	image.RegisterCodec("png", pngHeader, codec{})
}
