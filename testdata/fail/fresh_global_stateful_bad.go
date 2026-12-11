package main

// docs/design/0074-globals-written-after-start.md decision 5 (a): a
// stateful library value is not a stateless singleton: copying it
// stays "cannot move out of package-level variable".

import (
	"fmt"
	"net/http"
)

var mux = http.DefaultServeMux // ERROR move "cannot move out of package-level variable http.DefaultServeMux"

func main() {
	c := http.DefaultClient // ERROR move "cannot move out of package-level variable http.DefaultClient"
	fmt.Println(mux != nil, c != nil)
}
