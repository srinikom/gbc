//go:build gbc

package main

// Handlers in GBC syntax (M34, docs/design/0050-networking.md decisions
// 5 and 8): the borrow checker, not only the translator, keeps the
// borrowed writer inside the call (http_request_gbc.go: the request).
// (Go input is rejected
// earlier, with a ServeHTTP that writes its receiver:
// testdata/translate/fail/http_handler.go.)

import (
	"fmt"
	"net/http"
)

func later(w mut[http.ResponseWriter], r mut[http.Request]) {
	go func() {
		fmt.Fprintln(w, "late") // ERROR lifetime "owning closure cannot capture w"
	}()
}

func main() {
	http.HandleFunc(&"/later", later)
}
