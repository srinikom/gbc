package driver_test

import (
	"encoding/hex"
	"fmt"
	"net/netip"
	"strings"
	"testing"
)

// FuzzNetip: net/netip parses arbitrary strings as an address, an
// address and port and a prefix to Go's values and errors (M75 T1).
// Run with go test ./internal/driver -run '^$' -fuzz FuzzNetip.
func FuzzNetip(f *testing.F) {
	for _, s := range []string{"1.2.3.4", "::1", "fe80::1%eth0", "[::1]:80", "1.2.3.4:5", "10.0.0.0/8", "::ffff:1.2.3.4/120", "1:2:3:4:5:6:1.2.3.4", ""} {
		f.Add(s)
	}
	c := startCoproc(f, "netip", netipFuzzProg)
	f.Fuzz(func(t *testing.T, s string) {
		if strings.ContainsAny(s, "\n") {
			return
		}
		got := c.ask(t, hex.EncodeToString([]byte(s)))
		if want := netipAnswer(s); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", s, got, want)
		}
	})
}

// netipAnswer is the fuzz program's answer, computed by Go (the same
// code as answer in netipFuzzProg).
func netipAnswer(s string) string {
	out := ""
	if a, err := netip.ParseAddr(s); err != nil {
		out += fmt.Sprintln("addr error", err)
	} else {
		b, _ := a.MarshalBinary()
		out += fmt.Sprintln("addr", a, a.StringExpanded(), a.Zone(), a.Is4In6(), a.Next(), a.Prev(), b)
	}
	if ap, err := netip.ParseAddrPort(s); err != nil {
		out += fmt.Sprintln("addrport error", err)
	} else {
		out += fmt.Sprintln("addrport", ap, ap.Port())
	}
	if p, err := netip.ParsePrefix(s); err != nil {
		out += fmt.Sprintln("prefix error", err)
	} else {
		out += fmt.Sprintln("prefix", p, p.Masked(), p.IsSingleIP())
	}
	return out
}

const netipFuzzProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
)

func answer(s string) string {
	out := ""
	if a, err := netip.ParseAddr(s); err != nil {
		out += fmt.Sprintln("addr error", err)
	} else {
		b, _ := a.MarshalBinary()
		out += fmt.Sprintln("addr", a, a.StringExpanded(), a.Zone(), a.Is4In6(), a.Next(), a.Prev(), b)
	}
	if ap, err := netip.ParseAddrPort(s); err != nil {
		out += fmt.Sprintln("addrport error", err)
	} else {
		out += fmt.Sprintln("addrport", ap, ap.Port())
	}
	if p, err := netip.ParsePrefix(s); err != nil {
		out += fmt.Sprintln("prefix error", err)
	} else {
		out += fmt.Sprintln("prefix", p, p.Masked(), p.IsSingleIP())
	}
	return out
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		fmt.Print(answer(string(data)))
		fmt.Println(".")
	}
}
`

// TestStdDifferentialNetip: net/netip (M75 T1), lowered from Go's
// source with the zone kept as an owned string (0069 decision 1):
// parsing (valid and invalid addresses, ports, prefixes, zones, 4in6),
// the constructors, predicates, comparisons, == and map keys,
// Next/Prev, prefixes, the string forms and the text and binary
// encodings.
func TestStdDifferentialNetip(t *testing.T) {
	goDiffRun(t, netipProg)
}

const netipProg = `package main

import (
	"fmt"
	"net/netip"
	"sort"
)

var addrs = []string{
	"", "0.0.0.0", "1.2.3.4", "127.0.0.1", "255.255.255.255", "10.1.2.3",
	"172.16.5.4", "192.168.0.1", "169.254.1.1", "224.0.0.1", "100.64.0.1",
	"::", "::1", "fe80::1", "fe80::1%eth0", "fe80::1%", "ff02::1", "ff01::1",
	"2001:db8::1", "fd00::1", "::ffff:1.2.3.4", "::ffff:1.2.3.4%z",
	"1:2:3:4:5:6:7:8", "1:2:3:4:5:6:7:8:9", "1::2::3", "1.2.3", "1.2.3.4.5",
	"01.2.3.4", "1.2.3.256", "::ffff:192.168.1.1", "0:0:0:0:0:ffff:7f00:1",
	"abcd:ef01:2345:6789:abcd:ef01:2345:6789", "1:2:3:4:5:6:1.2.3.4",
	"::1.2.3.4", "1::", "x", " 1.2.3.4", "1.2.3.4 ", "[::1]", "fe80::%eth0",
	"2001:0db8:0000:0000:0000:0000:0000:0001", "::ffff:0.0.0.0",
}

func show(s string) {
	a, err := netip.ParseAddr(s)
	if err != nil {
		fmt.Printf("ParseAddr(%q): %v\n", s, err)
		return
	}
	fmt.Printf("%q: %v exp=%s z=%q bits=%d v4=%v v6=%v 4in6=%v valid=%v\n", s, a, a.StringExpanded(), a.Zone(), a.BitLen(), a.Is4(), a.Is6(), a.Is4In6(), a.IsValid())
	fmt.Printf("  glob=%v ifll=%v llm=%v llu=%v loop=%v mc=%v priv=%v unspec=%v\n", a.IsGlobalUnicast(), a.IsInterfaceLocalMulticast(), a.IsLinkLocalMulticast(), a.IsLinkLocalUnicast(), a.IsLoopback(), a.IsMulticast(), a.IsPrivate(), a.IsUnspecified())
	fmt.Printf("  unmap=%v next=%v prev=%v slice=%v as16=%v\n", a.Unmap(), a.Next(), a.Prev(), a.AsSlice(), a.As16())
	if a.Is4() {
		fmt.Println("  as4", a.As4())
	}
	t, _ := a.MarshalText()
	b, _ := a.MarshalBinary()
	fmt.Printf("  text=%s bin=%v app=%s\n", t, b, a.AppendTo([]byte("x:")))
	var a2 netip.Addr
	if err := a2.UnmarshalText(t); err != nil || a2 != a {
		fmt.Println("  text round trip failed", err)
	}
	var a3 netip.Addr
	if err := a3.UnmarshalBinary(b); err != nil || a3 != a {
		fmt.Println("  binary round trip failed", err)
	}
	for _, n := range []int{0, 8, 24, 32, 64, 128, 129, -1} {
		p, err := a.Prefix(n)
		fmt.Printf("  prefix %d: %v %v\n", n, p, err)
	}
	fmt.Println("  zone", a.WithZone("lo"), a.WithZone(""))
}

func main() {
	for _, s := range addrs {
		show(s)
	}
	var zero netip.Addr
	fmt.Println(zero, zero.IsValid(), zero.BitLen(), zero.Zone(), zero.Next(), zero.AsSlice() == nil)
	zt, _ := zero.MarshalText()
	fmt.Printf("%q\n", zt)

	fmt.Println(netip.AddrFrom4([4]byte{1, 2, 3, 4}), netip.AddrFrom16([16]byte{0: 0x20, 1: 1, 15: 9}))
	for _, b := range [][]byte{{1, 2, 3, 4}, make([]byte, 16), {1, 2, 3}, nil} {
		a, ok := netip.AddrFromSlice(b)
		fmt.Println(a, ok)
	}
	fmt.Println(netip.IPv4Unspecified(), netip.IPv6Unspecified(), netip.IPv6Loopback(), netip.IPv6LinkLocalAllNodes(), netip.IPv6LinkLocalAllRouters())

	// comparisons, equality and map keys, zones included
	var list []netip.Addr
	for _, s := range addrs {
		if a, err := netip.ParseAddr(s); err == nil {
			list = append(list, a)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Less(list[j]) })
	fmt.Println(list)
	seen := map[netip.Addr]int{}
	for i, a := range list {
		seen[a] = i
	}
	for _, s := range []string{"fe80::1%eth0", "fe80::1", "1.2.3.4", "::ffff:1.2.3.4"} {
		a := netip.MustParseAddr(s)
		i, ok := seen[a]
		fmt.Println(s, i, ok, a.Compare(netip.MustParseAddr("fe80::1")))
	}
	z1 := netip.MustParseAddr("fe80::1%eth0")
	z2 := netip.MustParseAddr("fe80::1").WithZone("eth0")
	fmt.Println(z1 == z2, z1 == z2.WithZone("eth1"), z1.WithZone("") == netip.MustParseAddr("fe80::1"))

	// AddrPort
	for _, s := range []string{"1.2.3.4:80", "[::1]:443", "[fe80::1%eth0]:8080", "1.2.3.4", "[::1]", "::1:80", "1.2.3.4:65536", "1.2.3.4:-1", "[::ffff:1.2.3.4]:1", ":80", "1.2.3.4:"} {
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			fmt.Printf("ParseAddrPort(%q): %v\n", s, err)
			continue
		}
		t, _ := ap.MarshalText()
		b, _ := ap.MarshalBinary()
		var ap2 netip.AddrPort
		err2 := ap2.UnmarshalBinary(b)
		fmt.Println(ap, ap.Addr(), ap.Port(), ap.IsValid(), string(t), b, ap2 == ap, err2, string(ap.AppendTo(nil)))
	}
	ap := netip.AddrPortFrom(netip.MustParseAddr("10.0.0.1"), 9)
	fmt.Println(ap, ap.Compare(netip.MustParseAddrPort("10.0.0.1:10")), netip.AddrPort{}, netip.AddrPort{}.IsValid())

	// Prefix
	for _, s := range []string{"1.2.3.4/24", "1.2.3.4/32", "1.2.3.4/33", "10.0.0.0/8", "::/0", "2001:db8::/32", "fe80::1%eth0/64", "1.2.3.4", "1.2.3.4/", "1.2.3.4/-1", "1.2.3.4/024", "::ffff:1.2.3.4/120", "2001:db8::1/129"} {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			fmt.Printf("ParsePrefix(%q): %v\n", s, err)
			continue
		}
		t, _ := p.MarshalText()
		b, _ := p.MarshalBinary()
		var p2 netip.Prefix
		err2 := p2.UnmarshalBinary(b)
		fmt.Println(p, p.Addr(), p.Bits(), p.IsValid(), p.IsSingleIP(), p.Masked(), string(t), b, p2 == p, err2, string(p.AppendTo(nil)))
		for _, a := range []string{"1.2.3.99", "1.2.4.1", "10.255.0.1", "2001:db8:ffff::1", "::1", "fe80::1"} {
			fmt.Print(" ", p.Contains(netip.MustParseAddr(a)))
		}
		fmt.Println()
	}
	ps := []string{"10.0.0.0/8", "10.1.0.0/16", "11.0.0.0/8", "0.0.0.0/0", "::/0", "2001:db8::/32", "2001:db8:1::/48"}
	for _, a := range ps {
		for _, b := range ps {
			fmt.Print(netip.MustParsePrefix(a).Overlaps(netip.MustParsePrefix(b)) , " ")
		}
		fmt.Println()
	}
	fmt.Println(netip.PrefixFrom(netip.MustParseAddr("1.2.3.4"), 16), netip.PrefixFrom(netip.MustParseAddr("1.2.3.4"), 40), netip.Prefix{})
}
`
