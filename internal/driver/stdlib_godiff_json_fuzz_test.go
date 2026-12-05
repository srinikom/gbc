package driver_test

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// jsonFuzzProg decodes each input (a hex line) into a struct, a generic
// map, a slice and a number, printing the errors and the values, and
// whether the input is valid JSON.
const jsonFuzzProg = `package main

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
)

type Inner struct {
	A int    ` + "`json:\"a\"`" + `
	B string ` + "`json:\"b,omitempty\"`" + `
}

type S struct {
	Name  string            ` + "`json:\"name\"`" + `
	N     int16             ` + "`json:\"n\"`" + `
	U     uint8             ` + "`json:\"u\"`" + `
	F     float64           ` + "`json:\"f\"`" + `
	OK    bool              ` + "`json:\"ok\"`" + `
	Q     int               ` + "`json:\"q,string\"`" + `
	Tags  []string          ` + "`json:\"tags\"`" + `
	Arr   [2]int            ` + "`json:\"arr\"`" + `
	M     map[string]int    ` + "`json:\"m\"`" + `
	IM    map[int8]bool     ` + "`json:\"im\"`" + `
	In    Inner             ` + "`json:\"in\"`" + `
	P     *Inner            ` + "`json:\"p\"`" + `
	List  []Inner           ` + "`json:\"list\"`" + `
	Any   any               ` + "`json:\"any\"`" + `
	Bytes []byte            ` + "`json:\"bytes\"`" + `
	Num   json.Number       ` + "`json:\"num\"`" + `
	Raw   json.RawMessage   ` + "`json:\"raw\"`" + `
}

func answer(data []byte) {
	fmt.Println(json.Valid(data))
	var s S
	err := json.Unmarshal(data, &s)
	//gbc:take
	p := s.P // printed apart: Go prints a pointer's address
	s.P = nil
	fmt.Printf("%v\n%+v\n", err, s)
	if p != nil {
		fmt.Printf("%+v\n", *p)
	}
	fmt.Println(string(s.Raw))
	var m map[string]any
	err = json.Unmarshal(data, &m)
	fmt.Printf("%v\n%v\n", err, m)
	var xs []float64
	err = json.Unmarshal(data, &xs)
	fmt.Printf("%v\n%v\n", err, xs)
	var n int64
	err = json.Unmarshal(data, &n)
	fmt.Printf("%v\n%v\n", err, n)
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println(err)
			fmt.Println(".")
			continue
		}
		answer(data)
		fmt.Println(".")
	}
}
`

type jfInner struct {
	A int    `json:"a"`
	B string `json:"b,omitempty"`
}

type jfS struct {
	Name  string          `json:"name"`
	N     int16           `json:"n"`
	U     uint8           `json:"u"`
	F     float64         `json:"f"`
	OK    bool            `json:"ok"`
	Q     int             `json:"q,string"`
	Tags  []string        `json:"tags"`
	Arr   [2]int          `json:"arr"`
	M     map[string]int  `json:"m"`
	IM    map[int8]bool   `json:"im"`
	In    jfInner         `json:"in"`
	P     *jfInner        `json:"p"`
	List  []jfInner       `json:"list"`
	Any   any             `json:"any"`
	Bytes []byte          `json:"bytes"`
	Num   json.Number     `json:"num"`
	Raw   json.RawMessage `json:"raw"`
}

func goJSONAnswer(data []byte) string {
	var b strings.Builder
	fmt.Fprintln(&b, json.Valid(data))
	var s jfS
	err := json.Unmarshal(data, &s)
	// the type names differ: the program's are main.S and main.Inner
	es := fmt.Sprint(err)
	es = strings.ReplaceAll(es, "driver_test.jfS", "main.S")
	es = strings.ReplaceAll(es, "driver_test.jfInner", "main.Inner")
	es = strings.ReplaceAll(es, "Go struct field jfS.", "Go struct field S.")
	es = strings.ReplaceAll(es, "Go struct field jfInner.", "Go struct field Inner.")
	p := s.P
	s.P = nil
	fmt.Fprintf(&b, "%v\n%+v\n", es, s)
	if p != nil {
		fmt.Fprintf(&b, "%+v\n", *p)
	}
	fmt.Fprintln(&b, string(s.Raw))
	var m map[string]any
	err = json.Unmarshal(data, &m)
	fmt.Fprintf(&b, "%v\n%v\n", err, m)
	var xs []float64
	err = json.Unmarshal(data, &xs)
	fmt.Fprintf(&b, "%v\n%v\n", err, xs)
	var n int64
	err = json.Unmarshal(data, &n)
	fmt.Fprintf(&b, "%v\n%v\n", err, n)
	return b.String()
}

// FuzzJSONUnmarshal: decoding arbitrary bytes with GBC's encoding/json
// (into a struct with most field kinds, a generic map, a slice and an
// integer) gives Go's values and errors (M42 T5). make fuzz runs
// FuzzCompile; run this one with go test ./internal/driver -run '^$'
// -fuzz FuzzJSONUnmarshal.
func FuzzJSONUnmarshal(f *testing.F) {
	for _, s := range []string{
		``, `null`, `1`, `-0.5e3`, `"s"`, `[1, 2.5, -3]`, `{}`, `[]`, `{"a": 1}`,
		`{"name": "x", "n": -300, "u": 255, "f": 1e3, "ok": true, "q": "7"}`,
		`{"tags": ["a", "b"], "arr": [1, 2, 3], "m": {"k": 1}, "im": {"-5": true}}`,
		`{"in": {"a": 1, "b": "c"}, "p": {"a": 2}, "list": [{"a": 3}, {}], "any": [1, {"x": null}]}`,
		`{"bytes": "aGk=", "num": 12.5, "raw": {"r": [1]}, "NAME": "upper", "Name": "mixed"}`,
		`{"n": "x", "u": -1, "q": 7, "tags": "t", "p": null, "any": "\u00e9\ud83d\ude00"}`,
		`{"a" 1}`, `[1,]`, `{"x": tru}`, "\"\xff\"", `"\ud800"`, `{"m": {"k": 1.5}}`,
	} {
		f.Add([]byte(s))
	}
	// built before fuzzing: the fuzzer treats an input taking more
	// than 10 s (the build) as a hang
	c := startCoproc(f, "json", jsonFuzzProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		got := c.ask(t, hex.EncodeToString(data))
		if want := goJSONAnswer(data); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}
