package driver_test

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"net/textproto"
	"sort"
	"strings"
	"testing"
)

// textprotoAnswer reads s as a MIME header followed by a line, as a
// multi-line response and as a dot-encoded block, printing what each
// returns (the fuzz program's answer, computed by Go).
func textprotoAnswer(s string) string {
	var b strings.Builder
	{
		r := textproto.NewReader(bufio.NewReaderSize(strings.NewReader(s), 16))
		h, err := r.ReadMIMEHeader()
		keys := make([]string, 0, len(h))
		for k := range h {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "%q: %q\n", k, h[k])
		}
		fmt.Fprintln(&b, "err:", err)
		l, err := r.ReadLine()
		fmt.Fprintf(&b, "line %q %v\n", l, err)
	}
	{
		r := textproto.NewReader(bufio.NewReaderSize(strings.NewReader(s), 16))
		code, msg, err := r.ReadResponse(0)
		fmt.Fprintf(&b, "response %d %q %v\n", code, msg, err)
		l, err := r.ReadContinuedLine()
		fmt.Fprintf(&b, "continued %q %v\n", l, err)
	}
	{
		r := textproto.NewReader(bufio.NewReaderSize(strings.NewReader(s), 16))
		d, err := io.ReadAll(r.DotReader())
		fmt.Fprintf(&b, "dot %q %v\n", d, err)
		ls, err := r.ReadDotLines()
		fmt.Fprintf(&b, "dotlines %q %v\n", ls, err)
	}
	return b.String()
}

// FuzzTextproto: net/textproto reads arbitrary input as a MIME header,
// a response, continued lines and dot-encoded blocks to Go's values and
// errors (M75 T2). Run with go test ./internal/driver -run '^$' -fuzz
// FuzzTextproto.
func FuzzTextproto(f *testing.F) {
	for _, s := range []string{"Key: v\r\n\r\nbody", "230-a\r\n230 b\r\n", "a\r\n..b\r\n.\r\n", " x: y\r\n", "K: a\r\n b\r\n\r\n", ""} {
		f.Add(s)
	}
	c := startCoproc(f, "textproto", textprotoFuzzProg)
	f.Fuzz(func(t *testing.T, s string) {
		got := c.ask(t, hex.EncodeToString([]byte(s)))
		if want := textprotoAnswer(s); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", s, got, want)
		}
	})
}

const textprotoFuzzProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"net/textproto"
	"os"
	"sort"
	"strings"
)

func header(b *strings.Builder, s string) {
	sr := strings.NewReader(s)
	r := textproto.NewReader(bufio.NewReaderSize(sr, 16))
	h, err := r.ReadMIMEHeader()
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(b, "%q: %q\n", k, h[k])
	}
	fmt.Fprintln(b, "err:", err)
	l, err := r.ReadLine()
	fmt.Fprintf(b, "line %q %v\n", l, err)
}

func response(b *strings.Builder, s string) {
	sr := strings.NewReader(s)
	r := textproto.NewReader(bufio.NewReaderSize(sr, 16))
	code, msg, err := r.ReadResponse(0)
	fmt.Fprintf(b, "response %d %q %v\n", code, msg, err)
	l, err := r.ReadContinuedLine()
	fmt.Fprintf(b, "continued %q %v\n", l, err)
}

func dot(b *strings.Builder, s string) {
	sr := strings.NewReader(s)
	r := textproto.NewReader(bufio.NewReaderSize(sr, 16))
	d, err := io.ReadAll(r.DotReader())
	fmt.Fprintf(b, "dot %q %v\n", d, err)
	ls, err := r.ReadDotLines()
	fmt.Fprintf(b, "dotlines %q %v\n", ls, err)
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		var b strings.Builder
		header(&b, string(data))
		response(&b, string(data))
		dot(&b, string(data))
		fmt.Print(b.String())
		fmt.Println(".")
	}
}
`

// TestStdDifferentialTextproto: net/textproto (M75 T2): Reader over a
// bufio.Reader it owns (lines, continued lines, code lines and
// multi-line responses with errors, dot-encoded blocks, MIME headers
// with continuations, invalid keys and values), Writer.PrintfLine,
// MIMEHeader's methods, CanonicalMIMEHeaderKey, TrimString/TrimBytes,
// Error and ProtocolError, and a Pipeline sequencing goroutines.
func TestStdDifferentialTextproto(t *testing.T) {
	goDiffRun(t, textprotoProg)
}

const textprotoProg = `package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"sort"
	"strings"
	"sync"
)

// with runs f with a Reader over s.
func with(s string, f func(r *textproto.Reader)) {
	sr := strings.NewReader(s)
	f(textproto.NewReader(bufio.NewReader(sr)))
}

func showHeader(h textproto.MIMEHeader, err error) {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %q: %q\n", k, h[k])
	}
	fmt.Println("  err:", err)
}

func lines() {
	with("line 1\r\nline 2\nno end", func(r *textproto.Reader) {
		for i := 0; i < 4; i++ {
			s, err := r.ReadLine()
			fmt.Printf("ReadLine %q %v\n", s, err)
		}
	})
	with("bytes\r\n\r\n", func(r *textproto.Reader) {
		b, err := r.ReadLineBytes()
		fmt.Printf("ReadLineBytes %q %v\n", b, err)
		b, err = r.ReadLineBytes()
		fmt.Printf("ReadLineBytes %q %v %v\n", b, err, b == nil)
		b, err = r.ReadLineBytes()
		fmt.Printf("ReadLineBytes %q %v %v\n", b, err, b == nil)
	})
	long := strings.Repeat("x", 10000)
	with(long+"\r\nshort\n", func(r *textproto.Reader) {
		s, err := r.ReadLine()
		fmt.Println("long", len(s), err)
		s, err = r.ReadLine()
		fmt.Println("after long", s, err)
	})
	with("Line 1\r\n  continued...  \r\n\tmore\r\nLine 2\r\n\r\nLine 3  \n", func(r *textproto.Reader) {
		for i := 0; i < 5; i++ {
			s, err := r.ReadContinuedLine()
			fmt.Printf("ReadContinuedLine %q %v\n", s, err)
		}
	})
	with("a\r\n b\r\n", func(r *textproto.Reader) {
		cb, err := r.ReadContinuedLineBytes()
		fmt.Printf("ReadContinuedLineBytes %q %v\n", cb, err)
	})
}

func codes() {
	for _, tc := range []struct {
		in     string
		expect int
	}{
		{"220 plan9.bell-labs.com ESMTP\r\n", 220},
		{"220 ok\r\n", 2},
		{"220 ok\r\n", 22},
		{"220 ok\r\n", 3},
		{"550 no\r\n", 0},
		{"22\r\n", 0},
		{"abc def\r\n", 0},
		{"099 low\r\n", 0},
		{"230-multi\r\n230 end\r\n", 230},
		{"", 0},
	} {
		expect := tc.expect
		in := tc.in
		with(tc.in, func(r *textproto.Reader) {
			code, msg, err := r.ReadCodeLine(expect)
			fmt.Printf("ReadCodeLine(%q, %d) = %d %q %v\n", in, expect, code, msg, err)
		})
	}
	for _, tc := range []struct {
		in     string
		expect int
	}{
		{"230-Line one\r\n230-Line two\r\n230 Line three\r\n", 230},
		{"230-Line one\r\nfree text\r\n230 done\r\n", 23},
		{"230-Line one\r\n230-Line two\r\n", 230},
		{"530-bad\r\n530 worse\r\n", 2},
		{"200 single\r\n", 200},
		{"200 single\r\n", 500},
	} {
		expect := tc.expect
		in := tc.in
		with(tc.in, func(r *textproto.Reader) {
			code, msg, err := r.ReadResponse(expect)
			fmt.Printf("ReadResponse(%q, %d) = %d %q %v\n", in, expect, code, msg, err)
			var te *textproto.Error
			if errors.As(err, &te) {
				fmt.Println("  Error", te.Code, te.Msg)
			}
		})
	}
	e := &textproto.Error{Code: 451, Msg: "try later"}
	fmt.Println(e.Error(), textproto.ProtocolError("bad").Error())
}

func dots() {
	in := "line1\r\n..dotted\r\n.x\r\nbare\rcr\r\n\r\n.\r\nafter\r\n"
	with(in, func(r *textproto.Reader) {
		b, err := r.ReadDotBytes()
		fmt.Printf("ReadDotBytes %q %v\n", b, err)
		s, err := r.ReadLine()
		fmt.Printf("then %q %v\n", s, err)
	})
	with(in, func(r *textproto.Reader) {
		ls, err := r.ReadDotLines()
		fmt.Printf("ReadDotLines %q %v\n", ls, err)
	})
	with(in, func(r *textproto.Reader) {
		d, err := io.ReadAll(r.DotReader())
		fmt.Printf("DotReader %q %v\n", d, err)
	})
	with("unterminated\r\n", func(r *textproto.Reader) {
		b, err := r.ReadDotBytes()
		fmt.Printf("unterminated %q %v\n", b, err)
	})
	with("unterminated\r\n", func(r *textproto.Reader) {
		ls, err := r.ReadDotLines()
		fmt.Printf("unterminated lines %q %v\n", ls, err)
	})
	with(".\r\n", func(r *textproto.Reader) {
		b, err := r.ReadDotBytes()
		fmt.Printf("empty %q %v %v\n", b, err, b == nil)
	})
	// small reads through the DotReader
	with("abc\r\ndef\r\n.\r\n", func(r *textproto.Reader) {
		dr := r.DotReader()
		buf := make([]byte, 2)
		for {
			n, err := dr.Read(buf)
			fmt.Printf("read %q %v\n", buf[:n], err)
			if err != nil {
				break
			}
		}
	})
}

func headers() {
	for _, in := range []string{
		"My-Key: Value 1\r\nLong-Key: Even\r\n       Longer Value\r\nmy-key: Value 2\r\n\r\nbody",
		"Foo: bar\r\n\r\n",
		"Foo: bar\nBaz:   qux  \n\n",
		"Empty:\r\nAlso-Empty: \r\n\r\n",
		" Leading: space\r\n\r\n",
		"No colon here\r\n\r\n",
		"Bad Key: x\r\n\r\n",
		"Bad\x01Key: x\r\n\r\n",
		"Bad-Value: a\x00b\r\n\r\n",
		"Unterminated: x\r\n",
		"content-type: text/plain\r\nCONTENT-LENGTH: 4\r\nx-forwarded-for: a\r\nX-Forwarded-For: b\r\n\r\n",
		"",
		"\r\n",
		"Key: v\r\n Folded: no-colon\r\n\r\n",
	} {
		fmt.Printf("ReadMIMEHeader(%q)\n", in)
		with(in, func(r *textproto.Reader) {
			h, err := r.ReadMIMEHeader()
			showHeader(h, err)
			rest, _ := r.ReadLine()
			fmt.Printf("  rest %q\n", rest)
		})
	}
}

func mimeHeader() {
	h := textproto.MIMEHeader{}
	h.Add("content-type", "a")
	h.Add("Content-Type", "b")
	h.Set("x-y", "z")
	fmt.Println(h.Get("CONTENT-TYPE"), h.Values("content-type"), h.Get("missing"), h.Values("missing") == nil)
	h.Del("x-Y")
	showHeader(h, nil)
	var nh textproto.MIMEHeader
	fmt.Printf("%q %v\n", nh.Get("a"), nh.Values("a") == nil)
	for _, k := range []string{"accept-encoding", "ACCEPT", "x-forwarded-for", "Content-Md5", "foo bar", "foo\x01", "", "a-b-c", "--a", "user_agent", "ünicode"} {
		fmt.Printf("%q -> %q\n", k, textproto.CanonicalMIMEHeaderKey(k))
	}
	fmt.Printf("%q %q %q\n", textproto.TrimString("  \t a b \r\n"), textproto.TrimBytes([]byte("\n x \n")), textproto.TrimString(""))
}

func writer() {
	var buf bytes.Buffer
	w := textproto.NewWriter(bufio.NewWriter(&buf))
	fmt.Println(w.PrintfLine("HELO %s", "example.com"))
	fmt.Println(w.PrintfLine("%d %s", 250, "ok"))
	fmt.Printf("%q\n", buf.String())
}

func pipeline() {
	var p textproto.Pipeline
	var mu sync.Mutex
	var order []string
	var wg sync.WaitGroup
	ids := make([]uint, 5)
	for i := range ids {
		ids[i] = p.Next()
	}
	for i := len(ids) - 1; i >= 0; i-- {
		id := ids[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.StartRequest(id)
			mu.Lock()
			order = append(order, fmt.Sprint("req", id))
			mu.Unlock()
			p.EndRequest(id)
			p.StartResponse(id)
			mu.Lock()
			order = append(order, fmt.Sprint("resp", id))
			mu.Unlock()
			p.EndResponse(id)
		}()
	}
	wg.Wait()
	reqs, resps := []string{}, []string{}
	for _, s := range order {
		if strings.HasPrefix(s, "req") {
			reqs = append(reqs, s)
		} else {
			resps = append(resps, s)
		}
	}
	fmt.Println(reqs)
	fmt.Println(resps)
}

// bufioExtras: the bufio.Reader methods added for textproto (M75).
func bufioExtras() {
	sr := strings.NewReader("ab\r\ncd\nlong" + strings.Repeat("y", 40) + "\r\nend")
	br := bufio.NewReaderSize(sr, 16)
	for i := 0; i < 8; i++ {
		l, more, err := br.ReadLine()
		fmt.Printf("ReadLine %q %v %v\n", l, more, err)
		if err != nil {
			break
		}
	}
	sr2 := strings.NewReader("a,b,," + strings.Repeat("z", 30) + ",tail")
	br2 := bufio.NewReaderSize(sr2, 16)
	for i := 0; i < 8; i++ {
		s, err := br2.ReadSlice(',')
		fmt.Printf("ReadSlice %q %v\n", s, err)
		if err != nil && err != bufio.ErrBufferFull {
			break
		}
	}
	sr3 := strings.NewReader("x;" + strings.Repeat("w", 40) + ";rest")
	br3 := bufio.NewReaderSize(sr3, 16)
	for i := 0; i < 4; i++ {
		b, err := br3.ReadBytes(';')
		fmt.Printf("ReadBytes %q %v\n", b, err)
		if err != nil {
			break
		}
	}
	sr4 := strings.NewReader(strings.Repeat("0123456789", 5))
	br4 := bufio.NewReaderSize(sr4, 16)
	for _, n := range []int{0, 3, 20, -1, 100} {
		d, err := br4.Discard(n)
		c, _ := br4.ReadByte()
		fmt.Println("Discard", n, d, err, c)
	}
}

func main() {
	bufioExtras()
	lines()
	codes()
	dots()
	headers()
	mimeHeader()
	writer()
	pipeline()
}
`
