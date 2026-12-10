// gocompat

// exec.Cmd's Stdout borrowing a bytes.Buffer, copy from a string and a
// value with a pointer-receiver String stored in an interface (docs/
// design/0072-translator-corpus-gaps-4.md decision 7l-n): homedir's
// exec.Command with Stdout = &stdout and stdout.String() after Run,
// twice with the same buffer, Stderr = &errs; an owned writer moved
// into Stdout; httprouter's bufApp with copy(*buf, s[:w]); pflag's
// ipNetConv returning an IPNet-like value as interface{}, printed with
// fmt (its fields: Go does not call the pointer-receiver String),
// asserted back, and not a stringer (Go's value method set) while a
// *IPNet is.
package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

func run(script string) (string, string, error) {
	var stdout, errs bytes.Buffer
	cmd := exec.Command("sh", "-c", script)
	cmd.Stdout = &stdout
	cmd.Stderr = &errs
	if err := cmd.Run(); err != nil {
		return "", strings.TrimSpace(errs.String()), err
	}
	first := strings.TrimSpace(stdout.String())
	cmd = exec.Command("sh", "-c", "echo again")
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", "", err
	}
	return first, strings.TrimSpace(stdout.String()), nil
}

func owned() string {
	out := &bytes.Buffer{}
	cmd := exec.Command("sh", "-c", "echo moved")
	cmd.Stdout = out
	err := cmd.Run()
	return fmt.Sprint(err)
}

func bufApp(buf *[]byte, s string, w int, c byte) {
	if *buf == nil {
		if s[w] == c {
			return
		}
		*buf = make([]byte, len(s))
		copy(*buf, s[:w])
	}
	(*buf)[w] = c
}

// an IPNet-like value: pointer-receiver String (net.IPNet's)
type IPNet struct {
	IP   []byte
	Mask []byte
}

func (n *IPNet) String() string { return fmt.Sprint(n.IP, "/", len(n.Mask)) }

func parseCIDR(s string) (*IPNet, error) {
	if !strings.Contains(s, "/") {
		return nil, fmt.Errorf("no mask in %s", s)
	}
	return &IPNet{IP: []byte{10, 0, 0, 0}, Mask: []byte{255}}, nil
}

type stringer interface{ String() string }

func kind(v interface{}) string {
	_, ok := v.(stringer)
	switch v.(type) {
	case stringer:
		return fmt.Sprint("stringer ", ok)
	}
	return fmt.Sprint("plain ", ok)
}

func ipNetConv(sval string) (interface{}, error) {
	n, err := parseCIDR(strings.TrimSpace(sval))
	if err == nil {
		return *n, nil
	}
	return nil, fmt.Errorf("invalid string being converted to IPNet: %s", sval)
}

func main() {
	fmt.Println(run("echo /home/x"))
	fmt.Println(run("echo oops >&2; exit 3"))
	fmt.Println(owned())

	var buf []byte
	s := "a//b"
	bufApp(&buf, s, 0, 'a')
	fmt.Println(buf == nil)
	bufApp(&buf, s, 1, 'x')
	fmt.Printf("%q\n", buf)
	b := make([]byte, 3)
	fmt.Println(copy(b, "hello"), string(b))

	v, err := ipNetConv(" 10.0.0.0/8 ")
	fmt.Println(v, err)
	fmt.Printf("%v %+v\n", v, v)
	n := v.(IPNet)
	var pv interface{} = &IPNet{IP: []byte{1}}
	fmt.Println(kind(v), kind(pv), pv)
	fmt.Println(n.String(), len(n.IP))
	_, err = ipNetConv("bad")
	fmt.Println(err)
}
