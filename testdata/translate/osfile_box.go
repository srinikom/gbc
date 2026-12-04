// A Go *os.File (and *time.Timer, *exec.Cmd) stays a box in GBC, as
// GBC's library hands them out (os.Open returns *File): a function
// taking and returning one moves the box (M53 T6). Before, the
// translator turned the parameter type into the value os.File.
package main

import (
	"fmt"
	"os"
	"time"
)

// keep moves the file through a function.
func keep(f *os.File) *os.File { return f }

// name reads through the box.
func name(f *os.File) string { return f.Name() }

func stop(t *time.Timer) bool { return t.Stop() }

func main() {
	f, err := os.Create("box.txt")
	if err != nil {
		fmt.Println(err)
		return
	}
	g := keep(f)
	fmt.Fprintln(g, "hello")
	fmt.Println(name(g))
	g.Close()
	b, _ := os.ReadFile("box.txt")
	fmt.Print(string(b))
	fmt.Println(stop(time.NewTimer(time.Hour)))
}
