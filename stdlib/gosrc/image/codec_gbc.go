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

// staticCodec is the codec of a format registered with RegisterFormat:
// its two static function values (docs/design/0081-image.md, "Amends
// 0013 and 0048"), code pointers without an environment, so the codec
// is Copy, Send and Sync and the table may call it from any goroutine.
type staticCodec struct {
	decode       func(static, ref[io.Reader]) (Image, error)
	decodeConfig func(static, ref[io.Reader]) (Config, error)
}

func (c ref[staticCodec]) Decode(r ref[io.Reader]) (Image, error) { return c.decode(r) }

func (c ref[staticCodec]) DecodeConfig(r ref[io.Reader]) (Config, error) { return c.decodeConfig(r) }

// funcCodec is RegisterFormat's codec of decode and decodeConfig.
func funcCodec(decode func(static, ref[io.Reader]) (Image, error), decodeConfig func(static, ref[io.Reader]) (Config, error)) Codec {
	return staticCodec{decode: decode, decodeConfig: decodeConfig}
}
