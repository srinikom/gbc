// gocompat

// A nil pointer passed to a parameter the callee never uses (maintenance
// fix of 2026-12-11): GBC lent the pointee (&*t), so passing a nil
// *template.Template, or a nil box of a struct of the program, panicked
// at the call although Go never dereferences it there. Such a parameter
// of a function called by name is nil-able (ref[T, nil]) and the box is
// lent (&t), nil when t is. A method's unused parameter keeps its form,
// so the method still implements the interface (Do below).
package main

import (
	"fmt"
	"text/template"
)

type Config struct{ Name string }

func describe(t *template.Template) string {
	if t == nil {
		return "nil template"
	}
	return "template " + t.Name()
}

func ignore(t *template.Template, s string) string { return s }

func ignoreConfig(c *Config, n int) int { return n * 2 }

type Doer interface{ Do(c *Config, n int) int }

type impl struct{}

func (impl) Do(c *Config, n int) int { return n + 1 }

func main() {
	t, err := template.New("x").Parse("{{")
	fmt.Println(err != nil, describe(t), ignore(t, "ok"))
	u := template.Must(template.New("y").Parse("hi"))
	fmt.Println(describe(u), ignore(u, "ok2"))
	var c *Config
	fmt.Println(ignoreConfig(c, 21))
	c = &Config{Name: "set"}
	fmt.Println(ignoreConfig(c, 4), c.Name)
	var d Doer = impl{}
	fmt.Println(d.Do(c, 1))
}
