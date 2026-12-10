// gocompat

// runtime.Caller(0) and runtime.FuncForPC (docs/design/0072-translator-
// corpus-gaps-4.md decision 11, M94 T17): getopt's init computing its
// package name, and the function name, file and line of Caller(0) sites
// in a function, a method, a closure and a second init.
package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

var thisPackage string

func init() {
	pc, _, _, ok := runtime.Caller(0)
	if !ok {
		return
	}
	f := runtime.FuncForPC(pc)
	if f == nil {
		return
	}
	thisPackage = f.Name()
	x := strings.LastIndex(thisPackage, "/")
	if x < 0 {
		x = 0
	}
	y := strings.Index(thisPackage[x:], ".")
	if y < 0 {
		return
	}
	thisPackage = thisPackage[:x+y+1]
}

func where() string {
	pc, file, line, ok := runtime.Caller(0)
	f := runtime.FuncForPC(pc)
	ffile, fline := f.FileLine(pc)
	return fmt.Sprint(f.Name(), " ", filepath.Base(file), ":", line, " ", ok, " ", filepath.Base(ffile), ":", fline)
}

type T struct{}

func (*T) M() string {
	pc, _, line, _ := runtime.Caller(0)
	return fmt.Sprint(runtime.FuncForPC(pc).Name(), " ", line)
}

func (T) V() string {
	pc, _, _, _ := runtime.Caller(0)
	return runtime.FuncForPC(pc).Name()
}

func init() {
	pc, _, _, _ := runtime.Caller(0)
	fmt.Println(runtime.FuncForPC(pc).Name())
}

func main() {
	fmt.Println(thisPackage)
	fmt.Println(where())
	fmt.Println(where() == where())
	fmt.Println((&T{}).M(), T{}.V())
	f := func() string {
		g := func() string {
			pc, _, _, _ := runtime.Caller(0)
			return runtime.FuncForPC(pc).Name()
		}
		pc, _, _, _ := runtime.Caller(0)
		return runtime.FuncForPC(pc).Name() + " " + g()
	}
	fmt.Println(f())
	fmt.Println(runtime.FuncForPC(0) == nil)
}
