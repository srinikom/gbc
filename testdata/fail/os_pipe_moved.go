// An os.Pipe end owns its descriptor (docs/design/0078-os-net-http-
// slog-coverage.md decision 4): once it moves into a goroutine it is
// gone from the caller.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	r, w, err := os.Pipe()
	if err != nil {
		fmt.Println(err)
		return
	}
	go func(w *os.File) {
		w.WriteString("hello")
		w.Close()
	}(w)
	w.WriteString("again") // ERROR move "w is used after it was moved"
	data, _ := io.ReadAll(r)
	fmt.Println(string(data))

	r2, w2, _ := os.Pipe()
	go func() {
		io.ReadAll(r2)
	}()
	r2.Close() // ERROR move "r2 is used after it was moved"
	w2.Close()
}
