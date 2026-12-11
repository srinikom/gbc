//go:build gbc

package tmpltree

// Escaper is the set's escaping functions (html/template's
// _html_template_* functions, 0080 decision 7): text/template's executor
// calls a function it does not provide through the set's Escaper, if
// any, with the call's arguments one at a time (each borrowed for the
// call: the executor's values live in the data). text/template sets no
// Escaper.
type Escaper interface {
	// Escapes reports whether name is one of the escaper's functions.
	Escapes(name ref[string]) bool
	// Escape passes argument i (of n, n > 0) of a call of function
	// name; st is the call's state, zero before the first argument;
	// after the last argument st.Out is the call's result, or st.Err
	// its error.
	Escape(name ref[string], arg ref[any], i, n int, st mut[EscapeState])
}

// EscapeState is the state of one escaper call: the result, an error
// text, and scratch space the escaper keeps between arguments.
type EscapeState struct {
	Out  string
	Err  string
	Last bool // scratch: the previous argument's kind (Go's fmt.Sprint spacing)
	N    int  // scratch: the operands formatted so far
}
