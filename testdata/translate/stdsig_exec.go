// Calls into os/exec, os/signal and syscall get GBC's parameter modes
// (borrowed strings and slices) like the other standard-library
// packages (M53 T6): before, these packages were missing from the
// translator's signature table and a Go string argument was rejected.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

func main() {
	_, err := exec.LookPath("sh")
	fmt.Println(err == nil)
	err = syscall.Exec("/nonexistent/prog", []string{"prog"}, os.Environ())
	fmt.Println(err != nil)
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGUSR1)
	signal.Stop(c)
	fmt.Println("done")
}
