package main

// //go:embed (docs/design/0036-files-processes.md decision 3) into a
// string, a []byte (read-only like every GBC global: mutate a clone) and
// embed.FS variables:
// a glob, a directory (hidden and _ files skipped), all: (included),
// several patterns and a quoted one; ReadFile, ReadDir, Open/Read/Stat,
// fs.WalkDir, fs.ReadFile and errors. Data: testdata/run/embed_data/.

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed embed_data/hello.txt
var hello string

//go:embed embed_data/bytes.bin
var raw []byte

//go:embed embed_data/sub/*.hash
var hashes embed.FS

//go:embed embed_data/sub
var sub embed.FS

//go:embed all:embed_data/sub
var subAll embed.FS

//go:embed "embed_data/quoted name.txt"
//go:embed embed_data/hello.txt embed_data/bytes.bin
var several embed.FS

var empty embed.FS

func list(name string, fsys ref[embed.FS]) {
	fmt.Println(name + ":")
	err := fs.WalkDir(fsys, &".", func(p ref[string], d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, _ := d.Info()
		fmt.Println(" ", *p, d.IsDir(), info.Size(), info.Mode())
		return nil
	})
	fmt.Println("  err:", err)
}

func main() {
	fmt.Printf("%q %d\n", hello, len(hello))
	fmt.Println(raw)
	cp := clone(raw) // package-level variables are read-only in GBC
	cp[0] = 'Z'
	fmt.Printf("%q %q\n", string(cp), string(raw))

	list("hashes", &hashes)
	list("sub", &sub)
	list("subAll", &subAll)
	list("several", &several)
	list("empty", &empty)

	b, err := hashes.ReadFile(&"embed_data/sub/a.hash")
	fmt.Printf("%q %v\n", string(b), err)
	_, err = hashes.ReadFile(&"embed_data/sub/c.txt")
	fmt.Println(err)
	_, err = hashes.ReadFile(&"embed_data/sub")
	fmt.Println(err)
	_, err = hashes.ReadFile(&"/embed_data/sub/a.hash")
	fmt.Println(err)

	es, err := sub.ReadDir(&"embed_data/sub")
	for i := range es {
		fmt.Println(" ", fs.FormatDirEntry(&es[i]))
	}
	_, err = sub.ReadDir(&"embed_data/sub/c.txt")
	fmt.Println(err)

	f, err := several.Open(&"embed_data/quoted name.txt")
	buf := make([]byte, 4)
	for {
		n, err := f.Read(mut(buf[:]))
		fmt.Printf("%q ", string(buf[:n]))
		if err != nil {
			fmt.Println(err)
			break
		}
	}
	info, _ := f.Stat()
	fmt.Println(info.Name(), info.Size(), info.IsDir(), info.ModTime().IsZero())
	f.Close()

	var fsys fs.FS = new(clone(several))
	data, err := fs.ReadFile(&fsys, &"embed_data/hello.txt")
	fmt.Printf("%q %v\n", string(data), err)
	d, err := several.Open(&"embed_data")
	_, err = d.Read(mut(buf[:]))
	fmt.Println(err)
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"embed"
//		"fmt"
//		"io/fs"
//	)
//
//	//go:embed embed_data/hello.txt
//	var hello string
//
//	//go:embed embed_data/bytes.bin
//	var raw []byte
//
//	//go:embed embed_data/sub/*.hash
//	var hashes embed.FS
//
//	//go:embed embed_data/sub
//	var sub embed.FS
//
//	//go:embed all:embed_data/sub
//	var subAll embed.FS
//
//	//go:embed "embed_data/quoted name.txt"
//	//go:embed embed_data/hello.txt embed_data/bytes.bin
//	var several embed.FS
//
//	var empty embed.FS
//
//	func list(name string, fsys embed.FS) {
//		fmt.Println(name + ":")
//		err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
//			if err != nil {
//				return err
//			}
//			info, _ := d.Info()
//			fmt.Println(" ", p, d.IsDir(), info.Size(), info.Mode())
//			return nil
//		})
//		fmt.Println("  err:", err)
//	}
//
//	func main() {
//		fmt.Printf("%q %d\n", hello, len(hello))
//		fmt.Println(raw)
//		cp := append([]byte(nil), raw...) // package-level variables are read-only in GBC
//		cp[0] = 'Z'
//		fmt.Printf("%q %q\n", string(cp), string(raw))
//
//		list("hashes", hashes)
//		list("sub", sub)
//		list("subAll", subAll)
//		list("several", several)
//		list("empty", empty)
//
//		b, err := hashes.ReadFile("embed_data/sub/a.hash")
//		fmt.Printf("%q %v\n", string(b), err)
//		_, err = hashes.ReadFile("embed_data/sub/c.txt")
//		fmt.Println(err)
//		_, err = hashes.ReadFile("embed_data/sub")
//		fmt.Println(err)
//		_, err = hashes.ReadFile("/embed_data/sub/a.hash")
//		fmt.Println(err)
//
//		es, err := sub.ReadDir("embed_data/sub")
//		for i := range es {
//			fmt.Println(" ", fs.FormatDirEntry(es[i]))
//		}
//		_, err = sub.ReadDir("embed_data/sub/c.txt")
//		fmt.Println(err)
//
//		f, err := several.Open("embed_data/quoted name.txt")
//		buf := make([]byte, 4)
//		for {
//			n, err := f.Read(buf)
//			fmt.Printf("%q ", string(buf[:n]))
//			if err != nil {
//				fmt.Println(err)
//				break
//			}
//		}
//		info, _ := f.Stat()
//		fmt.Println(info.Name(), info.Size(), info.IsDir(), info.ModTime().IsZero())
//		f.Close()
//
//		var fsys fs.FS = several
//		data, err := fs.ReadFile(fsys, "embed_data/hello.txt")
//		fmt.Printf("%q %v\n", string(data), err)
//		d, err := several.Open("embed_data")
//		_, err = d.Read(buf)
//		fmt.Println(err)
//	}
