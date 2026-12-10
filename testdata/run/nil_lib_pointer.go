// gocompat

// A nil pointer to a library type stays nil (maintenance fix of
// 2026-12-10): var z *net.UDPAddr used through its methods printed ":0"
// where Go prints "<nil>". The address types whose methods accept a nil
// receiver stay boxes, so nil comparisons and nil-receiver methods
// behave as Go's; a library pointer assigned on every path before use
// keeps its value form.
package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
)

func describe(a net.Addr) string {
	if a == nil {
		return "no address"
	}
	return a.Network() + " " + a.String()
}

func main() {
	var z *net.UDPAddr
	fmt.Println(z.String(), z == nil, z.Network(), z.AddrPort())
	var n *net.IPNet
	fmt.Println(n.String(), n == nil, n.Network())
	var u *net.UnixAddr
	var i *net.IPAddr
	var t *net.TCPAddr
	fmt.Println(u.String(), i.String(), i.Network(), t.String(), t.Network(), u == nil, t == nil)

	a, err := net.ResolveUDPAddr("udp", "127.0.0.1:53")
	fmt.Println(a, err)
	z = a
	fmt.Println(z.String(), z == nil, describe(z))
	z = nil
	fmt.Println(z == nil, z)
	_, n, err = net.ParseCIDR("10.1.0.0/16")
	fmt.Println(n, n == nil, err)
	fmt.Println(describe(n))
	t, _ = net.ResolveTCPAddr("tcp", "[::1]:80")
	fmt.Println(t, t == nil)

	var w *bufio.Writer
	if len(os.Args) > 5 {
		w = bufio.NewWriter(os.Stderr)
	} else {
		w = bufio.NewWriter(os.Stdout)
	}
	fmt.Fprintln(w, "buffered")
	w.Flush()

	var l *log.Logger
	switch len(os.Args) {
	case 0:
		panic("no arguments")
	default:
		l = log.New(os.Stdout, "log: ", 0)
	}
	l.Println("assigned in every clause")
}
