// The default logger is a package-level variable (M99 T12,
// docs/design/0078-os-net-http-slog-coverage.md decision 8), so
// slog.SetDefault cannot be given a logger whose handler borrows a local
// bytes.Buffer: the default logger would write to the buffer after it
// is destroyed (log.Print and slog.Info from anywhere, later).
package main

import (
	"bytes"
	"fmt"
	"log/slog"
)

func main() {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	slog.SetDefault(logger) // ERROR lifetime "cannot pass a value that borrows buf to slog.SetDefault: a package-level logger cannot hold a borrow"
	slog.Info("x")
	fmt.Print(buf.String())
}
