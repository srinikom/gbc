// gocompat

// A named slice type is assignable to its unnamed underlying type and
// back (Go's assignability of identical underlying types when one side
// is unnamed), for user and library types alike: returned, assigned,
// passed, stored in fields, maps and slices, sent on channels. The last
// form is google/uuid's getHardwareInterface (node_net.go:29): a cached
// net.Interface's HardwareAddr returned as a []byte; the cache keeps its
// address, so GBC copies it (//gbc:clone) where Go shares it.
package main

import (
	"fmt"
	"net"
)

type HW []byte

type S struct{ H HW }

type T struct{ B []byte }

func toBytes(h HW) []byte { return h }

func toHW(b []byte) HW { return b }

func pair(h net.HardwareAddr) (string, []byte) { return "x", h }

func take(b []byte) int { return len(b) }

func get(s S) []byte {
	//gbc:clone
	return s.H
}

func lookup(cache []net.Interface, name string) (string, []byte) {
	for _, ifs := range cache {
		if len(ifs.HardwareAddr) >= 6 && (name == "" || name == ifs.Name) {
			//gbc:clone
			return ifs.Name, ifs.HardwareAddr
		}
	}
	return "", nil
}

func main() {
	var c []byte = toBytes(HW{1})
	var d HW = toHW(c)
	var e []byte = d
	fmt.Println(e, get(S{H: HW{2, 3}}))

	hw := net.HardwareAddr{1, 2, 3}
	t := T{B: hw}
	n, b := pair(net.HardwareAddr{4})
	m := map[string][]byte{}
	m["a"] = net.HardwareAddr{5}
	var s [][]byte
	s = append(s, net.HardwareAddr{6})
	ch := make(chan []byte, 1)
	ch <- net.HardwareAddr{7}
	var ip []byte = net.IP{1, 2, 3, 4}
	fmt.Println(t.B, n, b, m, s, <-ch, take(net.HardwareAddr{8}), ip)

	cache := []net.Interface{
		{Name: "lo"},
		{Name: "eth0", HardwareAddr: net.HardwareAddr{0, 1, 2, 3, 4, 5}},
	}
	name, addr := lookup(cache, "")
	fmt.Println(name, addr, cache[1].HardwareAddr)
	name, addr = lookup(cache, "lo")
	fmt.Println(name, addr == nil)
}
