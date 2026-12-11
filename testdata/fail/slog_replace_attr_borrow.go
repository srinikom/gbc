// HandlerOptions.ReplaceAttr is an owning closure that the handlers keep
// and call from every goroutine that logs (M99 T12,
// docs/design/0078-os-net-http-slog-coverage.md decision 8): a literal
// that captures a borrowed local (here the caller's prefix) could run
// after the prefix is gone.
package main

import (
	"log/slog"
	"os"
)

func newLogger(prefix *string) *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		a.Key = *prefix + a.Key // ERROR lifetime "owning closure cannot capture prefix (type ref[string]): the closure may outlive the borrowed data"
		return a
	}}))
}

func main() {
	p := "app."
	newLogger(&p).Info("hi", "k", 1)
}
