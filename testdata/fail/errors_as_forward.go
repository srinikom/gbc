package main

// errors.As forwarders (docs/design/0072-translator-corpus-gaps-4.md
// decision 10 (A)): a function whose interface{} target is also used
// otherwise (printed, stored) is not a forwarder and keeps the error,
// with the //gbc:unsupported suggestion.

import (
	"errors"
	"fmt"
	"io/fs"
)

type holder struct{ t interface{} }

func AsLogged(err error, target interface{}) bool {
	fmt.Printf("%T\n", target)
	return errors.As(err, target) // ERROR translate "errors.As with a target of interface type interface{} is not supported"
}

func AsKept(err error, target interface{}) bool {
	h := &holder{t: target}
	_ = h
	return errors.As(err, target) // ERROR translate "add //gbc:unsupported \"uses errors.As with an interface target\" above line 21"
}

func main() {
	var pe *fs.PathError
	err := errors.New("x")
	fmt.Println(AsLogged(err, &pe), AsKept(err, &pe)) // ERROR translate "pe may be nil here"
}
