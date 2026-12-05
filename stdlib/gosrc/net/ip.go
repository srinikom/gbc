// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

// IP address lengths (bytes).
const (
	IPv4len = 4
	IPv6len = 16
)

// An IP is a single IP address, a slice of bytes: 4 bytes (IPv4) or 16
// bytes (IPv6, or IPv4 in IPv6 form).
type IP []byte

var v4InV6Prefix = []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff}

// IPv4 returns the IP address (in 16-byte form) of the IPv4 address
// a.b.c.d.
func IPv4(a, b, c, d byte) IP {
	p := make(IP, IPv6len)
	p[10] = 0xff
	p[11] = 0xff
	p[12] = a
	p[13] = b
	p[14] = c
	p[15] = d
	return p
}

// isZeros reports whether p is all zeros.
func isZeros(p []byte) bool {
	for i := 0; i < len(p); i++ {
		if p[i] != 0 {
			return false
		}
	}
	return true
}

// To4 converts the IPv4 address ip to a 4-byte representation; if ip
// is not an IPv4 address, To4 returns nil.
func (ip IP) To4() IP {
	if len(ip) == IPv4len {
		r := make(IP, IPv4len)
		copy(r, ip)
		return r
	}
	if len(ip) == IPv6len && isZeros(ip[0:10]) && ip[10] == 0xff && ip[11] == 0xff {
		r := make(IP, IPv4len)
		copy(r, ip[12:16])
		return r
	}
	return nil
}

// To16 converts the IP address ip to a 16-byte representation; if ip
// is not an IP address (it is the wrong length), To16 returns nil.
func (ip IP) To16() IP {
	if len(ip) == IPv4len {
		return IPv4(ip[0], ip[1], ip[2], ip[3])
	}
	if len(ip) == IPv6len {
		r := make(IP, IPv6len)
		copy(r, ip)
		return r
	}
	return nil
}

// is4 reports whether ip is an IPv4 address (either form). (Functions
// of []byte rather than methods: an IP parameter lowers to a view of
// bytes, which has no methods.)
func is4(ip []byte) bool {
	return len(ip) == IPv4len || len(ip) == IPv6len && isZeros(ip[0:10]) && ip[10] == 0xff && ip[11] == 0xff
}

// v4 returns the index of ip's IPv4 bytes (0 or 12); is4(ip) must hold.
func v4(ip []byte) int {
	if len(ip) == IPv4len {
		return 0
	}
	return 12
}

// IsUnspecified reports whether ip is an unspecified address, either
// the IPv4 address "0.0.0.0" or the IPv6 address "::".
func (ip IP) IsUnspecified() bool {
	if is4(ip) {
		i := v4(ip)
		return ip[i] == 0 && ip[i+1] == 0 && ip[i+2] == 0 && ip[i+3] == 0
	}
	return len(ip) == IPv6len && isZeros(ip)
}

// IsLoopback reports whether ip is a loopback address.
func (ip IP) IsLoopback() bool {
	if is4(ip) {
		return ip[v4(ip)] == 127
	}
	return len(ip) == IPv6len && isZeros(ip[0:15]) && ip[15] == 1
}

// Equal reports whether ip and x are the same IP address. An IPv4
// address and that same address in IPv6 form are considered equal.
func (ip IP) Equal(x IP) bool {
	if len(ip) == len(x) {
		for i := 0; i < len(ip); i++ {
			if ip[i] != x[i] {
				return false
			}
		}
		return true
	}
	if is4(ip) && is4(x) {
		i, j := v4(ip), v4(x)
		return ip[i] == x[j] && ip[i+1] == x[j+1] && ip[i+2] == x[j+2] && ip[i+3] == x[j+3]
	}
	return false
}

const hexDigit = "0123456789abcdef"

// String returns the string form of the IP address ip: dotted decimal
// for an IPv4 address, RFC 5952 form for IPv6, "<nil>" for an empty
// ip and "?" followed by hexadecimal for a wrong length.
func (ip IP) String() string {
	if len(ip) == 0 {
		return "<nil>"
	}
	if is4(ip) {
		i := v4(ip)
		return itoa(int(ip[i])) + "." + itoa(int(ip[i+1])) + "." + itoa(int(ip[i+2])) + "." + itoa(int(ip[i+3]))
	}
	if len(ip) != IPv6len {
		b := []byte{'?'}
		for i := 0; i < len(ip); i++ {
			b = append(b, hexDigit[ip[i]>>4], hexDigit[ip[i]&0xf])
		}
		return string(b)
	}
	// the longest run of two or more zero groups becomes "::"
	e0, e1 := -1, -1
	for i := 0; i < IPv6len; i += 2 {
		j := i
		for j < IPv6len && ip[j] == 0 && ip[j+1] == 0 {
			j += 2
		}
		if j > i && j-i > e1-e0 && j-i >= 4 {
			e0 = i
			e1 = j
			i = j
		}
	}
	var b []byte
	for i := 0; i < IPv6len; i += 2 {
		if i == e0 {
			b = append(b, ':', ':')
			i = e1
			if i >= IPv6len {
				break
			}
		} else if i > 0 {
			b = append(b, ':')
		}
		v := int(ip[i])<<8 | int(ip[i+1])
		b = appendHex(b, v)
	}
	return string(b)
}

func appendHex(b []byte, v int) []byte {
	if v == 0 {
		return append(b, '0')
	}
	started := false
	for shift := 12; shift >= 0; shift -= 4 {
		d := (v >> uint(shift)) & 0xf
		if d != 0 || started {
			b = append(b, hexDigit[d])
			started = true
		}
	}
	return b
}

// ParseIP parses s as an IP address in dotted decimal ("192.0.2.1"),
// IPv6 ("2001:db8::68") or IPv4-mapped IPv6 ("::ffff:192.0.2.1") form,
// and returns it in 16-byte form; nil if s is not a valid address.
func ParseIP(s string) IP {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '.':
			return parseIPv4(s)
		case ':':
			return parseIPv6(s)
		}
	}
	return nil
}

// parseIPv4 parses s as dotted decimal (four fields, no leading zeros).
func parseIPv4(s string) IP {
	var p [IPv4len]byte
	i := 0
	for f := 0; f < IPv4len; f++ {
		if f > 0 {
			if i >= len(s) || s[i] != '.' {
				return nil
			}
			i++
		}
		n, start := 0, i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			n = n*10 + int(s[i]-'0')
			if n > 255 {
				return nil
			}
			i++
		}
		if i == start || i-start > 1 && s[start] == '0' {
			return nil
		}
		p[f] = byte(n)
	}
	if i != len(s) {
		return nil
	}
	return IPv4(p[0], p[1], p[2], p[3])
}

// parseIPv6 parses s as an IPv6 address, possibly ending in dotted
// decimal.
func parseIPv6(s string) IP {
	ip := make(IP, IPv6len)
	ellipsis := -1
	i := 0
	if len(s) >= 2 && s[0] == ':' && s[1] == ':' {
		ellipsis = 0
		i = 2
		if i == len(s) {
			return ip
		}
	}
	j := 0
	for j < IPv6len {
		// a hexadecimal group
		n, start := 0, i
		for i < len(s) && i-start < 4 {
			c := s[i]
			d := 0
			if c >= '0' && c <= '9' {
				d = int(c - '0')
			} else if c >= 'a' && c <= 'f' {
				d = int(c-'a') + 10
			} else if c >= 'A' && c <= 'F' {
				d = int(c-'A') + 10
			} else {
				break
			}
			n = n*16 + d
			i++
		}
		if i == start {
			return nil
		}
		if i < len(s) && s[i] == '.' {
			// the rest is an IPv4 address
			if ellipsis < 0 && j != IPv6len-IPv4len || j+IPv4len > IPv6len {
				return nil
			}
			v4 := parseIPv4(s[start:])
			if v4 == nil {
				return nil
			}
			ip[j] = v4[12]
			ip[j+1] = v4[13]
			ip[j+2] = v4[14]
			ip[j+3] = v4[15]
			i = len(s)
			j += IPv4len
			break
		}
		if i < len(s) && i-start == 4 && isHex(s[i]) {
			return nil
		}
		ip[j] = byte(n >> 8)
		ip[j+1] = byte(n)
		j += 2
		if i == len(s) {
			break
		}
		if s[i] != ':' || i+1 == len(s) {
			return nil
		}
		i++
		if s[i] == ':' {
			if ellipsis >= 0 {
				return nil
			}
			ellipsis = j
			i++
			if i == len(s) {
				break
			}
		}
	}
	if i != len(s) {
		return nil
	}
	if j < IPv6len {
		if ellipsis < 0 {
			return nil
		}
		n := IPv6len - j
		for k := j - 1; k >= ellipsis; k-- {
			ip[k+n] = ip[k]
		}
		for k := ellipsis + n - 1; k >= ellipsis; k-- {
			ip[k] = 0
		}
	} else if ellipsis >= 0 {
		return nil
	}
	return ip
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [24]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
