// A text or JSON handler over a local bytes.Buffer the program keeps
// using is a borrowing handler (M99 T11,
// docs/design/0078-os-net-http-slog-coverage.md decision 6 (a): gbc
// translate writes slog.NewBorrowingTextHandler), which is not a
// slog.Handler value: an interface value owns what it holds and may be
// sent to another goroutine. Give the handler os.Stdout, a file or an
// owned writer instead.
package main

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
)

func main() {
	var buf bytes.Buffer
	var h slog.Handler = slog.NewTextHandler(&buf, nil) // ERROR type "slog.BorrowingHandler[a] does not implement slog.Handler"
	slog.New(h).Info("hi")
	m := slog.NewMultiHandler(slog.NewJSONHandler(os.Stdout, nil), slog.NewJSONHandler(&buf, nil)) // ERROR type "slog.BorrowingHandler[a] does not implement slog.Handler"
	slog.New(m).Info("hi")
	fmt.Print(buf.String())
}
