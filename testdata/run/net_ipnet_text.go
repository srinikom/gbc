// gocompat

// net address values (M99 T1, 0078 decision 1): a *net.IP used as an
// encoding.TextUnmarshaler, as mapstructure's TextUnmarshallerHookFunc
// does with the value reflect.New makes; pflag's ipNet flag value
// parsing with net.ParseCIDR and printing the network; an IPNet value
// (whose String has a pointer receiver) printed through %v and its
// pointer through %v and %s; masks and Contains.
package main

import (
	"encoding"
	"fmt"
	"net"
)

// decode is the hook's shape: whatever implements TextUnmarshaler
// parses the string.
func decode(u encoding.TextUnmarshaler, s string) error {
	return u.UnmarshalText([]byte(s))
}

// ipNetValue is pflag's ipNetValue.
type ipNetValue net.IPNet

func (ipnet ipNetValue) String() string {
	//gbc:clone
	n := net.IPNet(ipnet) // GBC: the receiver is borrowed; Go copies it
	return n.String()
}

func (ipnet *ipNetValue) Set(value string) error {
	_, n, err := net.ParseCIDR(value)
	if err != nil {
		return err
	}
	*ipnet = ipNetValue(*n)
	return nil
}

func main() {
	var ip net.IP
	for _, s := range []string{"192.168.10.1", "2001:db8::68", "not-an-ip", ""} {
		err := decode(&ip, s)
		fmt.Printf("%q -> %v (len %d) err=%v\n", s, ip, len(ip), err)
	}
	var m encoding.TextMarshaler = net.ParseIP("10.0.0.1")
	b, err := m.MarshalText()
	fmt.Println(string(b), err)

	_, n, err := net.ParseCIDR("10.20.30.40/12")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%v\n", *n)
	fmt.Printf("%v %s\n", n, n)
	ones, bits := n.Mask.Size()
	fmt.Println(n.IP, n.Mask, ones, bits, n.Contains(net.ParseIP("10.31.0.1")), n.Contains(net.ParseIP("10.32.0.1")))

	var v ipNetValue
	for _, s := range []string{"192.0.2.0/24", "2001:db8::/32", "1.2.3.4"} {
		if err := v.Set(s); err != nil {
			fmt.Println("set:", err)
			continue
		}
		fmt.Println("set:", v.String())
	}
	mask := net.IPv4Mask(255, 255, 255, 0)
	fmt.Println(net.ParseIP("172.16.5.9").Mask(mask), mask, net.CIDRMask(20, 32))
}
