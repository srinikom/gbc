//go:build gbc

package main

// Init-only registries (docs/design/0059-package-init-order.md decision
// 4), rule F: a registration function uses its registry only in
// registration statements, len and comma-ok membership (no borrow of the
// registry survives a statement during initialization); the directive
// applies to maps and slices. (Rules W and R: registry_gbc.go.)

//gbc:registry
var f1 []string

func regF1(s string) {
	p := &f1 // ERROR mutability "registry f1 can be used by its registration function regF1 only as"
	f1 = append(f1, s)
	_ = p
}

//gbc:registry
var f2 []string

func regF2(s string) {
	f2 = append(f2, f2[0]) // ERROR mutability "registry f2 can be used by its registration function regF2 only as"
}

//gbc:registry
var f4 int // ERROR type "//gbc:registry applies to a package-level map or slice variable; f4 has type int"

func init() {
	regF1("a")
	regF2("b")
}

func main() {
	println(len(f1), len(f2), f4)
}
