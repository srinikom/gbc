// gocompat
// bytes (docs/design/0037-utility-packages.md, M41 T1); verified against
// Go by TestStdDifferentialBytes. A Buffer is a writer for fmt.Fprintf
// and io.Copy and a reader for io.ReadAll and io.Copy; a Buffer and a
// Reader passed by pointer to functions.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
)

func fill(b *bytes.Buffer, n int) {
	for i := 0; i < n; i++ {
		fmt.Fprintf(b, "line %d\n", i)
	}
}

func drain(r io.Reader) int {
	data, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	return len(data)
}

func main() {
	var buf bytes.Buffer
	fill(&buf, 3)
	buf.WriteString("tail")
	buf.WriteByte('!')
	buf.WriteRune('é')
	fmt.Print(buf.String())
	fmt.Println()
	line, err := buf.ReadString('\n')
	fmt.Printf("%q %v %d\n", line, err, buf.Len())
	fmt.Println(drain(&buf), buf.Len())

	in := bytes.NewBufferString("copy me\n")
	n, err := io.Copy(os.Stdout, in)
	fmt.Println(n, err)

	var out bytes.Buffer
	r := bytes.NewReader([]byte("from a reader"))
	n, err = io.Copy(&out, r)
	fmt.Println(n, err, out.String(), r.Len())

	words := bytes.Fields([]byte("  split  these\twords "))
	fmt.Printf("%q %s\n", words, bytes.Join(words, []byte("+")))
	fmt.Println(bytes.Contains([]byte("seafood"), []byte("foo")), bytes.Index([]byte("chicken"), []byte("ken")), bytes.EqualFold([]byte("Go"), []byte("GO")))
	fmt.Printf("%s %s\n", bytes.ToUpper([]byte("gbc")), bytes.ReplaceAll([]byte("oink oink"), []byte("k"), []byte("ky")))
}
