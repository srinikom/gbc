//go:build gbc

package main

// slog.SetDefault keeps its logger's handler in a package-level variable
// (//gbc:static, M99 T12): a logger that borrows a local buffer is
// rejected where the checker sees the borrow, directly or through a
// derived logger. A logger received as a parameter is accepted (what it
// borrows is the caller's, unknown here); SetDefault panics on a
// borrowing one at run time, so nothing is stored that could dangle.

import (
	"bytes"
	"log/slog"
	"os"
)

func fromParam(l ref[slog.Logger]) {
	slog.SetDefault(l)
}

func main() {
	var buf bytes.Buffer
	bl := slog.NewBorrowing(slog.NewBorrowingTextHandler(&buf, nil))
	slog.SetDefault(&bl) // ERROR lifetime "cannot pass a value that borrows buf to slog.SetDefault: a package-level logger cannot hold a borrow"
	d := bl.With([]any{"k", 1})
	slog.SetDefault(&d) // ERROR lifetime "cannot pass a value that borrows buf to slog.SetDefault"

	ol := slog.New(slog.NewTextHandler(os.CopyStdFile(&*os.Stdout), nil))
	slog.SetDefault(&ol)
	w := ol.With([]any{"k", 2})
	fromParam(&w)
	_ = buf.Len()
}
