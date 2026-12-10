// gocompat

// Elements of an array range value passed to one call, one moved (a
// copy) and one lent (maintenance fix of 2026-12-10): GBC reports the
// move of c[0] twice, and the repair cloned the lent c[1] for the
// second report, which then failed to translate.
package main

import (
	"fmt"
	"net"
	"strings"
)

type list struct{ names []string }

// keep stores its first argument and only reads its second.
func (l *list) keep(name string, label string) int {
	l.names = append(l.names, name)
	return len(label)
}

func main() {
	for _, c := range [][2]string{{"udp", "127.0.0.1:5"}, {"udp4", "[::1]:80"}, {"udp", "[fe80::1%lo]:9"}} {
		a, err := net.ResolveUDPAddr(c[0], c[1])
		fmt.Println(a, err)
	}
	var l list
	for _, c := range [][2]string{{"a", "bb"}, {"ccc", "d"}} {
		fmt.Println(l.keep(c[0], c[1]), strings.ToUpper(c[1]))
	}
	fmt.Println(l.names)
}
