package lib

import "fmt"

// common is unexported; its exported fields and methods are promoted to
// the exported types that embed it, as in Go's testing.T and testing.B.
type common struct {
	Count int
	name  string
	logs  []string
}

func (c mut[common]) Log(s ref[string]) {
	c.logs = append(c.logs, clone(*s))
	c.Count++
}

func (c ref[common]) Name() string { return clone(c.name) }

func (c ref[common]) Logs() string { return fmt.Sprint(c.logs) }

type T struct {
	common
	Sub int
}

type B struct {
	common
	N int
}

func NewT(name string) T { return T{common: common{name: name}} }

func NewB(name string, n int) B { return B{common: common{name: name}, N: n} }

// Logger is satisfied by T and B through the promoted methods.
type Logger interface {
	Log(mut, s ref[string])
	Name() string
}
