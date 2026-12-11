//go:build gbc

package jpeg

// GBC syntax (M82 T6, docs/design/0081-image.md decision 4): jpeg
// registers a codec object with image.RegisterCodec (Go:
// image.RegisterFormat("jpeg", "\xff\xd8", Decode, DecodeConfig)).

import (
	"image"
	"io"
)

// codec is jpeg's entry in image's format table.
type codec struct{}

func (codec) Decode(r ref[io.Reader]) (image.Image, error) { return Decode(r) }

func (codec) DecodeConfig(r ref[io.Reader]) (image.Config, error) { return DecodeConfig(r) }

func init() {
	image.RegisterCodec("jpeg", "\xff\xd8", codec{})
}
