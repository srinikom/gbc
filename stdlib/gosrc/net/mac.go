// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

// Hardware addresses and interface flags (M99 T1, 0078 decision 1):
// Go 1.26.2's mac.go and the Flags of interface.go.

// A HardwareAddr represents a physical hardware address.
type HardwareAddr []byte

func (a HardwareAddr) String() string {
	if len(a) == 0 {
		return ""
	}
	buf := make([]byte, 0, len(a)*3-1)
	for i := 0; i < len(a); i++ {
		b := a[i]
		if i > 0 {
			buf = append(buf, ':')
		}
		buf = append(buf, hexDigit[b>>4])
		buf = append(buf, hexDigit[b&0xF])
	}
	return string(buf)
}

// ParseMAC parses s as an IEEE 802 MAC-48, EUI-48, EUI-64, or a
// 20-octet IP over InfiniBand link-layer address using one of the
// following formats:
//
//	00:00:5e:00:53:01
//	02:00:5e:10:00:00:00:01
//	00:00:00:00:fe:80:00:00:00:00:00:00:02:00:5e:10:00:00:00:01
//	00-00-5e-00-53-01
//	02-00-5e-10-00-00-00-01
//	00-00-00-00-fe-80-00-00-00-00-00-00-02-00-5e-10-00-00-00-01
//	0000.5e00.5301
//	0200.5e10.0000.0001
//	0000.0000.fe80.0000.0000.0000.0200.5e10.0000.0001
//	00005e005301
func ParseMAC(s string) (hw HardwareAddr, err error) {
	if len(s) < 12 {
		return nil, &AddrError{Err: "invalid MAC address", Addr: s}
	}
	if s[2] == ':' || s[2] == '-' {
		if (len(s)+1)%3 != 0 {
			return nil, &AddrError{Err: "invalid MAC address", Addr: s}
		}
		n := (len(s) + 1) / 3
		if n != 6 && n != 8 && n != 20 {
			return nil, &AddrError{Err: "invalid MAC address", Addr: s}
		}
		hw = make(HardwareAddr, n)
		for x, i := 0, 0; i < n; i++ {
			b, ok := xtoi2(s[x:], s[2])
			if !ok {
				return nil, &AddrError{Err: "invalid MAC address", Addr: s}
			}
			hw[i] = b
			x += 3
		}
	} else if s[4] == '.' {
		if (len(s)+1)%5 != 0 {
			return nil, &AddrError{Err: "invalid MAC address", Addr: s}
		}
		n := 2 * (len(s) + 1) / 5
		if n != 6 && n != 8 && n != 20 {
			return nil, &AddrError{Err: "invalid MAC address", Addr: s}
		}
		hw = make(HardwareAddr, n)
		for x, i := 0, 0; i < n; i += 2 {
			b, ok := xtoi2(s[x:x+2], 0)
			if !ok {
				return nil, &AddrError{Err: "invalid MAC address", Addr: s}
			}
			hw[i] = b
			b, ok = xtoi2(s[x+2:], s[4])
			if !ok {
				return nil, &AddrError{Err: "invalid MAC address", Addr: s}
			}
			hw[i+1] = b
			x += 5
		}
	} else {
		if len(s)%2 != 0 {
			return nil, &AddrError{Err: "invalid MAC address", Addr: s}
		}
		n := len(s) / 2
		if n != 6 && n != 8 && n != 20 {
			return nil, &AddrError{Err: "invalid MAC address", Addr: s}
		}
		hw = make(HardwareAddr, len(s)/2)
		for x, i := 0, 0; i < n; i++ {
			b, ok := xtoi2(s[x:x+2], 0)
			if !ok {
				return nil, &AddrError{Err: "invalid MAC address", Addr: s}
			}
			hw[i] = b
			x += 2
		}
	}
	return hw, nil
}

// Flags are the flags of a network interface.
type Flags uint

const (
	FlagUp           Flags = 1 << iota // interface is administratively up
	FlagBroadcast                      // interface supports broadcast access capability
	FlagLoopback                       // interface is a loopback interface
	FlagPointToPoint                   // interface belongs to a point-to-point link
	FlagMulticast                      // interface supports multicast access capability
	FlagRunning                        // interface is in running state
)

var flagNames = []string{
	"up",
	"broadcast",
	"loopback",
	"pointtopoint",
	"multicast",
	"running",
}

func (f Flags) String() string {
	s := ""
	for i := 0; i < len(flagNames); i++ {
		if f&(1<<uint(i)) != 0 {
			if s != "" {
				s += "|"
			}
			s += flagNames[i]
		}
	}
	if s == "" {
		s = "0"
	}
	return s
}
