package driver

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// timeParseProg answers one query per line, "<hex layout> <hex value>",
// with Parse's and ParseInLocation(New York)'s results on one line. It
// runs with TZ=UTC; Go's side uses ParseInLocation(UTC) for Parse.
const timeParseProg = `package main

import (
	"bufio"
	"fmt"
	"os"
	"time"
)

func unhex(s ref[string], i, j int) string {
	var b []byte
	for k := i; k+1 < j; k += 2 {
		b = append(b, nib((*s)[k])<<4|nib((*s)[k+1]))
	}
	return string(b)
}

func nib(c byte) byte {
	if c >= 'a' {
		return c - 'a' + 10
	}
	return c - '0'
}

func result(t time.Time, err error) string {
	if err != nil {
		return "err: " + err.Error()
	}
	return fmt.Sprint(t, t.Unix(), t.Nanosecond())
}

func main() {
	ny, _ := time.LoadLocation(&"America/New_York")
	sc := bufio.NewScanner(&os.Stdin)
	for sc.Scan() {
		line := sc.Text()
		sp := 0
		for sp < len(line) && line[sp] != ' ' {
			sp++
		}
		layout := unhex(&line, 0, sp)
		value := unhex(&line, sp+1, len(line))
		a := result(time.Parse(&layout, &value))
		b := result(time.ParseInLocation(&layout, &value, ny))
		fmt.Println(a, "|", b)
	}
}
`

// timeParseServer is one running timeParseProg per test process.
var timeParseServer struct {
	once sync.Once
	err  error
	mu   sync.Mutex
	in   io.Writer
	out  *bufio.Reader
}

func timeParseQuery(t testing.TB, dir, layout, value string) string {
	s := &timeParseServer
	s.once.Do(func() {
		res := CompileSource("timeparse.go", []byte(timeParseProg))
		if !res.OK() {
			s.err = fmt.Errorf("compile errors:\n%s", res.Diags.String())
			return
		}
		exe := filepath.Join(dir, "timeparse")
		if s.err = BuildBinary(res.Out, exe, BuildOptions{LeakCheck: true, Opt: "-O1"}); s.err != nil {
			return
		}
		cmd := exec.Command(exe)
		cmd.Env = append(cmd.Environ(), "TZ=UTC")
		in, err := cmd.StdinPipe()
		if err != nil {
			s.err = err
			return
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			s.err = err
			return
		}
		if s.err = cmd.Start(); s.err != nil {
			return
		}
		s.in, s.out = in, bufio.NewReader(out)
	})
	if s.err != nil {
		t.Fatal(s.err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fmt.Fprintf(s.in, "%s %s\n", hex.EncodeToString([]byte(layout)), hex.EncodeToString([]byte(value)))
	line, err := s.out.ReadString('\n')
	if err != nil {
		t.Fatalf("time parse program: %v (layout %q, value %q)", err, layout, value)
	}
	return strings.TrimSuffix(line, "\n")
}

// FuzzTimeParse compares GBC's time.Parse and ParseInLocation (results
// and error messages) with Go's for arbitrary layouts and values (M39
// T3). Without -fuzz it checks the seeds.
func FuzzTimeParse(f *testing.F) {
	for _, l := range timeLayouts {
		f.Add(l, time.Unix(1136239445, 123456789).UTC().Format(l))
		f.Add(l, time.Unix(1710054000, 5).In(time.FixedZone("ABC", -3600*5-1800)).Format(l))
	}
	f.Add("2006-01-02 MST", "2024-07-04 EDT")
	f.Add("Z07:00", "+24:61")
	f.Add("_2 __2 002", " 1  12 366")
	f.Add("15:04:05", "12:30:45,123456789123")
	f.Add("MST", "GMT-7")
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		f.Skip(err)
	}
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, layout, value string) {
		if len(layout) > 200 || len(value) > 200 {
			return
		}
		res := func(tm time.Time, err error) string {
			if err != nil {
				return "err: " + err.Error()
			}
			return fmt.Sprint(tm, tm.Unix(), tm.Nanosecond())
		}
		a := res(time.ParseInLocation(layout, value, time.UTC))
		b := res(time.ParseInLocation(layout, value, ny))
		want := a + " | " + b
		if got := timeParseQuery(t, dir, layout, value); got != want {
			t.Fatalf("layout %q value %q:\n gbc: %s\n go:  %s", layout, value, got, want)
		}
	})
}
