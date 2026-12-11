// A logger whose handler borrows a local bytes.Buffer (M99 T11,
// docs/design/0078-os-net-http-slog-coverage.md decision 6 (a)) cannot
// be kept past the buffer: returned from the function that declares
// the buffer, the logger would write to freed memory.
package main

import (
	"bytes"
	"log/slog"
)

func mk() *slog.Logger {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)) // ERROR lifetime "cannot return a reference to local variable buf"
}

func main() {
	mk().Info("hi")
}
