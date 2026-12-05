package main

// Named lifetimes (M55, docs/design/0049-per-field-lifetimes.md
// decision 7): a Request borrows its configuration (a pointer) for
// lifetime c and its body (a slice) for lifetime b. Config returns data
// of c only, so the body buffer can be rewritten while the
// configuration read from the request is still used.

import "fmt"

type Config struct {
	Name  string
	Limit int
}

//gbc:borrows c b
type Request struct {
	cfg  *Config //gbc:lifetime c
	body []byte  //gbc:lifetime b
	seen int
}

func NewRequest(cfg *Config, body []byte) *Request {
	return &Request{cfg: cfg, body: body}
}

func (r *Request) Config() *Config { return r.cfg }

func (r *Request) Body() []byte { return r.body[:] }

func (r *Request) Next(body []byte) {
	r.body = body
	r.seen++
}

func main() {
	cfg := Config{Name: "api", Limit: 2}
	first := []byte("hello")
	second := []byte("world")
	r := NewRequest(&cfg, first)
	c := r.Config()
	fmt.Println(c.Name, string(r.Body()), r.seen)
	r.Next(second)
	fmt.Println(c.Name, string(r.Body()), r.seen)
	first[0] = 'H' // the request is no longer used; c borrows only cfg
	second[0] = 'W'
	fmt.Println(c.Name, c.Limit, string(first), string(second))
}
