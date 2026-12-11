package main

// net/http.CloseNotifier is out of scope by design (M99 T15,
// docs/design/0078-os-net-http-slog-coverage.md, the member table of
// docs/design/0064-out-of-scope-packages.md): GBC's server does not
// watch the connection while a handler runs; Request.Context is the
// alternative.

import (
	"fmt"
	"net/http"
)

func handler(w http.ResponseWriter, r *http.Request) {
	if cn, ok := w.(http.CloseNotifier); ok { // ERROR unsupported "http.CloseNotifier is not provided by GBC by design: it is deprecated in Go since 1.11"
		<-cn.CloseNotify()
	}
	fmt.Fprint(w, "ok")
}

func main() {
	http.HandleFunc("/", handler)
}
