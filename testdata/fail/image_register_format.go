package main

// image.RegisterFormat and color.ModelFunc take static function
// parameters (M82 T4, docs/design/0081-image.md "Amends 0013 and
// 0048"): only named functions and function literals that capture
// nothing. A literal capturing a local, and a function value whose
// environment is not known (an owning closure returned by a call), are
// rejected at the call, naming the parameter.

import (
	"errors"
	"image"
	"image/color"
	"io"
)

func decode(r io.Reader) (image.Image, error) { return nil, errors.New("x") }

func config(r io.Reader) (image.Config, error) { return image.Config{}, errors.New("x") }

func limited(limit int) {
	image.RegisterFormat("x", "x", func(r io.Reader) (image.Image, error) { // ERROR send "cannot pass a closure that captures limit as static parameter decode: only named functions and function literals that capture nothing may be stored by image.RegisterFormat"
		if limit > 0 {
			return nil, errors.New("limit")
		}
		return decode(r)
	}, config)
}

func pick(n int) func(io.Reader) (image.Config, error) {
	return func(r io.Reader) (image.Config, error) {
		if n > 0 {
			return image.Config{Width: n}, nil
		}
		return image.Config{}, errors.New("x")
	}
}

func owning() {
	cfg := pick(1)
	image.RegisterFormat("y", "y", decode, cfg) // ERROR send "cannot pass cfg (type *func(io.Reader) (image.Config, error)) as static parameter decodeConfig: only named functions and function literals that capture nothing may be stored by image.RegisterFormat"
}

func model(level uint8) color.Model {
	return color.ModelFunc(func(c color.Color) color.Color { // ERROR send "cannot pass a closure that captures level as static parameter f: only named functions and function literals that capture nothing may be stored by color.ModelFunc"
		return color.Gray{Y: level}
	})
}

func main() {
	limited(1)
	owning()
	_ = model(3)
}
