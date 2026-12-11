package main

// os.Process.WithHandle is out of scope by design (M99 T13,
// docs/design/0078-os-net-http-slog-coverage.md, the member table of
// docs/design/0064-out-of-scope-packages.md): it hands the pidfd to a
// callback as a raw number.

import (
	"fmt"
	"os"
)

func main() {
	p, err := os.FindProcess(os.Getpid())
	if err != nil {
		return
	}
	err = p.WithHandle(func(h uintptr) { fmt.Println(h) }) // ERROR unsupported "os.Process.WithHandle is not provided by GBC by design: it hands the process's pidfd to a callback as a raw number, which GBC's safe code has no system calls to use; use Process.Signal, Kill and Wait (docs/design/0064-out-of-scope-packages.md)"
	fmt.Println(err)
}
