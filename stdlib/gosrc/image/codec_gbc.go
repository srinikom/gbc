//go:build gbc

package image

import "io"

// Codec decodes one image format: the object a codec registers with
// [RegisterCodec] (GBC only, docs/design/0081-image.md decision 4: the
// format table holds codec objects, not function values). Codec is
// cloneable (0039): Decode and DecodeConfig call a copy of the
// registered one, made under the table's lock.
type Codec interface {
	cloneable
	// Decode decodes an image from r.
	Decode(r ref[io.Reader]) (Image, error)
	// DecodeConfig decodes the color model and dimensions of an image
	// from r.
	DecodeConfig(r ref[io.Reader]) (Config, error)
}
