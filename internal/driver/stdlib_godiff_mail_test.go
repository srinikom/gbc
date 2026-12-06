package driver_test

import "testing"

// TestStdDifferentialMail: net/mail (M75 T3): ReadMessage (folded
// headers, bodies, malformed and empty input), Header.Get, Date and
// AddressList, ParseAddress/ParseAddressList (quoted names, encoded
// words, groups, comments, domain literals, errors), AddressParser with
// and without a CharsetReader, Address.String and ParseDate.
func TestStdDifferentialMail(t *testing.T) {
	goDiffRun(t, mailProg)
}

const mailProg = `package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"sort"
	"strings"
)

func showMsg(in string) {
	fmt.Printf("ReadMessage(%q)\n", in)
	sr := strings.NewReader(in)
	m, err := mail.ReadMessage(sr)
	if err != nil {
		fmt.Println("  error:", err)
		return
	}
	keys := make([]string, 0, len(m.Header))
	for k := range m.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %q: %q\n", k, m.Header[k])
	}
	body, err := io.ReadAll(m.Body)
	fmt.Printf("  body %q %v\n", body, err)
	fmt.Printf("  Get(subject)=%q Get(x)=%q\n", m.Header.Get("subject"), m.Header.Get("x"))
	d, err := m.Header.Date()
	fmt.Println("  Date", d, err)
	l, err := m.Header.AddressList("To")
	fmt.Println("  To", len(l), err)
	for _, a := range l {
		fmt.Printf("    %q %q %s\n", a.Name, a.Address, a.String())
	}
}

func showAddr(s string) {
	a, err := mail.ParseAddress(s)
	if err != nil {
		fmt.Printf("ParseAddress(%q): %v\n", s, err)
		return
	}
	fmt.Printf("ParseAddress(%q): %q %q %s\n", s, a.Name, a.Address, a)
}

func showList(s string) {
	l, err := mail.ParseAddressList(s)
	if err != nil {
		fmt.Printf("ParseAddressList(%q): %v\n", s, err)
		return
	}
	fmt.Printf("ParseAddressList(%q):", s)
	for _, a := range l {
		fmt.Printf(" [%q %q]", a.Name, a.Address)
	}
	fmt.Println()
}

func main() {
	for _, in := range []string{
		"From: John Doe <jdoe@machine.example>\r\nTo: Mary Smith <mary@example.net>, bob@example.com\r\nSubject: Saying Hello\r\nDate: Fri, 21 Nov 1997 09:55:06 -0600\r\nMessage-ID: <1234@local.machine.example>\r\n\r\nThis is a message just to say hello.\r\nSo, \"Hello\".\r\n",
		"Subject: folded\r\n line\r\n\tagain\r\nX-Empty:\r\n\r\nbody",
		"Subject: no body\r\n",
		"Subject: no body and no end",
		"",
		" Leading: space\r\n\r\n",
		"Broken header line\r\n\r\n",
		"Date: Mon, 02 Jan 2006 15:04:05 MST\r\nTo: undisclosed-recipients:;\r\n\r\n",
		"Date: bogus\r\nTo: <<>>\r\n\r\nx",
		"subject: lower\nfrom: a@b\n\nunix line ends\n",
		": empty key\r\n\r\n",
	} {
		showMsg(in)
	}

	for _, s := range []string{
		"jdoe@machine.example",
		"John Doe <jdoe@machine.example>",
		"\"Joe Q. Public\" <john.q.public@example.com>",
		"Mary Smith <@node.test:mary@example.net>",
		"<jdoe@machine.example>",
		"jdoe@[192.168.0.1]",
		"jdoe@[IPv6:::1]",
		"John (middle) Doe <jdoe@machine.example>",
		"jdoe@machine.example (John Doe)",
		"=?iso-8859-1?q?J=F6rg_Doe?= <joerg@example.com>",
		"=?utf-8?b?SsO2cmc=?= <joerg@example.com>",
		"=?UTF-8?Q?Andr=C3=A9?= Pirard <PIRARD@vm1.ulg.ac.be>",
		"=?windows-1252?q?J=F6rg?= <j@example.com>",
		"=?bogus <j@example.com>",
		"\"=?utf-8?q?quoted?=\" <q@example.com>",
		"Jörg Doe <joerg@example.com>",
		"\"Jörg Doe\" <joerg@example.com>",
		"joerg@exämple.com",
		"",
		"   ",
		"no at sign",
		"a@",
		"@b",
		"a@b c@d",
		"<a@b",
		"\"unterminated <a@b>",
		"a..b@example.com",
		"a.@example.com",
		"\"\\\"esc\\\"\" <e@x>",
		"group: a@b, c@d;",
		"Group: Ed Jones <c@a.test>;",
		"(comment only)",
		"name <a@b> trailing",
		"a@b\r\n",
	} {
		showAddr(s)
	}

	for _, s := range []string{
		"a@b, c@d",
		"Mary Smith <mary@x.test>, jdoe@example.org, Who? <one@y.test>",
		"A Group:Ed Jones <c@a.test>,joe@where.test,John <jdoe@one.test>;, Undisclosed recipients:;",
		"\"Giant; \\\"Big\\\" Box\" <sysservices@example.net>",
		"Pete(A nice \\) chap) <pete(his account)@silly.test(his host)>",
		"a@b,,c@d",
		",",
		"a@b,",
		"g: nested: x@y;;",
		"",
		"a@b; c@d",
	} {
		showList(s)
	}

	// AddressParser with a CharsetReader
	p := mail.AddressParser{WordDecoder: &mime.WordDecoder{
		CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
			if charset != "upper" {
				return nil, errors.New("no charset " + charset)
			}
			b, err := io.ReadAll(input)
			if err != nil {
				return nil, err
			}
			return bytes.NewReader(bytes.ToUpper(b)), nil
		},
	}}
	for _, s := range []string{"=?UPPER?q?shout?= <s@x>", "=?other?q?x?= <o@x>", "=?utf-8?q?plain?= <p@x>", "x@y"} {
		a, err := p.Parse(s)
		if err != nil {
			fmt.Printf("Parse(%q): %v\n", s, err)
		} else {
			fmt.Printf("Parse(%q): %q %q\n", s, a.Name, a.Address)
		}
		l, err := p.ParseList(s + ", z@w")
		fmt.Println("  ParseList", len(l), err)
	}
	var np mail.AddressParser
	a, err := np.Parse("=?x-unknown?q?a?= <u@x>")
	fmt.Println("nil decoder", a, err)

	for _, a := range []*mail.Address{
		{Name: "", Address: "a@b"},
		{Name: "Plain", Address: "a@b"},
		{Name: "With \"quote\"", Address: "a@b"},
		{Name: "Jörg", Address: "a@b"},
		{Name: "dots.and,commas", Address: "a@b"},
		{Name: "x", Address: "spaced local@b"},
		{Name: "x", Address: "\"q\"@b"},
		{Name: "x", Address: "no-at"},
		{Name: "x", Address: "a@[1.2.3.4]"},
	} {
		fmt.Println(a.String())
	}

	for _, d := range []string{
		"Fri, 21 Nov 1997 09:55:06 -0600",
		"21 Nov 97 09:55:06 GMT",
		"Tue, 1 Jul 2003 10:52:37 +0200",
		"Thu, 13 Feb 1969 23:32:54 -0330 (Newfoundland Time)",
		"Mon, 02 Jan 2006 15:04:05 MST",
		"Mon, 2 Jan 2006 15:04 +0000",
		"Mon, 2 Jan 2006 15:04:05 +0000 (UTC)",
		"Fri, 21 Nov 1997 09:55:06 -0600 (MDT)",
		"  Fri, 21 Nov 1997 09:55:06 -0600  ",
		"Fri, 21 Nov 1997 09:55:06",
		"Fri, 21 Nov 1997 09:55:06 -06",
		"Fri, 21 Nov 1997 09:55:06 +2400",
		"Fri, 21 Nov 1997\r\n 09:55:06 -0600",
		"Fri, 21 Nov 1997 09:55:06\r -0600",
		"Fri, 32 Nov 1997 09:55:06 -0600",
		"not a date",
		"",
	} {
		t, err := mail.ParseDate(d)
		fmt.Printf("ParseDate(%q) = %v %v\n", d, t, err)
	}
	fmt.Println(mail.ErrHeaderNotPresent)
}
`
