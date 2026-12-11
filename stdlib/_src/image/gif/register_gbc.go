//go:build gbc

package gif

// GBC syntax (M82 T5, docs/design/0081-image.md decision 4): gif
// registers a codec object with image.RegisterCodec (Go:
// image.RegisterFormat("gif", "GIF8?a", Decode, DecodeConfig)).

import (
	"image"
	"io"
)

// codec is gif's entry in image's format table.
type codec struct{}

func (codec) Decode(r ref[io.Reader]) (image.Image, error) { return Decode(r) }

func (codec) DecodeConfig(r ref[io.Reader]) (image.Config, error) { return DecodeConfig(r) }

func init() {
	image.RegisterCodec("gif", "GIF8?a", codec{})
}
