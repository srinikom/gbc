//go:build !gbc

package color

// Go's spelling of iface_gbc.go, which GBC compiles instead: GBC's Color
// and Model are cloneable (0039), which Go cannot say.

// Color can convert itself to alpha-premultiplied 16-bits per channel RGBA.
// The conversion may be lossy.
type Color interface {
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
// may be lossy.
type Model interface {
	Convert(c Color) Color
}

func clone(c Color) Color { return c }

type modelFunc struct {
	f func(Color) Color
}

func (m modelFunc) Convert(c Color) Color {
	return m.f(c)
}

//gbc:param f=static
func newModelFunc(f func(Color) Color) Model { return modelFunc{f} }
