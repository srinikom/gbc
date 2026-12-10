package driver_test

import (
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"testing"
)

// TestStdDifferentialNet: package net (M34 T1, docs/design/0050-
// networking.md) against Go's: one program, run by Go and by GBC with
// the leak check, serves a TCP echo protocol on loopback and talks to
// itself (sequential and concurrent clients, a scoped goroutine blocked
// in Accept woken by Close, a dual-stack listener), and prints address
// parsing and formatting and error texts. Ports vary between runs, so
// the program prints addresses with the port replaced.
func TestStdDifferentialNet(t *testing.T) {
	goDiffRun(t, `package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
)

// echo answers each line with the line in upper case until the client
// closes the connection.
func echo(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		c.Write([]byte(strings.ToUpper(line)))
	}
}

// serve accepts n connections, echoes on each in its own goroutine and
// returns when all of them are done.
func serve(l net.Listener, n int) {
	done := make(chan bool)
	for i := 0; i < n; i++ {
		c, err := l.Accept()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		go func() {
			echo(c)
			done <- true
		}()
	}
	for i := 0; i < n; i++ {
		<-done
	}
}

// ask sends each message on one connection and returns the answers.
func ask(addr string, msgs []string) string {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return "dial: " + err.Error()
	}
	defer c.Close()
	r := bufio.NewReader(c)
	out := ""
	for i := range msgs {
		fmt.Fprintf(c, "%s\n", msgs[i])
		line, err := r.ReadString('\n')
		if err != nil {
			return out + "read: " + err.Error()
		}
		out += strings.TrimSpace(line) + ";"
	}
	return out
}

func port(a string) string {
	_, p, _ := net.SplitHostPort(a)
	return p
}

// hide replaces the listener address and ports in s.
func hide(s, addr string) string {
	s = strings.ReplaceAll(s, addr, "ADDR")
	if p := port(addr); p != "" {
		s = strings.ReplaceAll(s, ":"+p, ":PORT")
	}
	return s
}

func sequential() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	fmt.Println(l.Addr().Network(), strings.HasPrefix(addr, "127.0.0.1:"), port(addr) != "0")
	var wg sync.WaitGroup
	wg.Go(func() { serve(l, 3) })
	for i := 0; i < 3; i++ {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			panic(err)
		}
		fmt.Println(c.RemoteAddr().String() == addr, c.LocalAddr().Network(), strings.HasPrefix(c.LocalAddr().String(), "127.0.0.1:"))
		fmt.Fprintf(c, "hello %d\n", i)
		r := bufio.NewReader(c)
		line, _ := r.ReadString('\n')
		fmt.Print(line)
		fmt.Println(c.Close())
		buf := make([]byte, 10)
		n, err := c.Read(buf)
		fmt.Println(n, errors.Is(err, net.ErrClosed), err == io.EOF, hide(err.Error(), addr) != "")
		_, err = c.Write(buf)
		fmt.Println(errors.Is(err, net.ErrClosed))
		err = c.Close()
		fmt.Println(errors.Is(err, net.ErrClosed))
	}
	wg.Wait()
	fmt.Println(l.Close())
	_, err = l.Accept()
	fmt.Println(errors.Is(err, net.ErrClosed), hide(err.Error(), addr))
	fmt.Println(errors.Is(l.Close(), net.ErrClosed))
}

// concurrent: eight clients at once, each sending three lines.
func concurrent() {
	l, err := net.Listen("tcp4", "localhost:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	var wg sync.WaitGroup
	wg.Go(func() { serve(l, 8) })
	results := make([]chan string, 8)
	for i := range results {
		results[i] = make(chan string, 1)
	}
	for i := 0; i < 8; i++ {
		ch := results[i]
		go func() {
			ch <- ask(addr, []string{fmt.Sprint("a", i), fmt.Sprint("b", i), fmt.Sprint("c", i)})
		}()
	}
	for i := range results {
		fmt.Println(i, <-results[i])
	}
	wg.Wait()
	l.Close()
}

// wake: Close wakes a goroutine blocked in Accept.
func wake() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	var wg sync.WaitGroup
	wg.Go(func() {
		_, err := l.Accept()
		fmt.Println("woken:", errors.Is(err, net.ErrClosed), hide(err.Error(), addr))
	})
	l.Close()
	wg.Wait()
}

// dual: an empty host listens on IPv6 and IPv4.
func dual() {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	fmt.Println(hide(addr, "x:"+port(addr)))
	var wg sync.WaitGroup
	wg.Go(func() {
		c, err := l.Accept()
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println("peer", strings.HasPrefix(c.RemoteAddr().String(), "127.0.0.1:"))
		echo(c)
	})
	fmt.Println(ask("127.0.0.1:"+port(addr), []string{"via v4"}))
	wg.Wait()
	l.Close()
	l6, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		panic(err)
	}
	a6 := l6.Addr().String()
	fmt.Println(hide(a6, "x:"+port(a6)))
	wg.Go(func() { serve(l6, 1) })
	fmt.Println(ask(a6, []string{"via v6"}))
	wg.Wait()
	l6.Close()
}

func errs() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	_, err = net.Listen("tcp", addr)
	fmt.Println(hide(err.Error(), addr))
	l.Close()
	for _, a := range [][2]string{{"tcp", "127.0.0.1:1"}, {"tcp", "127.0.0.1"}, {"tcp", "127.0.0.1:99999"}, {"foo", "127.0.0.1:80"}, {"tcp", "[::1:80"}, {"tcp4", "[::1]:80"}} {
		_, err := net.Dial(a[0], a[1])
		var op *net.OpError
		ok := errors.As(err, &op)
		fmt.Println(err, ok)
	}
}

func addrs() {
	for _, a := range []string{"127.0.0.1:80", "[::1]:http", "host:8080", ":0", "[fe80::1%eth0]:22", "missing", "a:b:c", "[::1", "[::1]x:2", "[a]:1]", "x[:1", "[::1]"} {
		h, p, err := net.SplitHostPort(a)
		fmt.Printf("%q %q %v\n", h, p, err)
	}
	fmt.Println(net.JoinHostPort("::1", "80"), net.JoinHostPort("example.com", "443"), net.JoinHostPort("", "0"))
	for _, s := range []string{"192.168.1.1", "::1", "2001:db8::68", "::ffff:10.1.2.3", "fe80::1:0:0:1", "1:0:0:0:0:0:0:8", "0:0:0:0:0:0:0:0", "1:0:0:2:0:0:0:3", "256.1.1.1", "01.1.1.1", "1:2:3:4:5:6:7:8", "1::2::3", "abc", "", "1.2.3", "::ffff:1.2.3.4.5", "12345::1"} {
		ip := net.ParseIP(s)
		fmt.Println(s, ip.String(), ip == nil, ip.To4() != nil, ip.IsLoopback(), ip.IsUnspecified())
	}
	ip := net.IPv4(10, 0, 0, 1)
	fmt.Println(ip.String(), ip.Equal(net.ParseIP("10.0.0.1")), ip.Equal(net.ParseIP("::1")), len(ip.To4()), len(ip.To16()))
	a := &net.TCPAddr{IP: net.ParseIP("::1"), Port: 8080}
	fmt.Println(a.String(), a.Network())
	b := &net.TCPAddr{Port: 80}
	fmt.Println(b.String())
	ra, err := net.ResolveTCPAddr("tcp", "127.0.0.1:443")
	fmt.Println(ra.String(), err)
}

func main() {
	sequential()
	concurrent()
	wake()
	dual()
	errs()
	addrs()
}
`)
}

// TestStdDifferentialNetAddrs: net's address values (M99 T1, 0078
// decision 1): ParseCIDR (v4, v6, 4in6, prefix lengths, invalid forms),
// Contains, Network/String, masks (CIDRMask, IPv4Mask, Size, String,
// non-canonical masks), IP.Mask, DefaultMask, every predicate over a
// table of addresses in 16- and 4-byte form, MarshalText/UnmarshalText/
// AppendText, ParseMAC (EUI-48/64, IPoIB, the three separators,
// errors), Flags.String, ParseError and InvalidAddrError, the AddrPort
// conversions of TCPAddr and UDPAddr, ResolveUDPAddr/ResolveIPAddr/
// ResolveUnixAddr with numeric hosts and localhost and their errors,
// the well-known addresses, and IPNet, UDPAddr and UnixAddr as Addrs.
func TestStdDifferentialNetAddrs(t *testing.T) {
	goDiffRun(t, netAddrsProg)
}

const netAddrsProg = `
package main

import (
	"fmt"
	"net"
	"net/netip"
)

func cidr(s string) {
	ip, n, err := net.ParseCIDR(s)
	if err != nil {
		fmt.Println("cidr", s, "error", err)
		return
	}
	ones, bits := n.Mask.Size()
	fmt.Println("cidr", s, ip, len(ip), n, n.IP, len(n.IP), n.Mask, ones, bits, n.Network())
	fmt.Println("  contains", n.Contains(ip), n.Contains(net.ParseIP("10.1.2.3")), n.Contains(net.ParseIP("2001:db8::1")), n.Contains(net.IPv4(192, 168, 1, 7).To4()))
}

func predicates(s string) {
	ip := net.ParseIP(s)
	if ip == nil {
		fmt.Println("pred", s, "nil")
		return
	}
	for _, x := range []net.IP{ip, ip.To4()} {
		if x == nil {
			continue
		}
		fmt.Println("pred", s, len(x), x.IsUnspecified(), x.IsLoopback(), x.IsPrivate(), x.IsMulticast(),
			x.IsInterfaceLocalMulticast(), x.IsLinkLocalMulticast(), x.IsLinkLocalUnicast(), x.IsGlobalUnicast(),
			x.DefaultMask(), x.Mask(net.CIDRMask(20, 32)), x.Mask(net.CIDRMask(64, 128)), x.Mask(net.IPv4Mask(255, 0, 255, 0)))
	}
}

func text(s string) {
	var ip net.IP
	err := ip.UnmarshalText([]byte(s))
	b, err2 := ip.MarshalText()
	a, err3 := ip.AppendText([]byte("ip="))
	fmt.Printf("text %q: %v %v %q %v %q %v\n", s, ip, err, b, err2, a, err3)
}

func mac(s string) {
	hw, err := net.ParseMAC(s)
	fmt.Printf("mac %q: %v %d %v\n", s, hw, len(hw), err)
}

func main() {
	for _, s := range []string{
		"10.0.0.0/8", "192.168.1.7/24", "192.0.2.1/32", "0.0.0.0/0", "10.1.2.3/33",
		"2001:db8::1/48", "2001:db8::/32", "::/0", "::1/128", "::ffff:1.2.3.4/120", "::ffff:1.2.3.4/96",
		"fe80::1%eth0/64", "1.2.3.4", "1.2.3.4/", "1.2.3.4/-1", "1.2.3.4/08", "1.2.3.4/ 8", "1.2.3.4/16777216",
		"01.2.3.4/8", "300.1.1.1/8", "/8", "", "::ffff:/8",
	} {
		cidr(s)
	}
	for _, m := range []net.IPMask{
		net.CIDRMask(0, 32), net.CIDRMask(8, 32), net.CIDRMask(31, 32), net.CIDRMask(32, 32),
		net.CIDRMask(33, 32), net.CIDRMask(-1, 32), net.CIDRMask(64, 128), net.CIDRMask(127, 128), net.CIDRMask(8, 64),
		net.IPv4Mask(255, 255, 0, 0), net.IPv4Mask(255, 0, 255, 0), net.IPv4Mask(0, 255, 255, 255), nil, {0xff, 0xf0},
	} {
		ones, bits := m.Size()
		fmt.Println("mask", m, len(m), ones, bits)
	}
	nets := []*net.IPNet{
		{IP: net.IPv4(10, 1, 0, 0), Mask: net.CIDRMask(16, 32)},
		{IP: net.IPv4(10, 1, 0, 0).To4(), Mask: net.CIDRMask(112, 128)},
		{IP: net.IPv4(198, 51, 100, 0), Mask: net.IPv4Mask(0xc0, 0, 0xff, 0)},
		{IP: net.ParseIP("2001:db8::"), Mask: net.CIDRMask(16, 32)},
		{IP: net.IP{1, 2, 3}, Mask: net.CIDRMask(8, 32)},
		{IP: net.ParseIP("2001:db8::"), Mask: net.CIDRMask(32, 128)},
		{IP: net.ParseIP("2001:db8::"), Mask: net.IPMask{1, 2, 3}},
	}
	var nn *net.IPNet
	fmt.Println("net", nn.String())
	for _, n := range nets {
		fmt.Println("net", n, n.Contains(net.ParseIP("10.1.200.3")), n.Contains(net.IP{10, 1, 2, 3}), n.Contains(net.ParseIP("2001:db8:ff::1")), n.Contains(net.IP{1, 2, 3}))
	}
	for _, s := range []string{
		"0.0.0.0", "127.0.0.1", "10.2.3.4", "172.16.0.1", "172.32.0.1", "192.168.0.1", "192.169.0.1",
		"224.0.0.1", "224.0.1.1", "239.255.255.255", "169.254.1.1", "255.255.255.255", "8.8.8.8", "100.64.0.1",
		"::", "::1", "fc00::1", "fd12:3456::1", "fe80::1", "febf::1", "fec0::1", "ff01::1", "ff02::2", "ff05::1",
		"2001:db8::1", "::ffff:10.0.0.1", "::ffff:224.0.0.1", "128.0.0.1", "192.0.0.1",
	} {
		predicates(s)
	}
	for _, ip := range []net.IP{nil, {1, 2, 3}, net.IPv4(1, 2, 3, 4), net.IPv4(1, 2, 3, 4).To4(), net.ParseIP("2001:db8::1")} {
		fmt.Println("short", len(ip), ip.IsGlobalUnicast(), ip.IsPrivate(), ip.DefaultMask(), ip.Mask(net.CIDRMask(8, 32)), ip.Mask(net.CIDRMask(104, 128)))
		b, err := ip.MarshalText()
		a, err2 := ip.AppendText(nil)
		fmt.Printf("  marshal %q %v %q %v\n", b, err, a, err2)
	}
	for _, s := range []string{"", "1.2.3.4", "::1", "::ffff:1.2.3.4", "1.2.3", "fe80::1%eth0", "x"} {
		text(s)
	}
	for _, s := range []string{
		"00:00:5e:00:53:01", "02:00:5e:10:00:00:00:01", "00:00:00:00:fe:80:00:00:00:00:00:00:02:00:5e:10:00:00:00:01",
		"00-00-5e-00-53-01", "02-00-5e-10-00-00-00-01", "0000.5e00.5301", "0200.5e10.0000.0001",
		"0000.0000.fe80.0000.0000.0000.0200.5e10.0000.0001", "00005e005301", "AB:CD:EF:01:23:45",
		"00:00:5e:00:53", "00:00:5e:00:53:01:02", "00-00-5e:00-53-01", "0000.5e00.530", "00005e00530",
		"0g:00:5e:00:53:01", "00:00:5e:00:53:1", "", "01.02.03.04.05.06", "000.5e00.53011",
	} {
		mac(s)
	}
	for _, f := range []net.Flags{0, net.FlagUp, net.FlagUp | net.FlagLoopback | net.FlagRunning, net.FlagBroadcast | net.FlagMulticast | net.FlagPointToPoint, 1 << 7} {
		fmt.Println("flags", uint(f), f)
	}
	var e error = &net.ParseError{Type: "IP address", Text: "x"}
	fmt.Println(e)
	var ae error = net.InvalidAddrError("bad addr")
	fmt.Println(ae, ae.(net.Error).Timeout())
	// AddrPort conversions
	for _, s := range []string{"1.2.3.4:80", "[::1]:443", "[fe80::1%eth0]:8080", "[::ffff:1.2.3.4]:1"} {
		ap := netip.MustParseAddrPort(s)
		t := net.TCPAddrFromAddrPort(ap)
		u := net.UDPAddrFromAddrPort(ap)
		fmt.Println("addrport", s, t, len(t.IP), t.Zone, t.Network(), u, len(u.IP), u.Network(), t.AddrPort(), u.AddrPort())
	}
	var zt *net.TCPAddr
	var zu *net.UDPAddr
	fmt.Println("nil addrport", zt.AddrPort(), zu.AddrPort(), net.TCPAddrFromAddrPort(netip.AddrPort{}), net.UDPAddrFromAddrPort(netip.AddrPort{}))
	fmt.Println("udp big port", (&net.UDPAddr{IP: net.IPv4(1, 2, 3, 4), Port: 70000}).AddrPort())
	for _, c := range [][2]string{
		{"udp", "1.2.3.4:53"}, {"udp4", "1.2.3.4:53"}, {"udp6", "1.2.3.4:53"}, {"udp", "[::1]:53"}, {"udp4", "[::1]:53"},
		{"udp6", "[fe80::1%lo]:53"}, {"udp", ":53"}, {"", "127.0.0.1:9"}, {"udp", "localhost:9"}, {"udp4", "localhost:9"}, {"tcp", "1.2.3.4:5"}, {"udp", "1.2.3.4"}, {"udp", "1.2.3.4:99999"}, {"udp", "[::]:5"}, {"udp4", "[::]:5"}, {"udp", ""}, {"udp", "[::ffff:1.2.3.4]:5"}, {"udp6", "[::ffff:1.2.3.4]:5"},
	} {
		nw, addr := c[0], c[1]
		a, err := net.ResolveUDPAddr(nw, addr)
		if err != nil {
			fmt.Println("resolve udp", c, "error", err)
			continue
		}
		fmt.Println("resolve udp", c, a, len(a.IP), a.Port, a.Zone)
	}
	for _, c := range [][2]string{
		{"tcp", "1.2.3.4:80"}, {"tcp4", "[::1]:80"}, {"tcp6", "[::1]:80"}, {"", "[fe80::1%lo]:1"}, {"tcp", ":0"}, {"tcp", ""},
		{"tcp", "localhost:22"}, {"udp", "1.2.3.4:5"}, {"tcp", "[::]:7"}, {"tcp4", "[::]:7"}, {"tcp", "1.2.3.4:70000"},
	} {
		nw, addr := c[0], c[1]
		a, err := net.ResolveTCPAddr(nw, addr)
		if err != nil {
			fmt.Println("resolve tcp", c, "error", err)
			continue
		}
		fmt.Println("resolve tcp", c, a, len(a.IP), a.Port, a.Zone, a.AddrPort())
	}
	for _, c := range [][2]string{
		{"ip", "1.2.3.4"}, {"ip4", "1.2.3.4"}, {"ip6", "1.2.3.4"}, {"ip", "::1"}, {"ip", "fe80::1%eth0"}, {"ip4", "::1"},
		{"", "10.0.0.1"}, {"ip", ""}, {"ip", "localhost"}, {"ip:1", "1.2.3.4"}, {"ip4:6", "1.2.3.4"},
		{"tcp", "1.2.3.4"}, {"ip", "::"}, {"ip4", "::"},
	} {
		nw, addr := c[0], c[1]
		a, err := net.ResolveIPAddr(nw, addr)
		if err != nil {
			fmt.Println("resolve ip", c, "error", err)
			continue
		}
		fmt.Println("resolve ip", c, a, len(a.IP), a.Zone, a.Network())
	}
	for _, c := range [][2]string{{"unix", "/tmp/sock"}, {"unixgram", "@abstract"}, {"unixpacket", ""}, {"tcp", "/x"}} {
		nw, addr := c[0], c[1]
		a, err := net.ResolveUnixAddr(nw, addr)
		if err != nil {
			fmt.Println("resolve unix", c, "error", err)
			continue
		}
		fmt.Println("resolve unix", c, a, a.Network())
	}
	fmt.Println(net.IPv4bcast, net.IPv4allsys, net.IPv4allrouter, net.IPv4zero, net.IPv6zero, net.IPv6unspecified, net.IPv6loopback,
		net.IPv6interfacelocalallnodes, net.IPv6linklocalallnodes, net.IPv6linklocalallrouters)
	var a net.Addr = &net.IPNet{IP: net.IPv4(1, 2, 3, 0), Mask: net.CIDRMask(24, 32)}
	fmt.Println(a.Network(), a.String())
	a = &net.UDPAddr{IP: net.ParseIP("::1"), Port: 5, Zone: "lo"}
	fmt.Println(a.Network(), a.String())
	a = &net.UnixAddr{Name: "/run/x.sock", Net: "unix"}
	fmt.Println(a.Network(), a.String())
}
`

// FuzzNetParse: net.ParseCIDR and net.ParseMAC on arbitrary strings
// against Go's values and errors (M99 T1). Run with go test
// ./internal/driver -run '^$' -fuzz FuzzNetParse.
func FuzzNetParse(f *testing.F) {
	for _, s := range []string{"10.0.0.0/8", "::ffff:1.2.3.4/120", "2001:db8::/32", "1.2.3.4/33", "00:00:5e:00:53:01", "0000.5e00.5301", "00005e005301", "02-00-5e-10-00-00-00-01", ""} {
		f.Add(s)
	}
	c := startCoproc(f, "netparse", netParseFuzzProg)
	f.Fuzz(func(t *testing.T, s string) {
		if strings.ContainsAny(s, "\n") {
			return
		}
		got := c.ask(t, hex.EncodeToString([]byte(s)))
		if want := netParseAnswer(s); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", s, got, want)
		}
	})
}

// netParseAnswer is the fuzz program's answer, computed by Go (the same
// code as answer in netParseFuzzProg).
func netParseAnswer(s string) string {
	out := ""
	if ip, n, err := net.ParseCIDR(s); err != nil {
		out += fmt.Sprintln("cidr error", err)
	} else {
		ones, bits := n.Mask.Size()
		out += fmt.Sprintln("cidr", ip, n, n.IP, n.Mask, ones, bits, n.Contains(ip))
	}
	if hw, err := net.ParseMAC(s); err != nil {
		out += fmt.Sprintln("mac error", err)
	} else {
		out += fmt.Sprintln("mac", hw, len(hw))
	}
	var ip net.IP
	err := ip.UnmarshalText([]byte(s))
	out += fmt.Sprintln("text", ip, err, ip.IsPrivate(), ip.IsGlobalUnicast(), ip.DefaultMask())
	return out
}

const netParseFuzzProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net"
	"os"
)

func answer(s string) string {
	out := ""
	if ip, n, err := net.ParseCIDR(s); err != nil {
		out += fmt.Sprintln("cidr error", err)
	} else {
		ones, bits := n.Mask.Size()
		out += fmt.Sprintln("cidr", ip, n, n.IP, n.Mask, ones, bits, n.Contains(ip))
	}
	if hw, err := net.ParseMAC(s); err != nil {
		out += fmt.Sprintln("mac error", err)
	} else {
		out += fmt.Sprintln("mac", hw, len(hw))
	}
	var ip net.IP
	err := ip.UnmarshalText([]byte(s))
	out += fmt.Sprintln("text", ip, err, ip.IsPrivate(), ip.IsGlobalUnicast(), ip.DefaultMask())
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

// TestStdDifferentialNetInterfaces: net's interfaces (M99 T2, 0078
// decision 2) on the test machine: Interfaces (index, name, MTU,
// Flags.String, hardware address, in Go's order), each interface's
// Addrs and MulticastAddrs and InterfaceAddrs (sorted: the kernel may
// reorder IPv6 addresses between the two runs), InterfaceByName and
// InterfaceByIndex of the loopback, an unknown name and index, index 0,
// an empty name, and a nil *Interface's Addrs and MulticastAddrs.
func TestStdDifferentialNetInterfaces(t *testing.T) {
	goDiffRun(t, netInterfacesProg)
}

const netInterfacesProg = `
package main

import (
	"fmt"
	"net"
	"sort"
)

func show(addrs []net.Addr, err error) string {
	var ss []string
	for _, a := range addrs {
		ss = append(ss, a.Network()+" "+a.String())
	}
	sort.Strings(ss)
	return fmt.Sprint(len(ss), ss, err)
}

func main() {
	ift, err := net.Interfaces()
	fmt.Println(len(ift) > 0, err)
	loopback := ""
	for _, ifi := range ift {
		fmt.Println(ifi.Index, ifi.Name, ifi.MTU, ifi.Flags, ifi.HardwareAddr, len(ifi.HardwareAddr))
		fmt.Println("  addrs", show(ifi.Addrs()))
		fmt.Println("  multicast", show(ifi.MulticastAddrs()))
		if ifi.Flags&net.FlagLoopback != 0 && loopback == "" {
			loopback = ifi.Name
		}
	}
	fmt.Println("all", show(net.InterfaceAddrs()))
	lo, err := net.InterfaceByName(loopback)
	fmt.Println(lo, err)
	if lo != nil {
		byIndex, err := net.InterfaceByIndex(lo.Index)
		fmt.Println(byIndex, err)
		fmt.Println(show(byIndex.Addrs()))
	}
	for _, name := range []string{"", "nosuch0"} {
		ifi, err := net.InterfaceByName(name)
		fmt.Println(ifi == nil, err)
	}
	for _, index := range []int{0, -1, 99999} {
		ifi, err := net.InterfaceByIndex(index)
		fmt.Println(ifi == nil, err)
	}
	var none *net.Interface
	fmt.Println(show(none.Addrs()))
	fmt.Println(show(none.MulticastAddrs()))
}
`
