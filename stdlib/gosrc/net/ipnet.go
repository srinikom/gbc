// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

import "net/netip"

// IP networks, masks, the address predicates and text forms (M99 T1,
// docs/design/0078-os-net-http-slog-coverage.md decision 1): Go 1.26.2's
// ip.go and parse.go with the edits listed in the package comment.

// An IPMask is a bitmask that can be used to manipulate IP addresses
// for IP addressing and routing.
type IPMask []byte

// An IPNet represents an IP network.
type IPNet struct {
	IP   IP     // network number
	Mask IPMask // network mask
}

// IPv4Mask returns the IP mask (in 4-byte form) of the IPv4 mask
// a.b.c.d.
func IPv4Mask(a, b, c, d byte) IPMask {
	p := make(IPMask, IPv4len)
	p[0] = a
	p[1] = b
	p[2] = c
	p[3] = d
	return p
}

// CIDRMask returns an IPMask consisting of 'ones' 1 bits followed by 0s
// up to a total length of 'bits' bits.
func CIDRMask(ones, bits int) IPMask {
	if bits != 8*IPv4len && bits != 8*IPv6len {
		return nil
	}
	if ones < 0 || ones > bits {
		return nil
	}
	l := bits / 8
	m := make(IPMask, l)
	n := uint(ones)
	for i := 0; i < l; i++ {
		if n >= 8 {
			m[i] = 0xff
			n -= 8
			continue
		}
		m[i] = ^byte(0xff >> n)
		n = 0
	}
	return m
}

// Well-known IPv4 addresses
var (
	IPv4bcast     = IPv4(255, 255, 255, 255) // limited broadcast
	IPv4allsys    = IPv4(224, 0, 0, 1)       // all systems
	IPv4allrouter = IPv4(224, 0, 0, 2)       // all routers
	IPv4zero      = IPv4(0, 0, 0, 0)         // all zeros
)

// Well-known IPv6 addresses
var (
	IPv6zero                   = IP{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	IPv6unspecified            = IP{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	IPv6loopback               = IP{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
	IPv6interfacelocalallnodes = IP{0xff, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x01}
	IPv6linklocalallnodes      = IP{0xff, 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x01}
	IPv6linklocalallrouters    = IP{0xff, 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x02}
)

// IsPrivate reports whether ip is a private address, according to RFC
// 1918 (IPv4 addresses) and RFC 4193 (IPv6 addresses).
func (ip IP) IsPrivate() bool {
	if is4(ip) {
		i := v4(ip)
		return ip[i] == 10 ||
			(ip[i] == 172 && ip[i+1]&0xf0 == 16) ||
			(ip[i] == 192 && ip[i+1] == 168)
	}
	return len(ip) == IPv6len && ip[0]&0xfe == 0xfc
}

// IsMulticast reports whether ip is a multicast address.
func (ip IP) IsMulticast() bool {
	if is4(ip) {
		return ip[v4(ip)]&0xf0 == 0xe0
	}
	return len(ip) == IPv6len && ip[0] == 0xff
}

// IsInterfaceLocalMulticast reports whether ip is an interface-local
// multicast address.
func (ip IP) IsInterfaceLocalMulticast() bool {
	return len(ip) == IPv6len && ip[0] == 0xff && ip[1]&0x0f == 0x01
}

// IsLinkLocalMulticast reports whether ip is a link-local multicast
// address.
func (ip IP) IsLinkLocalMulticast() bool {
	if is4(ip) {
		i := v4(ip)
		return ip[i] == 224 && ip[i+1] == 0 && ip[i+2] == 0
	}
	return len(ip) == IPv6len && ip[0] == 0xff && ip[1]&0x0f == 0x02
}

// IsLinkLocalUnicast reports whether ip is a link-local unicast
// address.
func (ip IP) IsLinkLocalUnicast() bool {
	if is4(ip) {
		i := v4(ip)
		return ip[i] == 169 && ip[i+1] == 254
	}
	return len(ip) == IPv6len && ip[0] == 0xfe && ip[1]&0xc0 == 0x80
}

// IsGlobalUnicast reports whether ip is a global unicast address.
func (ip IP) IsGlobalUnicast() bool {
	return (len(ip) == IPv4len || len(ip) == IPv6len) &&
		!isBcast(ip) &&
		!ip.IsUnspecified() &&
		!ip.IsLoopback() &&
		!ip.IsMulticast() &&
		!ip.IsLinkLocalUnicast()
}

// isBcast is ip.Equal(IPv4bcast).
func isBcast(ip []byte) bool {
	if !is4(ip) {
		return false
	}
	i := v4(ip)
	return ip[i] == 0xff && ip[i+1] == 0xff && ip[i+2] == 0xff && ip[i+3] == 0xff
}

// DefaultMask returns the default IP mask for the IP address ip. Only
// IPv4 addresses have default masks; DefaultMask returns nil if ip is
// not a valid IPv4 address.
func (ip IP) DefaultMask() IPMask {
	if !is4(ip) {
		return nil
	}
	switch b := ip[v4(ip)]; {
	case b < 0x80:
		return IPv4Mask(0xff, 0, 0, 0)
	case b < 0xC0:
		return IPv4Mask(0xff, 0xff, 0, 0)
	default:
		return IPv4Mask(0xff, 0xff, 0xff, 0)
	}
}

func allFF(b []byte) bool {
	for i := 0; i < len(b); i++ {
		if b[i] != 0xff {
			return false
		}
	}
	return true
}

// v4InV6 reports whether the first 12 bytes of ip are v4InV6Prefix.
func v4InV6(ip []byte) bool {
	return isZeros(ip[0:10]) && ip[10] == 0xff && ip[11] == 0xff
}

// Mask returns the result of masking the IP address ip with mask.
func (ip IP) Mask(mask IPMask) IP {
	return maskIP(ip, mask)
}

func maskIP(ip []byte, mask []byte) IP {
	mo, io := 0, 0
	if len(mask) == IPv6len && len(ip) == IPv4len && allFF(mask[:12]) {
		mo = 12
	}
	if len(mask)-mo == IPv4len && len(ip) == IPv6len && v4InV6(ip) {
		io = 12
	}
	n := len(ip) - io
	if n != len(mask)-mo {
		return nil
	}
	out := make(IP, n)
	for i := 0; i < n; i++ {
		out[i] = ip[io+i] & mask[mo+i]
	}
	return out
}

func hexString(b []byte) string {
	s := make([]byte, len(b)*2)
	for i := 0; i < len(b); i++ {
		s[i*2] = hexDigit[b[i]>>4]
		s[i*2+1] = hexDigit[b[i]&0xf]
	}
	return string(s)
}

// AppendText implements the encoding.TextAppender interface. The
// encoding is the same as returned by String, with one exception: when
// len(ip) is zero, it appends nothing.
func (ip IP) AppendText(b []byte) ([]byte, error) {
	if len(ip) == 0 {
		return b, nil
	}
	if len(ip) != IPv4len && len(ip) != IPv6len {
		return b, &AddrError{Err: "invalid IP address", Addr: hexString(ip)}
	}
	return append(b, ip.String()...), nil
}

// MarshalText implements the encoding.TextMarshaler interface. The
// encoding is the same as returned by String, with one exception: when
// len(ip) is zero, it returns an empty slice.
func (ip IP) MarshalText() ([]byte, error) {
	b, err := ip.AppendText(make([]byte, 0, 24))
	if err != nil {
		return nil, err
	}
	return b, nil
}

// UnmarshalText implements the encoding.TextUnmarshaler interface. The
// IP address is expected in a form accepted by ParseIP.
func (ip *IP) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*ip = nil
		return nil
	}
	s := string(text)
	x := ParseIP(s)
	if x == nil {
		return &ParseError{Type: "IP address", Text: s}
	}
	*ip = x
	return nil
}

// If mask is a sequence of 1 bits followed by 0 bits, return the number
// of 1 bits.
func simpleMaskLength(mask []byte) int {
	var n int
	for i := 0; i < len(mask); i++ {
		v := mask[i]
		if v == 0xff {
			n += 8
			continue
		}
		// found non-ff byte; count 1 bits
		for v&0x80 != 0 {
			n++
			v <<= 1
		}
		// rest must be 0 bits
		if v != 0 {
			return -1
		}
		for i++; i < len(mask); i++ {
			if mask[i] != 0 {
				return -1
			}
		}
		break
	}
	return n
}

// Size returns the number of leading ones and total bits in the mask.
// If the mask is not in the canonical form--ones followed by zeros--then
// Size returns 0, 0.
func (m IPMask) Size() (ones, bits int) {
	ones, bits = simpleMaskLength(m), len(m)*8
	if ones == -1 {
		return 0, 0
	}
	return
}

// String returns the hexadecimal form of m, with no punctuation.
func (m IPMask) String() string {
	if len(m) == 0 {
		return "<nil>"
	}
	return hexString(m)
}

// networkNumberAndMask returns the offsets of n's network number in
// n.IP and of its mask in n.Mask, and their length (0: none). (Go
// returns the sub-slices.)
func networkNumberAndMask(n *IPNet) (io, mo, l int) {
	ip := n.IP
	if is4(ip) {
		io, l = v4(ip), IPv4len
	} else if len(ip) == IPv6len {
		l = IPv6len
	} else {
		return 0, 0, 0
	}
	switch len(n.Mask) {
	case IPv4len:
		if l != IPv4len {
			return 0, 0, 0
		}
	case IPv6len:
		if l == IPv4len {
			mo = 12
		}
	default:
		return 0, 0, 0
	}
	return io, mo, l
}

// Contains reports whether the network includes ip.
func (n *IPNet) Contains(ip IP) bool {
	io, mo, l := networkNumberAndMask(n)
	xo, xl := 0, len(ip)
	if is4(ip) {
		xo, xl = v4(ip), IPv4len
	}
	if l == 0 || xl != l {
		return false
	}
	for i := 0; i < l; i++ {
		if n.IP[io+i]&n.Mask[mo+i] != ip[xo+i]&n.Mask[mo+i] {
			return false
		}
	}
	return true
}

// Network returns the address's network name, "ip+net".
func (n *IPNet) Network() string {
	// Go's Network does not dereference n: a nil-able receiver (0058).
	if n == nil {
		return "ip+net"
	}
	return "ip+net"
}

// String returns the CIDR notation of n like "192.0.2.0/24" or
// "2001:db8::/48" as defined in RFC 4632 and RFC 4291. If the mask is
// not in the canonical form, it returns the string which consists of an
// IP address, followed by a slash character and a mask expressed as
// hexadecimal form with no punctuation like "198.51.100.0/c000ff00".
func (n *IPNet) String() string {
	if n == nil {
		return "<nil>"
	}
	io, mo, l := networkNumberAndMask(n)
	if l == 0 {
		return "<nil>"
	}
	nn := make(IP, l)
	copy(nn, n.IP[io:io+l])
	m := n.Mask[mo : mo+l]
	ml := simpleMaskLength(m)
	if ml == -1 {
		return nn.String() + "/" + hexString(m)
	}
	return nn.String() + "/" + itoa(ml)
}

// ParseCIDR parses s as a CIDR notation IP address and prefix length,
// like "192.0.2.0/24" or "2001:db8::/32", as defined in RFC 4632 and
// RFC 4291. It returns the IP address and the network implied by the IP
// and prefix length.
func ParseCIDR(s string) (IP, *IPNet, error) {
	i := byteIndex(s, '/')
	if i < 0 {
		return nil, nil, &ParseError{Type: "CIDR address", Text: s}
	}
	addr, mask := s[:i], s[i+1:]
	ipAddr, err := netip.ParseAddr(addr)
	if err != nil || ipAddr.Zone() != "" {
		return nil, nil, &ParseError{Type: "CIDR address", Text: s}
	}
	n, j, ok := dtoi(mask)
	if !ok || j != len(mask) || n < 0 || n > ipAddr.BitLen() {
		return nil, nil, &ParseError{Type: "CIDR address", Text: s}
	}
	m := CIDRMask(n, ipAddr.BitLen())
	addr16 := ipAddr.As16()
	ip := make(IP, IPv6len)
	copy(ip, addr16[:])
	return ip, &IPNet{IP: maskIP(ip, m), Mask: m}, nil
}

// Bigger than we need, not too big to worry about overflow
const big = 0xFFFFFF

// Decimal to integer. Returns number, characters consumed, success.
func dtoi(s string) (n int, i int, ok bool) {
	n = 0
	for i = 0; i < len(s) && '0' <= s[i] && s[i] <= '9'; i++ {
		n = n*10 + int(s[i]-'0')
		if n >= big {
			return big, i, false
		}
	}
	if i == 0 {
		return 0, 0, false
	}
	return n, i, true
}

// Hexadecimal to integer. Returns number, characters consumed, success.
func xtoi(s string) (n int, i int, ok bool) {
	n = 0
	for i = 0; i < len(s); i++ {
		if '0' <= s[i] && s[i] <= '9' {
			n *= 16
			n += int(s[i] - '0')
		} else if 'a' <= s[i] && s[i] <= 'f' {
			n *= 16
			n += int(s[i]-'a') + 10
		} else if 'A' <= s[i] && s[i] <= 'F' {
			n *= 16
			n += int(s[i]-'A') + 10
		} else {
			break
		}
		if n >= big {
			return 0, i, false
		}
	}
	if i == 0 {
		return 0, i, false
	}
	return n, i, true
}

// xtoi2 converts the next two hex digits of s into a byte. If s is
// longer than 2 bytes then the third byte must be e. If the first two
// bytes of s are not hex digits or the third byte does not match e,
// false is returned.
func xtoi2(s string, e byte) (byte, bool) {
	if len(s) > 2 && s[2] != e {
		return 0, false
	}
	n, ei, ok := xtoi(s[:2])
	return byte(n), ok && ei == 2
}

// A ParseError is the error type of literal network address parsers.
type ParseError struct {
	// Type is the type of string that was expected, such as
	// "IP address", "CIDR address".
	Type string

	// Text is the malformed text string.
	Text string
}

func (e *ParseError) Error() string { return "invalid " + e.Type + ": " + e.Text }

func (e *ParseError) Timeout() bool   { return false }
func (e *ParseError) Temporary() bool { return false }

type InvalidAddrError string

func (e InvalidAddrError) Error() string   { return string(e) }
func (e InvalidAddrError) Timeout() bool   { return false }
func (e InvalidAddrError) Temporary() bool { return false }
