// args: one two
// stderr: written to stderr: 42
package main

// os (docs/design/0015-stdlib-io.md): files own their descriptors and are
// closed when destroyed — on normal return, early return, error paths
// and panic unwinding — unless Close closed them first. The fixture runs
// with the leak check, which also fails if a descriptor stays open.

import (
	"errors"
	"fmt"
	"io"
	"os"
)

type Note struct{ text string }

func (n mut[Note]) Drop() { fmt.Println("drop note", n.text) }

// early returns: f is closed on every path
func firstLine(name ref[string]) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	var buf [64]byte
	n, err := f.Read(mut(buf[:]))
	if err != nil {
		return "", err // f closed here
	}
	for i := 0; i < n; i++ {
		if buf[i] == '\n' {
			return string(buf[:i]), nil // and here
		}
	}
	return string(buf[:n]), nil
}

// a panic while the file is open: unwinding closes it
func readAndPanic(name ref[string]) {
	f, err := os.Open(name)
	if err != nil {
		return
	}
	n := Note{text: "in readAndPanic"}
	var buf [4]byte
	f.Read(mut(buf[:]))
	_ = n
	panic("boom after reading " + string(buf[:]))
}

func safely(name ref[string]) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	readAndPanic(name)
}

// files move like any owned value
func keep(f *os.File) *os.File { return f }

func main() {
	fmt.Println(len(os.Args), os.Args[1:])
	name := "data.txt"
	data := []byte("first line\nsecond line\n")
	if err := os.WriteFile(&name, data[:], 0o644); err != nil {
		fmt.Println("write failed:", err)
		return
	}
	line, err := firstLine(&name)
	fmt.Printf("%q %v\n", line, err)
	_, err = firstLine(&"missing.txt")
	fmt.Println(err)
	fmt.Println(os.IsNotExist(&err), errors.Is(&err, &os.ErrNotExist), errors.Is(&err, &os.ErrExist), os.IsExist(&err))

	// O_EXCL on an existing file
	_, err = os.OpenFile(&name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	fmt.Println(err, os.IsExist(&err))

	// appending, then reading everything
	f, err := os.OpenFile(&name, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return
	}
	n, err := f.WriteString(&"third line\n")
	fmt.Println(n, err, f.Name())
	fmt.Fprintf(&f, "%s %d\n", "line", 4)
	fmt.Println(f.Close())
	fmt.Println(f.Close())           // second Close: ErrClosed
	_, err = f.Write(data[:1])       // use after Close is an error, not UB
	fmt.Println(err, errors.Is(&err, &os.ErrClosed))

	g, err := os.Open(&name)
	if err != nil {
		return
	}
	h := keep(g) // moved: closed once, when h is destroyed
	all, err := io.ReadAll(&h)
	fmt.Printf("%q %v\n", string(all), err)
	var buf [8]byte
	n, err = h.Read(mut(buf[:]))
	fmt.Println(n, err, err == io.EOF)

	safely(&name)

	// os.Stdout writes stay ordered with fmt output
	fmt.Print("A ")
	os.Stdout.WriteString(&"B ")
	fmt.Println("C")
	fmt.Fprintln(&os.Stderr, "written to stderr:", 42)

	fmt.Println(os.Remove(&name))
	err = os.Remove(&name)
	fmt.Println(err, os.IsNotExist(&err))
	_, ok := os.LookupEnv(&"GBC_SURELY_NOT_SET")
	fmt.Printf("%q %v\n", os.Getenv(&"GBC_SURELY_NOT_SET"), ok)

	b, err := os.ReadFile(&"no/such/dir/file")
	fmt.Println(len(b), err)
}
