package main

type S struct{ V int }

func (s ref[S]) Get() ref[int] { return &s.V }

func make1() S { return S{1} }

func main() {
	r := make1().Get() // ERROR lifetime "temporary value dropped while borrowed"
	println(*r)
}
