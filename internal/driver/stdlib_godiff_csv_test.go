package driver_test

import (
	"bytes"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// TestStdDifferentialCSV: encoding/csv (M70 T5), lowered from Go's
// source with the Reader and Writer buffering the caller's reader and
// writer themselves. 22 inputs under four option sets (Comma, Comment,
// FieldsPerRecord, LazyQuotes, TrimLeadingSpace, ReuseRecord): records,
// FieldPos, InputOffset and ParseError fields and texts; ReadAll, an
// invalid delimiter, 10000-byte fields, one-byte, data-with-EOF and
// timeout readers; Writer quoting, UseCRLF, WriteAll, a 47 KB output
// past the buffer, invalid delimiters, ParseError.Error/Unwrap.
func TestStdDifferentialCSV(t *testing.T) {
	goDiffRun(t, csvDiffProg)
}

const csvDiffProg = `package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing/iotest"
)

type opts struct {
	comma, comment    rune
	fields            int
	lazy, trim, reuse bool
}

func readAll(in string, o opts) {
	r := csv.NewReader(strings.NewReader(in))
	if o.comma != 0 {
		r.Comma = o.comma
	}
	r.Comment = o.comment
	r.FieldsPerRecord = o.fields
	r.LazyQuotes = o.lazy
	r.TrimLeadingSpace = o.trim
	r.ReuseRecord = o.reuse
	for i := 0; ; i++ {
		rec, err := r.Read()
		if err == io.EOF {
			fmt.Println("EOF", r.InputOffset())
			return
		}
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			fmt.Printf("perr %d %d %d %v | %v\n", pe.StartLine, pe.Line, pe.Column, pe.Err, err)
		} else if err != nil {
			fmt.Println("err", err)
		}
		if len(rec) > 0 {
			line, col := r.FieldPos(len(rec) - 1)
			fmt.Printf("%q %d:%d off=%d\n", rec, line, col, r.InputOffset())
		} else {
			fmt.Printf("%q off=%d\n", rec, r.InputOffset())
		}
		if err != nil && !errors.Is(err, csv.ErrFieldCount) {
			return
		}
		if i > 50 {
			return
		}
	}
}

func main() {
	ins := []string{
		"a,b,c\n1,2,3\n",
		"a,b,c\r\n1,2,3\r\n",
		"\"quoted, comma\",\"with \"\"quotes\"\"\",plain\n",
		"\"multi\nline\",x\n",
		"a,\"b\nc\"d,e\n",
		"a\"b,c\n",
		"\"a\"b,c\n",
		"\"unterminated\n",
		"a,b\nc\n",
		"  a,  b\n",
		"# comment\na,b\n#x,y\n",
		"a;b;c\n",
		"\n\na,b\n\n",
		"x,\"\"\n",
		"a,b,c",
		"\"a\r\nb\",c\r\n",
		"héllo,wörld,\"ü\"\n",
		"a,\"b\"   \n",
		"\"\"\"\"\n",
		"a\tb\tc\n",
		"",
		",,\n",
	}
	for i, in := range ins {
		fmt.Printf("== %d %q\n", i, in)
		readAll(in, opts{})
		readAll(in, opts{lazy: true, trim: true, reuse: true})
		readAll(in, opts{comma: ';', comment: '#', fields: -1})
		readAll(in, opts{fields: 2})
	}
	readAll("a\tb\n", opts{comma: '\t'})
	r := csv.NewReader(strings.NewReader("a,b\n\"c\",d\n"))
	all, err := r.ReadAll()
	fmt.Printf("%q %v\n", all, err)
	r = csv.NewReader(strings.NewReader("a,b\n\"c,d\n"))
	all, err = r.ReadAll()
	fmt.Printf("%q %v\n", all, err)
	r = csv.NewReader(strings.NewReader("a,b"))
	r.Comma = '"'
	_, err = r.Read()
	fmt.Println(err)

	long := strings.Repeat("x", 10000)
	r = csv.NewReader(strings.NewReader(long + ",\"" + long + "\n" + long + "\"\n" + "a,b\n"))
	all, err = r.ReadAll()
	fmt.Println(len(all), len(all[0]), len(all[0][0]), len(all[0][1]), all[1], err, r.InputOffset())
	r = csv.NewReader(iotest.OneByteReader(strings.NewReader("a,\"b\nc\"\r\nd,e")))
	all, err = r.ReadAll()
	fmt.Printf("%q %v\n", all, err)
	r = csv.NewReader(iotest.DataErrReader(strings.NewReader("a,b\nc,d")))
	all, err = r.ReadAll()
	fmt.Printf("%q %v\n", all, err)
	r = csv.NewReader(iotest.TimeoutReader(strings.NewReader("a,b\nc,d\n")))
	rec, err := r.Read()
	fmt.Printf("%q %v\n", rec, err)
	rec, err = r.Read()
	fmt.Printf("%q %v\n", rec, err)

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for i := 0; i < 300; i++ {
		w.Write([]string{long[:i], "q\"", "n"})
	}
	w.Flush()
	fmt.Println(buf.Len(), w.Error())
	buf.Reset()
	recs := [][]string{{"a", "b c", "d,e"}, {"\"q\"", "", " lead"}, {"multi\nline", "cr\rx", "#hash"}, {""}, {"x"}, {"\\.", "tab\t"}}
	for _, rec := range recs {
		if err := w.Write(rec); err != nil {
			fmt.Println(err)
		}
	}
	w.Flush()
	fmt.Printf("%q %v\n", buf.String(), w.Error())
	buf.Reset()
	w = csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true
	fmt.Println(w.WriteAll(recs))
	fmt.Printf("%q\n", buf.String())
	buf.Reset()
	w = csv.NewWriter(&buf)
	w.Comma = '\n'
	fmt.Println(w.Write([]string{"a"}))
	pe := &csv.ParseError{StartLine: 1, Line: 2, Column: 3, Err: csv.ErrQuote}
	fmt.Println(pe.Error(), pe.Unwrap() == csv.ErrQuote)
	pe = &csv.ParseError{StartLine: 2, Line: 2, Column: 1, Err: csv.ErrFieldCount}
	fmt.Println(pe.Error())
	fmt.Println(csv.ErrBareQuote, csv.ErrTrailingComma)
}
`

// csvProg answers one hex-encoded input per line: its records under
// Go's defaults, under LazyQuotes with TrimLeadingSpace and ';' with
// '#' comments, then the default records written back by a Writer.
const csvProg = `package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

func dump(in string, lazy bool, comma, comment rune) [][]string {
	r := csv.NewReader(strings.NewReader(in))
	r.LazyQuotes = lazy
	r.TrimLeadingSpace = lazy
	r.FieldsPerRecord = -1
	if comma != 0 {
		r.Comma = comma
		r.Comment = comment
	}
	var recs [][]string
	for {
		rec, err := r.Read()
		if err != nil {
			fmt.Println(err, r.InputOffset())
			return recs
		}
		line, col := r.FieldPos(len(rec) - 1)
		fmt.Printf("%q %d %d %d\n", rec, line, col, r.InputOffset())
		recs = append(recs, rec)
	}
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println(err)
			fmt.Println(".")
			continue
		}
		in := string(data)
		recs := dump(in, false, 0, 0)
		dump(in, true, 0, 0)
		dump(in, false, ';', '#')
		var b bytes.Buffer
		w := csv.NewWriter(&b)
		fmt.Println(w.WriteAll(recs))
		fmt.Printf("%q\n", b.String())
		fmt.Println(".")
	}
}
`

func goCSVDump(s *strings.Builder, in string, lazy bool, comma, comment rune) [][]string {
	r := csv.NewReader(strings.NewReader(in))
	r.LazyQuotes = lazy
	r.TrimLeadingSpace = lazy
	r.FieldsPerRecord = -1
	if comma != 0 {
		r.Comma = comma
		r.Comment = comment
	}
	var recs [][]string
	for {
		rec, err := r.Read()
		if err != nil {
			fmt.Fprintln(s, err, r.InputOffset())
			return recs
		}
		line, col := r.FieldPos(len(rec) - 1)
		fmt.Fprintf(s, "%q %d %d %d\n", rec, line, col, r.InputOffset())
		recs = append(recs, rec)
	}
}

func goCSVAnswer(data []byte) string {
	var s strings.Builder
	in := string(data)
	recs := goCSVDump(&s, in, false, 0, 0)
	goCSVDump(&s, in, true, 0, 0)
	goCSVDump(&s, in, false, ';', '#')
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	fmt.Fprintln(&s, w.WriteAll(recs))
	fmt.Fprintf(&s, "%q\n", b.String())
	return s.String()
}

// FuzzCSV: encoding/csv's Reader (defaults, LazyQuotes with
// TrimLeadingSpace, ';' with '#' comments: records, FieldPos,
// InputOffset, errors) and Writer over arbitrary input against Go's
// package, one GBC process for the whole run (M70 T5). go test
// ./internal/driver -run '^$' -fuzz FuzzCSV.
func FuzzCSV(f *testing.F) {
	for _, s := range []string{"", "a,b\n", "\"a\"\"b\",c\r\n", "\"x\ny\",z", "a\"b", "#c\nd;e\n", " a, \"b\" ,c\n", "\"unterminated", ",,\n\n"} {
		f.Add([]byte(s))
	}
	c := startCoproc(f, "csv", csvProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		got := c.ask(t, hex.EncodeToString(data))
		if want := goCSVAnswer(data); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}
