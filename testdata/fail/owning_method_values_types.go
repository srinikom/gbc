package main

// Owning method values (M57, docs/design/0044-consuming-receivers.md
// decisions 4-5), checked with the types: a method value of a consuming
// method (//gbc:recv own) is rejected (each call would consume the
// receiver), and go v.M() of a pointer receiver still borrows v (Go
// shares it with the goroutine).

import "fmt"

type Log struct{ lines []string }

func (l *Log) Write(s string) { l.lines = append(l.lines, s) }

type Doc struct{ Body []string }

//gbc:recv own
func (d Doc) Words() int { return len(d.Body) }

func consuming() {
	d := Doc{Body: []string{"a"}}
	w := d.Words // ERROR type "is taken by value (//gbc:recv own): every call of a method value would consume it; call the method directly"
	fmt.Println(w())
}

func pointerGo(done chan bool) {
	lg := Log{}
	go lg.Write("x") // ERROR lifetime "go statement: method Write borrows its receiver lg"
	done <- true
}

func main() {}
