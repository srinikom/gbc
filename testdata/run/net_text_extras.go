// gocompat
package main

// Everyday network text (M75): an allow list of netip prefixes checked
// against client addresses, a MIME header block read with textproto,
// and a mail message's addresses and body.

import (
	"bufio"
	"fmt"
	"io"
	"net/mail"
	"net/netip"
	"net/textproto"
	"sort"
	"strings"
)

func allowed(list []netip.Prefix, s string) string {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return "bad address: " + err.Error()
	}
	for _, p := range list {
		if p.Contains(a.Unmap()) {
			return "allowed by " + p.String()
		}
	}
	return "denied"
}

func main() {
	var list []netip.Prefix
	for _, s := range []string{"10.0.0.0/8", "192.168.1.0/24", "2001:db8::/32", "bogus/99"} {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			fmt.Println("skip:", err)
			continue
		}
		list = append(list, p.Masked())
	}
	for _, s := range []string{"10.1.2.3", "192.168.2.1", "::ffff:192.168.1.7", "2001:db8::1", "fe80::1%eth0", "300.1.1.1"} {
		fmt.Printf("%-20s %s\n", s, allowed(list, s))
	}
	ap := netip.MustParseAddrPort("[2001:db8::1]:8080")
	fmt.Println(ap.Addr(), ap.Port(), ap.Addr().Is6(), ap.Addr().Next())
	addrs := []netip.Addr{netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("::1"), netip.MustParseAddr("10.0.0.1")}
	sort.Slice(addrs, func(i, j int) bool { return addrs[i].Less(addrs[j]) })
	fmt.Println(addrs)

	r := textproto.NewReader(bufio.NewReader(strings.NewReader("Content-Type: text/plain\r\nX-Tag: a\r\nx-tag: b\r\nSubject: long\r\n line\r\n\r\nbody")))
	h, err := r.ReadMIMEHeader()
	fmt.Println(h.Get("content-type"), h.Values("X-Tag"), h.Get("Subject"), err)
	fmt.Println(textproto.CanonicalMIMEHeaderKey("x-forwarded-for"), textproto.TrimString("  hi \t"))

	msg, err := mail.ReadMessage(strings.NewReader("From: Ann <ann@example.com>\r\nTo: bob@example.com, \"Carl C\" <carl@example.com>\r\nSubject: =?UTF-8?q?caf=C3=A9?=\r\nDate: Mon, 02 Jan 2006 15:04:05 -0700\r\n\r\nHello,\r\nBob.\r\n"))
	if err != nil {
		fmt.Println(err)
		return
	}
	from, _ := mail.ParseAddress(msg.Header.Get("From"))
	to, _ := msg.Header.AddressList("To")
	date, _ := msg.Header.Date()
	body, _ := io.ReadAll(msg.Body)
	fmt.Println(from.Name, from.Address, len(to), to[1].Name, date.UTC())
	fmt.Printf("%q\n", body)
	_, err = mail.ParseAddress("not an address")
	fmt.Println(err)
}
