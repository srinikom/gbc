package main

// exec.Cmd's Stdout = &buf borrows buf while the Cmd is used (docs/
// design/0072-translator-corpus-gaps-4.md decision 7l): buf replaced
// before the Cmd's last use is a borrow error.

import (
	"bytes"
	"fmt"
	"os/exec"
)

func main() {
	var buf bytes.Buffer
	cmd := exec.Command("sh", "-c", "echo hi")
	cmd.Stdout = &buf
	buf = bytes.Buffer{} // ERROR borrow "cannot assign to buf because it is borrowed"
	fmt.Println(cmd.Run(), buf.String())
}
