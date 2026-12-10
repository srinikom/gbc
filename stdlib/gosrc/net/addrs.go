// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package net

import "net/netip"

// Address values of UDP, Unix and IP end points and the AddrPort
// conversions (M99 T1, 0078 decision 1): Go 1.26.2's udpsock.go,
// unixsock.go, iprawsock.go and ipsock.go pieces; hosts resolve as
// numeric addresses and "localhost" only (no DNS resolver). The
// connections that use these addresses are M101's (0078 decision 11).

// UDPAddr represents the address of a UDP end point.
type UDPAddr struct {
	IP   IP
	Port int
	Zone string // IPv6 scoped addressing zone
}

// AddrPort returns the UDPAddr a as a netip.AddrPort. If a.Port does
// not fit in a uint16, it's silently truncated. If a is nil, a zero
// value is returned.
func (a *UDPAddr) AddrPort() netip.AddrPort {
	if a == nil {
		return netip.AddrPort{}
	}
	na, _ := netip.AddrFromSlice(a.IP)
	na = na.WithZone(a.Zone)
	return netip.AddrPortFrom(na, uint16(a.Port))
}

// Network returns the address's network name, "udp".
func (a *UDPAddr) Network() string {
	// Go's Network does not dereference a: a nil-able receiver (0058).
	if a == nil {
		return "udp"
	}
	return "udp"
}

func (a *UDPAddr) String() string {
	if a == nil {
		return "<nil>"
	}
	ip := "" // Go's ipEmptyString(a.IP)
	if len(a.IP) != 0 {
		ip = a.IP.String()
	}
	if a.Zone != "" {
		return JoinHostPort(ip+"%"+a.Zone, itoa(a.Port))
	}
	return JoinHostPort(ip, itoa(a.Port))
}

// UDPAddrFromAddrPort returns addr as a UDPAddr. If addr.IsValid() is
// false, then the returned UDPAddr will contain a nil IP field,
// indicating an address family-agnostic unspecified address.
func UDPAddrFromAddrPort(addr netip.AddrPort) *UDPAddr {
	return &UDPAddr{
		IP:   IP(addr.Addr().AsSlice()),
		Zone: addr.Addr().Zone(),
		Port: int(addr.Port()),
	}
}

// ResolveUDPAddr returns an address of UDP end point. The network must
// be a UDP network name. Hosts are numeric addresses and localhost.
func ResolveUDPAddr(network, address string) (*UDPAddr, error) {
	switch network {
	case "udp", "udp4", "udp6":
	case "": // a hint wildcard for Go 1.0 undocumented behavior
		network = "udp"
	default:
		return nil, UnknownNetworkError(network)
	}
	ip, zone, port, err := resolveInet(network, address)
	if err != nil {
		return nil, err
	}
	return &UDPAddr{IP: ip, Port: port, Zone: zone}, nil
}

// AddrPort returns the TCPAddr a as a netip.AddrPort. If a.Port does
// not fit in a uint16, it's silently truncated. If a is nil, a zero
// value is returned.
func (a *TCPAddr) AddrPort() netip.AddrPort {
	if a == nil {
		return netip.AddrPort{}
	}
	na, _ := netip.AddrFromSlice(a.IP)
	na = na.WithZone(a.Zone)
	return netip.AddrPortFrom(na, uint16(a.Port))
}

// TCPAddrFromAddrPort returns addr as a TCPAddr. If addr.IsValid() is
// false, then the returned TCPAddr will contain a nil IP field,
// indicating an address family-agnostic unspecified address.
func TCPAddrFromAddrPort(addr netip.AddrPort) *TCPAddr {
	return &TCPAddr{
		IP:   IP(addr.Addr().AsSlice()),
		Zone: addr.Addr().Zone(),
		Port: int(addr.Port()),
	}
}

// ResolveIPAddr returns an address of IP end point. The network must be
// an IP network name ("ip", "ip4", "ip6", optionally with ":proto").
// Hosts are numeric addresses and localhost.
func ResolveIPAddr(network, address string) (*IPAddr, error) {
	if network == "" { // a hint wildcard for Go 1.0 undocumented behavior
		network = "ip"
	}
	afnet := network
	if i := last(network, ':'); i >= 0 {
		afnet = network[:i]
		if afnet != "ip" && afnet != "ip4" && afnet != "ip6" || !protoOK(network[i+1:]) {
			return nil, UnknownNetworkError(network)
		}
	}
	switch afnet {
	case "ip", "ip4", "ip6":
	default:
		return nil, UnknownNetworkError(network)
	}
	ip, zone, _, err := resolveInet(afnet, address)
	if err != nil {
		return nil, err
	}
	return &IPAddr{IP: ip, Zone: zone}, nil
}

// protoOK reports whether proto is a protocol Go's parseNetwork
// accepts without a lookup: a decimal number (GBC has no protocols
// database; Go also accepts the names of /etc/protocols).
func protoOK(proto string) bool {
	n, i, ok := dtoi(proto)
	return ok && i == len(proto) && n >= 0
}

// resolveInet resolves address for a TCP, UDP or IP network (Go's
// internetAddrList and forResolve) with numeric hosts and localhost.
func resolveInet(network, address string) (ip IP, zone string, port int, err error) {
	host := ""
	switch network {
	case "tcp", "tcp4", "tcp6", "udp", "udp4", "udp6":
		if address != "" {
			h, p, err := SplitHostPort(address)
			if err != nil {
				return nil, "", 0, err
			}
			host = h
			if port, err = parsePort(network, p); err != nil {
				return nil, "", 0, err
			}
		}
	case "ip", "ip4", "ip6":
		host = address
	default:
		return nil, "", 0, UnknownNetworkError(network)
	}
	if host == "" {
		return nil, "", port, nil
	}
	var ips []IP
	var zones []string
	if a, err := netip.ParseAddr(host); err == nil {
		ips = append(ips, IP(a.AsSlice()).To16())
		zones = append(zones, a.Zone())
	} else if host == "localhost" {
		ips = append(ips, IPv4(127, 0, 0, 1), IPv6loopback.To16())
		zones = append(zones, "", "")
	} else {
		return nil, "", 0, &DNSError{Err: "no such host (GBC resolves only numeric addresses and localhost)", Name: host, IsNotFound: true}
	}
	if len(ips) == 1 && ips[0].Equal(IPv6unspecified) {
		ips = append(ips, IPv4zero.To16())
		zones = append(zones, "")
	}
	last := network[len(network)-1]
	var keep []int
	for i := 0; i < len(ips); i++ {
		if last == '4' && !is4(ips[i]) || last == '6' && (len(ips[i]) != IPv6len || is4(ips[i])) {
			continue
		}
		keep = append(keep, i)
	}
	if len(keep) == 0 {
		return nil, "", 0, &AddrError{Err: "no suitable address found", Addr: host}
	}
	// forResolve: an IPv6 literal prefers a non-IPv4 address, anything
	// else an IPv4 one; otherwise the first
	want6 := false
	switch network {
	case "ip":
		want6 = byteIndex(address, ':') >= 0
	case "tcp", "udp":
		want6 = byteIndex(address, '[') >= 0
	}
	pick := keep[0]
	for _, i := range keep {
		if is4(ips[i]) != want6 {
			pick = i
			break
		}
	}
	return ips[pick].To16(), zones[pick], port, nil
}

// UnixAddr represents the address of a Unix domain socket end point.
type UnixAddr struct {
	Name string
	Net  string
}

// Network returns the address's network name, "unix", "unixgram" or
// "unixpacket".
func (a *UnixAddr) Network() string {
	return a.Net
}

func (a *UnixAddr) String() string {
	if a == nil {
		return "<nil>"
	}
	return a.Name
}

// ResolveUnixAddr returns an address of Unix domain socket end point.
// The network must be a Unix network name.
func ResolveUnixAddr(network, address string) (*UnixAddr, error) {
	switch network {
	case "unix", "unixgram", "unixpacket":
		return &UnixAddr{Name: address, Net: network}, nil
	default:
		return nil, UnknownNetworkError(network)
	}
}
