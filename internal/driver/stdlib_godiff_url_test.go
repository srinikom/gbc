package driver_test

import "testing"

// TestStdDifferentialURL: package net/url (M34 T2, docs/design/0050-
// networking.md decision 2) against Go's: parsing (absolute, relative,
// opaque, user info, IPv6 hosts, ports, fragments, escapes), String
// round trips, ParseRequestURI, Hostname/Port/RequestURI/EscapedPath,
// query parsing and encoding, escaping and unescaping, and error texts.
func TestStdDifferentialURL(t *testing.T) {
	goDiffRun(t, `package main

import (
	"fmt"
	"net/url"
)

func show(s string) {
	u, err := url.Parse(s)
	if err != nil {
		fmt.Printf("Parse(%q): error %v\n", s, err)
		return
	}
	fmt.Printf("Parse(%q): scheme=%q opaque=%q host=%q path=%q rawpath=%q rawquery=%q fragment=%q rawfragment=%q\n",
		s, u.Scheme, u.Opaque, u.Host, u.Path, u.RawPath, u.RawQuery, u.Fragment, u.RawFragment)
	if u.User != nil {
		p, ok := u.User.Password()
		fmt.Printf("  user=%q password=%q set=%v userinfo=%q\n", u.User.Username(), p, ok, u.User.String())
	}
	fmt.Printf("  String=%q Redacted=%q IsAbs=%v Hostname=%q Port=%q RequestURI=%q EscapedPath=%q EscapedFragment=%q\n",
		u.String(), u.Redacted(), u.IsAbs(), u.Hostname(), u.Port(), u.RequestURI(), u.EscapedPath(), u.EscapedFragment())
	q := u.Query()
	fmt.Printf("  Query.Encode=%q\n", q.Encode())
}

func showReq(s string) {
	u, err := url.ParseRequestURI(s)
	if err != nil {
		fmt.Printf("ParseRequestURI(%q): error %v\n", s, err)
		return
	}
	fmt.Printf("ParseRequestURI(%q): path=%q rawquery=%q host=%q String=%q\n", s, u.Path, u.RawQuery, u.Host, u.String())
}

func main() {
	for _, s := range []string{
		"http://www.google.com",
		"http://www.google.com/",
		"http://www.google.com/file%20one%26two",
		"http://www.google.com/#file%20one%26two",
		"ftp://webmaster@www.google.com/",
		"ftp://john%20doe@www.google.com/",
		"http://user:password@example.com:8080/a/b?x=1&y=2#frag",
		"http://user:p%40ss@example.com",
		"http://j@ne:password@google.com",
		"http://www.google.com/?",
		"http://www.google.com/?foo=bar?",
		"http://www.google.com/?q=go+language",
		"http://www.google.com/?q=go%20language",
		"http://www.google.com/a%20b?q=c+d",
		"mailto:/webmaster@golang.org",
		"mailto:webmaster@golang.org",
		"/foo?query=http://bad",
		"//foo",
		"//user@foo/path?a=b",
		"///threeslashes",
		"http://[fe80::1]:8080/",
		"http://[fe80::1%25en0]:8080/",
		"http://[::1]/",
		"http://192.168.0.1:8080/",
		"http://example.com:/",
		"http://%41:8080/",
		"http://example.com/%zz",
		"http://[::1",
		"http://a b.com/",
		"http://example.com:port/",
		":foo",
		"",
		"*",
		"a/b/c",
		"../x?y#z",
		"http://example.com/oid/[order_id]",
		"http://example.com/a%2Fb/c",
		"https://example.com/caf%C3%A9?q=%E2%82%AC#h%C3%A9",
		"tel:+1-555",
		"HTTP://EXAMPLE.com/",
		"http://example.com/path#frag%20ment",
		"postgres://user:pass@host.com:5432/path?k=v#f",
		"http://a/?;x",
		"http://\x7f.com/",
	} {
		show(s)
	}
	for _, s := range []string{"/", "/a/b?x=y", "*", "http://h/p?q", "a/b", "", "/a b"} {
		showReq(s)
	}

	v := url.Values{}
	v.Set("name", "Ava")
	v.Add("friend", "Jess")
	v.Add("friend", "Sarah")
	v.Add("friend", "Zoe")
	v.Set("z", "a b&c=d")
	v.Add("empty", "")
	fmt.Println(v.Encode())
	fmt.Println(v.Get("name"), v.Get("friend"), v["friend"], v.Get("missing") == "", v.Has("friend"), v.Has("nope"))
	v.Del("friend")
	fmt.Println(v.Encode(), len(v))
	for _, s := range []string{"a=1&b=2&a=3", "x=%zz&y=2", "a;b=1&c=2", "k=v+w&k2=%20", "&&a=&=b", "q=caf%C3%A9"} {
		m, err := url.ParseQuery(s)
		fmt.Printf("ParseQuery(%q): %q %v err=%v\n", s, m.Encode(), len(m), err)
	}

	for _, s := range []string{"", "abc", "one two", "a+b", "10%", "x=y&z", "café", "/path/seg", "?#[]@!$&'()*+,;=", "~_.-"} {
		q := url.QueryEscape(s)
		p := url.PathEscape(s)
		uq, err1 := url.QueryUnescape(q)
		up, err2 := url.PathUnescape(p)
		fmt.Printf("%q: Query=%q Path=%q back=%v %v %v %v\n", s, q, p, uq == s, up == s, err1, err2)
	}
	for _, s := range []string{"%", "%4", "%zz", "a%20b", "a+b", "%E2%82%AC", "%2"} {
		a, err1 := url.QueryUnescape(s)
		b, err2 := url.PathUnescape(s)
		fmt.Printf("unescape %q: %q %v | %q %v\n", s, a, err1, b, err2)
	}

	u, _ := url.Parse("http://example.com/x")
	u.Path = "/a b/c"
	u.RawQuery = url.Values{"k": {"v 1"}}.Encode()
	u.Fragment = "sec 2"
	fmt.Println(u.String())
	u.User = url.UserPassword("me", "s3cret")
	fmt.Println(u.String(), u.Redacted())
	u.User = url.User("only")
	fmt.Println(u.String(), u.Redacted())
	u2 := &url.URL{Scheme: "http", Host: "h:1", Path: "/p"}
	fmt.Println(u2.String(), u2.Port(), u2.Hostname())
	u3 := &url.URL{Opaque: "x:y", Scheme: "s"}
	fmt.Println(u3.String())

	_, err := url.Parse("http://[::1")
	if e, ok := err.(*url.Error); ok {
		fmt.Printf("Error: op=%q url=%q err=%v\n", e.Op, e.URL, e.Err)
	}
}
`)
}
