//go:build !gbc

package flag

// Go stand-in for ptr_gbc.go, which GBC compiles instead: it only lets
// go vet check the package (and gives the translator the signatures).
// Its field stands for GBC's owned handle.

// valueType lists the types a flag can hold (time.Duration is an int64).
type valueType interface {
	~string | ~int | ~int64 | ~uint | ~uint64 | ~bool | ~float64
}

type Ptr[T valueType] struct {
	h string
}

//gbc:param v=own
func NewPtr[T valueType](v T) Ptr[T] { panic("flag: NewPtr is implemented in ptr_gbc.go") }

func (p *Ptr[T]) Get() T { panic("flag: Get is implemented in ptr_gbc.go") }

//gbc:param v=own
func (p *Ptr[T]) Set(v T) { panic("flag: Set is implemented in ptr_gbc.go") }

func (p *Ptr[T]) Share() Ptr[T] { panic("flag: Share is implemented in ptr_gbc.go") }
