// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

// Network interfaces (M99 T2, docs/design/0078-os-net-http-slog-coverage.md
// decision 2): Go 1.26.2's interface.go and interface_linux.go over
// getifaddrs(3) (one extern, sysInterfaces, returning an owned encoded
// byte slice) instead of netlink; the interfaces, their order (by index)
// and their addresses are Go's. MTUs are read from
// /sys/class/net/<name>/mtu, multicast groups from /proc/net/igmp and
// /proc/net/igmp6, as Go reads them.

import (
	"errors"
	"os"
)

var (
	errInvalidInterface      = errors.New("invalid network interface")
	errInvalidInterfaceIndex = errors.New("invalid network interface index")
	errInvalidInterfaceName  = errors.New("invalid network interface name")
	errNoSuchInterface       = errors.New("no such network interface")
)

// Interface represents a mapping between network interface name
// and index. It also represents network interface facility
// information.
type Interface struct {
	Index        int          // positive integer that starts at one, zero is never used
	MTU          int          // maximum transmission unit
	Name         string       // e.g., "en0", "lo0", "eth0.100"; may be the empty string
	HardwareAddr HardwareAddr // IEEE MAC-48, EUI-48 and EUI-64 form
	Flags        Flags        // e.g., FlagUp, FlagLoopback, FlagMulticast
}

func routeErr(err error) error {
	return &OpError{Op: "route", Net: "ip+net", Err: err}
}

// Addrs returns a list of unicast interface addresses for a specific
// interface.
func (ifi *Interface) Addrs() ([]Addr, error) {
	if ifi == nil {
		return nil, routeErr(errInvalidInterface)
	}
	ifat, err := interfaceAddrTable(ifi.Index)
	if err != nil {
		return ifat, routeErr(err)
	}
	return ifat, nil
}

// MulticastAddrs returns a list of multicast, joined group addresses
// for a specific interface.
func (ifi *Interface) MulticastAddrs() ([]Addr, error) {
	if ifi == nil {
		return nil, routeErr(errInvalidInterface)
	}
	ifmat := parseProcNetIGMP("/proc/net/igmp", ifi.Name, true)
	return parseProcNetIGMP6(ifmat, "/proc/net/igmp6", ifi.Name, true), nil
}

// Interfaces returns a list of the system's network interfaces.
func Interfaces() ([]Interface, error) {
	ift, err := interfaceTable(0)
	if err != nil {
		return nil, routeErr(err)
	}
	return ift, nil
}

// InterfaceAddrs returns a list of the system's unicast interface
// addresses.
//
// The returned list does not identify the associated interface; use
// Interfaces and [Interface.Addrs] for more detail.
func InterfaceAddrs() ([]Addr, error) {
	ifat, err := interfaceAddrTable(0)
	if err != nil {
		return ifat, routeErr(err)
	}
	return ifat, nil
}

// InterfaceByIndex returns the interface specified by index.
func InterfaceByIndex(index int) (*Interface, error) {
	if index <= 0 {
		return nil, routeErr(errInvalidInterfaceIndex)
	}
	ift, err := interfaceTable(index)
	if err != nil {
		return nil, routeErr(err)
	}
	for i := range ift {
		if ift[i].Index == index {
			//gbc:take
			return &Interface{Index: ift[i].Index, MTU: ift[i].MTU, Name: ift[i].Name, HardwareAddr: ift[i].HardwareAddr, Flags: ift[i].Flags}, nil
		}
	}
	return nil, routeErr(errNoSuchInterface)
}

// InterfaceByName returns the interface specified by name.
func InterfaceByName(name string) (*Interface, error) {
	if name == "" {
		return nil, routeErr(errInvalidInterfaceName)
	}
	ift, err := interfaceTable(0)
	if err != nil {
		return nil, routeErr(err)
	}
	for i := range ift {
		if ift[i].Name == name {
			//gbc:take
			return &Interface{Index: ift[i].Index, MTU: ift[i].MTU, Name: ift[i].Name, HardwareAddr: ift[i].HardwareAddr, Flags: ift[i].Flags}, nil
		}
	}
	return nil, routeErr(errNoSuchInterface)
}

// ifaddrs is sysInterfaces' encoding, read in order.
type ifaddrs struct {
	b []byte
	i int
}

func (r *ifaddrs) byte1() int {
	if r.i >= len(r.b) {
		return 0
	}
	r.i++
	return int(r.b[r.i-1])
}

func (r *ifaddrs) u32() int {
	return r.byte1()<<24 | r.byte1()<<16 | r.byte1()<<8 | r.byte1()
}

func (r *ifaddrs) bytes(n int) []byte {
	if r.i+n > len(r.b) {
		n = len(r.b) - r.i
	}
	out := make([]byte, n)
	copy(out, r.b[r.i:r.i+n])
	r.i += n
	return out
}

// the ARPHRD types of tunnels whose link address is an IP (Go's
// newLink skips it)
const (
	sysARPHardwareIPv4IPv4 = 768 // IPv4 over IPv4 tunneling
	sysARPHardwareIPv6IPv6 = 769 // IPv6 over IPv6 tunneling
	sysARPHardwareIPv6IPv4 = 776 // IPv6 over IPv4 tunneling
	sysARPHardwareGREIPv4  = 778 // any over GRE over IPv4 tunneling
	sysARPHardwareGREIPv6  = 823 // any over GRE over IPv6 tunneling
)

// interfaceTable returns the interfaces (with index ifindex, if not 0).
func interfaceTable(ifindex int) ([]Interface, error) {
	r := ifaddrs{b: sysInterfaces()}
	var ift []Interface
	for r.i < len(r.b) {
		switch r.byte1() {
		case 'E':
			return nil, syscallErr("getifaddrs", r.u32())
		case 'L':
			index := r.u32()
			flags := r.u32()
			hatype := r.byte1()<<8 | r.byte1()
			name := string(r.bytes(r.byte1()))
			hw := r.bytes(r.byte1())
			if ifindex != 0 && ifindex != index {
				continue
			}
			ifi := Interface{Index: index, Name: name, Flags: linkFlags(flags), MTU: readMTU(name)}
			skip := false
			switch len(hw) {
			case IPv4len:
				skip = hatype == sysARPHardwareIPv4IPv4 || hatype == sysARPHardwareGREIPv4 || hatype == sysARPHardwareIPv6IPv4
			case IPv6len:
				skip = hatype == sysARPHardwareIPv6IPv6 || hatype == sysARPHardwareGREIPv6
			}
			nonzero := false
			for _, x := range hw {
				if x != 0 {
					nonzero = true
					break
				}
			}
			if nonzero && !skip {
				ifi.HardwareAddr = HardwareAddr(hw)
			}
			ift = append(ift, ifi)
		case 'A':
			r.bytes(r.byte1()) // name
			fam := r.byte1()
			r.byte1() // prefix length
			if fam == 4 {
				r.bytes(IPv4len)
			} else {
				r.bytes(IPv6len)
			}
		default:
			return ift, nil
		}
	}
	return ift, nil
}

// interfaceAddrTable returns the addresses of the interface with index
// ifindex, or of every interface for 0.
func interfaceAddrTable(ifindex int) ([]Addr, error) {
	r := ifaddrs{b: sysInterfaces()}
	var names []string
	var indexes []int
	var ifat []Addr
	for r.i < len(r.b) {
		switch r.byte1() {
		case 'E':
			return nil, syscallErr("getifaddrs", r.u32())
		case 'L':
			index := r.u32()
			r.u32()    // flags
			r.bytes(2) // hardware type
			name := string(r.bytes(r.byte1()))
			r.bytes(r.byte1()) // hardware address
			names = append(names, name)
			indexes = append(indexes, index)
		case 'A':
			label := string(r.bytes(r.byte1()))
			fam := r.byte1()
			prefix := r.byte1()
			n := IPv4len
			if fam == 6 {
				n = IPv6len
			}
			ip := r.bytes(n)
			if ifindex != 0 && labelIndex(label, names, indexes) != ifindex {
				continue
			}
			if fam == 4 {
				ifat = append(ifat, &IPNet{IP: IPv4(ip[0], ip[1], ip[2], ip[3]), Mask: CIDRMask(prefix, 8*IPv4len)})
			} else {
				ifat = append(ifat, &IPNet{IP: IP(ip), Mask: CIDRMask(prefix, 8*IPv6len)})
			}
		default:
			return ifat, nil
		}
	}
	return ifat, nil
}

// labelIndex is the index of the interface an address label ("eth0",
// "eth0:1") names.
func labelIndex(label string, names []string, indexes []int) int {
	for i := 0; i < len(label); i++ {
		if label[i] == ':' {
			label = label[:i]
			break
		}
	}
	for i, n := range names {
		if n == label {
			return indexes[i]
		}
	}
	return 0
}

// the IFF_* flags
const (
	sysIFF_UP          = 0x1
	sysIFF_BROADCAST   = 0x2
	sysIFF_LOOPBACK    = 0x8
	sysIFF_POINTOPOINT = 0x10
	sysIFF_RUNNING     = 0x40
	sysIFF_MULTICAST   = 0x1000
)

func linkFlags(rawFlags int) Flags {
	var f Flags
	if rawFlags&sysIFF_UP != 0 {
		f |= FlagUp
	}
	if rawFlags&sysIFF_RUNNING != 0 {
		f |= FlagRunning
	}
	if rawFlags&sysIFF_BROADCAST != 0 {
		f |= FlagBroadcast
	}
	if rawFlags&sysIFF_LOOPBACK != 0 {
		f |= FlagLoopback
	}
	if rawFlags&sysIFF_POINTOPOINT != 0 {
		f |= FlagPointToPoint
	}
	if rawFlags&sysIFF_MULTICAST != 0 {
		f |= FlagMulticast
	}
	return f
}

// readMTU reads an interface's MTU from sysfs (Go: IFLA_MTU), 0 if
// unknown.
func readMTU(name string) int {
	b, err := os.ReadFile("/sys/class/net/" + name + "/mtu")
	if err != nil {
		return 0
	}
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// procLines splits a /proc file into its lines.
func procLines(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] == '\n' {
			lines = append(lines, string(b[start:i]))
			start = i + 1
		}
	}
	if start < len(b) {
		lines = append(lines, string(b[start:]))
	}
	return lines
}

// splitAtBytes splits s at any of the bytes in t, dropping empty fields.
func splitAtBytes(s string, t string) []string {
	var a []string
	last := 0
	for i := 0; i < len(s); i++ {
		if byteIndex(t, s[i]) >= 0 {
			if last < i {
				a = append(a, s[last:i])
			}
			last = i + 1
		}
	}
	if last < len(s) {
		a = append(a, s[last:])
	}
	return a
}

// parseProcNetIGMP reads the IPv4 groups of the interface named name
// (of every interface without one) from /proc/net/igmp.
func parseProcNetIGMP(path string, name string, one bool) []Addr {
	var ifmat []Addr
	ifname := ""
	lines := procLines(path)
	for n, l := range lines {
		if n == 0 {
			continue // the header
		}
		f := splitAtBytes(l, " :\r\t\n")
		if len(f) < 4 {
			continue
		}
		switch {
		case l[0] != ' ' && l[0] != '\t': // new interface line
			ifname = f[1]
		case len(f[0]) == 8:
			if !one || ifname == name {
				var b [4]byte
				for i := 0; i+1 < len(f[0]); i += 2 {
					b[i/2], _ = xtoi2(f[0][i:i+2], 0)
				}
				// the group is in host (little-endian) order
				ifmat = append(ifmat, &IPAddr{IP: IPv4(b[3], b[2], b[1], b[0])})
			}
		}
	}
	return ifmat
}

// parseProcNetIGMP6 appends the IPv6 groups from /proc/net/igmp6 to
// ifmat.
func parseProcNetIGMP6(ifmat []Addr, path string, name string, one bool) []Addr {
	for _, l := range procLines(path) {
		f := splitAtBytes(l, " \r\t\n")
		if len(f) < 6 {
			continue
		}
		if !one || f[1] == name {
			ip := make(IP, IPv6len)
			for i := 0; i+1 < len(f[2]) && i/2 < IPv6len; i += 2 {
				ip[i/2], _ = xtoi2(f[2][i:i+2], 0)
			}
			ifmat = append(ifmat, &IPAddr{IP: ip})
		}
	}
	return ifmat
}
