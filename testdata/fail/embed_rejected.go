package main

// //go:embed placements and patterns Go rejects (docs/design/0036-files-
// processes.md decision 3), with Go's messages. Data:
// testdata/fail/embed_data/.

import "embed"

//go:embed embed_data/a.txt
var withInit string = "x" // ERROR translate "go:embed cannot apply to var with initializer"

//go:embed embed_data/a.txt
var two, vars string // ERROR translate "go:embed cannot apply to multiple vars"

//go:embed embed_data/a.txt
var wrongType int // ERROR translate "go:embed cannot apply to var of type int"

//go:embed ../secret
var parent string // ERROR translate "pattern ../secret: invalid pattern syntax"

//go:embed /etc/passwd
var rooted string // ERROR translate "pattern /etc/passwd: invalid pattern syntax"

//go:embed embed_data/./a.txt
var dotElem string // ERROR translate "pattern embed_data/./a.txt: invalid pattern syntax"

//go:embed embed_data/[
var badGlob string // ERROR translate "pattern embed_data/[: invalid pattern syntax"

//go:embed embed_data/nothing*
var noMatch embed.FS // ERROR translate "pattern embed_data/nothing*: no matching files found"

//go:embed embed_data/onlyhidden
var hiddenOnly embed.FS // ERROR translate "pattern embed_data/onlyhidden: cannot embed directory embed_data/onlyhidden: contains no embeddable files"

//go:embed embed_data/*.txt
var manyForString string // ERROR translate "invalid go:embed: multiple files for type string"

//go:embed embed_data
var dirForBytes []byte // ERROR translate "invalid go:embed: multiple files for type []byte"

//go:embed "embed_data/a.txt
var badQuote string // ERROR translate "invalid quoted string in //go:embed"

//go:embed
var noPattern string // ERROR translate "usage: //go:embed pattern..."

//go:embed embed_data/a.txt // ERROR translate "misplaced go:embed directive"
func f() {
	//go:embed embed_data/a.txt
	var local string // ERROR translate "go:embed cannot apply to var inside func"
	_ = local
}

//go:embed embed_data/a.txt // ERROR translate "misplaced go:embed directive"
const c = 1

var ok embed.FS

func main() {
	f()
}
