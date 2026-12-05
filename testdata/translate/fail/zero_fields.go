package main

// Borrowing structs whose fields have no empty value (M68 T1,
// docs/design/0052-owning-struct-fields.md decisions 1, 2): only a
// read-only slice field may be left unset (the empty view); a written
// slice field and a pointer field must be set, by the literal or by the
// field assignments right after var s S.

import "fmt"

type Config struct{ limit int }

// A slice field written through: no empty mutable view.
type Out struct {
	buf []byte
	n   int
}

func (o *Out) put(b byte) {
	o.buf[o.n] = b
	o.n++
}

// A pointer field: never nil in GBC.
type Cur struct {
	cfg *Config
	src []byte
}

func (c *Cur) limit() int { return c.cfg.limit }

// Used before its pointer field is set.
type Early struct{ cfg *Config }

func (e *Early) limit() int { return e.cfg.limit }

// A field assignment that reads the variable.
type Self struct {
	cfg *Config
	n   int
}

// Declared with another variable.
type Two struct{ cfg *Config }

func main() {
	data := make([]byte, 4)
	cfg := Config{limit: 3}

	o := Out{buf: data[:]}
	o.put(1)
	p := Out{n: 1} // CANNOT "Out literal leaves buf unset; a borrowing field must refer to something (it is written through, and only a read-only slice field can be left empty)"
	fmt.Println(o.n, p.n)

	c := Cur{src: data[1:]} // CANNOT "Cur literal leaves cfg unset; a borrowing field must refer to something (a pointer field has no empty value)"
	fmt.Println(len(c.src))
	d := Cur{cfg: &cfg}
	fmt.Println(d.limit(), len(d.src))

	var e Early // CANNOT "Early has no zero value (var e): set e.cfg in the statements right after the declaration, before any other use of e (a pointer field has no empty value)"
	fmt.Println("before")
	e.cfg = &cfg
	fmt.Println(e.limit())

	cfgs := []Config{{limit: 1}, {limit: 2}}
	var s Self // CANNOT "Self has no zero value (var s): set s.cfg"
	s.n = 1
	s.cfg = &cfgs[s.n]
	fmt.Println(s.n, s.cfg.limit)

	var t, u Two // CANNOT "Two has a zero value here (var t)" // CANNOT "Two has a zero value here (var u)"
	t.cfg = &cfg
	u.cfg = &cfg
	fmt.Println(t.cfg.limit, u.cfg.limit)
}
