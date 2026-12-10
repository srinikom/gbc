//go:build gbc

package color

// Color can convert itself to alpha-premultiplied 16-bits per channel RGBA.
// The conversion may be lossy. (GBC: Color is cloneable, 0039: every
// color type must be cloneable, and clone(c) copies a color.)
type Color interface {
	cloneable
	// RGBA returns the alpha-premultiplied red, green, blue and alpha values
	// for the color. Each value ranges within [0, 0xffff], but is represented
	// by a uint32 so that multiplying by a blend factor up to 0xffff will not
	// overflow.
	//
	// An alpha-premultiplied color component c has been scaled by alpha (a),
	// so has valid values 0 <= c <= a.
	RGBA() (r, g, b, a uint32)
}

// Model can convert any [Color] to one from its own color model. The conversion
// may be lossy. (GBC: Model is cloneable, 0039.)
type Model interface {
	cloneable
	Convert(c Color) Color
}
