//go:build gbc

package flag

// valueType lists the types a flag can hold.
type valueType interface {
	~string | ~int | ~int64 | ~uint | ~uint64 | ~bool | ~float64
}

// A Ptr is a handle to a flag's value (docs/design/0037-utility-packages.md,
// amendment, decision 4): Go's flag.String returns a *string the flag
// set writes when it parses; GBC's returns a Ptr[string] that the flag
// set and the program share (arc[mutex[T]]). The translator lowers Go's
// *p to p.Get() and *p = v to p.Set(v).
type Ptr[T valueType] struct {
	v arc[mutex[T]]
}

// NewPtr returns a handle to a new variable holding v (the translator
// declares a variable bound by flag.StringVar(&v, ...) and the other
// XxxVar functions with it).
func NewPtr[T valueType](v T) Ptr[T] { return Ptr[T]{arc(mutex(v))} }

// Get returns the flag's value.
func (p ref[Ptr[T]]) Get() T {
	g := p.v.Lock()
	return clone(*g)
}

// Set sets the flag's value.
func (p ref[Ptr[T]]) Set(v T) {
	g := p.v.Lock()
	*g = v
}

// Share returns another handle to the same value.
func (p ref[Ptr[T]]) Share() Ptr[T] { return Ptr[T]{clone(p.v)} }
