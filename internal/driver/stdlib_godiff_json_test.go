package driver_test

import "testing"

// TestStdDifferentialJSONEncode: GBC's encoding/json encoding (M42 T4)
// against Go's, under -leakcheck. "struct": a struct with every field
// kind and tag option, MarshalIndent, an Encoder with SetIndent and
// SetEscapeHTML, Indent and Valid. "values": scalars, floats at the
// format cutoffs, NaN/Inf errors, strings needing escapes and invalid
// UTF-8, nil, empty (non-nil, M65) and non-empty slices and maps,
// int-keyed and unsupported
// maps, Marshaler errors and invalid output, embedded field conflicts
// and promotion, unexported embedded structs, omitempty/omitzero (an
// IsZero method too), ",string", unusual tag names, Number, RawMessage,
// Compact/Indent/HTMLEscape and syntax errors with offsets.
// "marshalers": MarshalJSON on pointer and value receivers, through
// pointers and interfaces, and MarshalText values and map keys.
// Left out (docs/limitations.md): a nil pointer passed as the any argument,
// and pointer-receiver marshalers of values Go cannot address.
func TestStdDifferentialJSONEncode(t *testing.T) {
	t.Run("struct", func(t *testing.T) { goDiffRun(t, jsonEncStruct) })
	t.Run("values", func(t *testing.T) { goDiffRun(t, jsonEncValues) })
	t.Run("marshalers", func(t *testing.T) { goDiffRun(t, jsonEncMarshalers) })
}

const jsonEncStruct = `package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type Inner struct {
	X int ` + "`" + `json:"x"` + "`" + `
	Y string
}

type Base struct {
	ID   int    ` + "`" + `json:"id"` + "`" + `
	Kind string ` + "`" + `json:"kind,omitempty"` + "`" + `
}

type Celsius float64

type Color int

func (c Color) MarshalText() ([]byte, error) {
	return []byte(fmt.Sprintf("color-%d", int(c))), nil
}

type Point struct {
	X, Y int
}

func (p Point) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf("[ %d , %d ]", p.X, p.Y)), nil
}

type Doc struct {
	Base
	Name     string            ` + "`" + `json:"name"` + "`" + `
	Tags     []string          ` + "`" + `json:"tags"` + "`" + `
	Empty    []string          ` + "`" + `json:"empty,omitempty"` + "`" + `
	Nil      []int             ` + "`" + `json:"nil"` + "`" + `
	M        map[string]int    ` + "`" + `json:"m"` + "`" + `
	IM       map[int]bool      ` + "`" + `json:"im"` + "`" + `
	In       Inner             ` + "`" + `json:"inner"` + "`" + `
	P        *Inner            ` + "`" + `json:"p"` + "`" + `
	PN       *Inner            ` + "`" + `json:"pn,omitempty"` + "`" + `
	Any      any               ` + "`" + `json:"any"` + "`" + `
	Temp     Celsius           ` + "`" + `json:"temp"` + "`" + `
	Num      int64             ` + "`" + `json:"num,string"` + "`" + `
	B        []byte            ` + "`" + `json:"b"` + "`" + `
	Arr      [3]uint8          ` + "`" + `json:"arr"` + "`" + `
	HTML     string            ` + "`" + `json:"html"` + "`" + `
	Pt       Point             ` + "`" + `json:"pt"` + "`" + `
	Col      Color             ` + "`" + `json:"col"` + "`" + `
	CM       map[Color]string  ` + "`" + `json:"cm"` + "`" + `
	When     time.Time         ` + "`" + `json:"when"` + "`" + `
	Skip     int               ` + "`" + `json:"-"` + "`" + `
	Dash     int               ` + "`" + `json:"-,"` + "`" + `
	private  int
	F        float64           ` + "`" + `json:"f"` + "`" + `
	Small    float64           ` + "`" + `json:"small"` + "`" + `
	Big      float64           ` + "`" + `json:"big"` + "`" + `
	Z        Inner             ` + "`" + `json:"z,omitzero"` + "`" + `
	NumN     json.Number       ` + "`" + `json:"numn"` + "`" + `
	Raw      json.RawMessage   ` + "`" + `json:"raw"` + "`" + `
	Nested   map[string][]Inner ` + "`" + `json:"nested"` + "`" + `
}

func main() {
	d := Doc{
		Base: Base{ID: 7},
		Name: "doc",
		Tags: []string{"a", "b"},
		M:    map[string]int{"z": 1, "a": 2, "m": 3},
		IM:   map[int]bool{10: true, 2: false},
		In:   Inner{1, "one"},
		P:    &Inner{2, "two"},
		Any:  3.5,
		Temp: 21.5,
		Num:  42,
		B:    []byte("hello"),
		Arr:  [3]uint8{1, 2, 3},
		HTML: "<a href=\"x\">&</a> \t",
		Pt:   Point{1, 2},
		Col:  4,
		CM:   map[Color]string{2: "two", 1: "one"},
		When: time.Date(2024, 1, 2, 3, 4, 5, 6, time.UTC),
		Dash: 5,
		F:    1.5,
		Small: 1e-7,
		Big:  1e21,
		NumN: "12.5e3",
		Raw:  json.RawMessage(` + "`" + `{ "k" : [1, 2] }` + "`" + `),
		Nested: map[string][]Inner{"q": {{3, "three"}}},
	}
	b, err := json.Marshal(d)
	fmt.Println(string(b), err)
	b, err = json.MarshalIndent(Inner{5, "five"}, ">", "  ")
	fmt.Println(string(b), err)
	enc := json.NewEncoder(os.Stdout)
	enc.Encode(Inner{6, "<six>"})
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "\t")
	enc.Encode(map[string]any{"b": 1, "a": []any{"x", 2.5, nil, true}})
	_, err = json.Marshal(map[bool]int{true: 1})
	fmt.Println(err)
	var buf bytes.Buffer
	json.Indent(&buf, []byte(` + "`" + `{"a":[1,2,{}],"b":[]}` + "`" + `), "", " ")
	fmt.Println(buf.String())
	fmt.Println(json.Valid([]byte(` + "`" + `{"a":1}` + "`" + `)), json.Valid([]byte(` + "`" + `{"a":}` + "`" + `)))
}
`

const jsonEncValues = `package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

type Inner struct {
	A int
	B string ` + "`" + `json:"b,omitempty"` + "`" + `
}

type Bad struct{}

func (Bad) MarshalJSON() ([]byte, error) { return []byte("{bad"), nil }

type Fails struct{}

func (Fails) MarshalJSON() ([]byte, error) { return nil, errors.New("boom") }

type Z struct{ N int }

func (z Z) IsZero() bool { return z.N < 0 }

type E1 struct {
	Name string
	X    int ` + "`" + `json:"x"` + "`" + `
}

type E2 struct {
	Name string
	X    int
}

type Embeds struct {
	E1
	E2
	*Inner
	Y int
}

type unexp struct {
	Hidden int
	Shown  int ` + "`" + `json:"shown"` + "`" + `
}

type WithUnexp struct {
	unexp
	Z int
}

type Opt struct {
	S   string         ` + "`" + `json:",omitempty"` + "`" + `
	I   int            ` + "`" + `json:",omitempty"` + "`" + `
	U   uint8          ` + "`" + `json:",omitempty"` + "`" + `
	F   float64        ` + "`" + `json:",omitempty"` + "`" + `
	B   bool           ` + "`" + `json:",omitempty"` + "`" + `
	P   *int           ` + "`" + `json:",omitempty"` + "`" + `
	M   map[string]int ` + "`" + `json:",omitempty"` + "`" + `
	Sl  []int          ` + "`" + `json:",omitempty"` + "`" + `
	A0  [0]int         ` + "`" + `json:",omitempty"` + "`" + `
	A1  [1]int         ` + "`" + `json:",omitempty"` + "`" + `
	St  Inner          ` + "`" + `json:",omitempty"` + "`" + `
	Any any            ` + "`" + `json:",omitempty"` + "`" + `
	ZZ  Z              ` + "`" + `json:",omitzero"` + "`" + `
	ZI  int            ` + "`" + `json:",omitzero"` + "`" + `
	ZS  Inner          ` + "`" + `json:",omitzero"` + "`" + `
	ZP  *Inner         ` + "`" + `json:",omitzero"` + "`" + `
}

type Quoted struct {
	I  int     ` + "`" + `json:",string"` + "`" + `
	F  float64 ` + "`" + `json:",string"` + "`" + `
	B  bool    ` + "`" + `json:",string"` + "`" + `
	S  string  ` + "`" + `json:",string"` + "`" + `
	P  *int    ` + "`" + `json:",string"` + "`" + `
	Sl []int   ` + "`" + `json:",string"` + "`" + `
}

type Names struct {
	A int ` + "`" + `json:"a-b"` + "`" + `
	B int ` + "`" + `json:"a b"` + "`" + `
	C int ` + "`" + `json:"\"q\""` + "`" + `
	D int ` + "`" + `json:"<html>"` + "`" + `
	E int ` + "`" + `json:"ünï"` + "`" + `
	F int ` + "`" + `json:""` + "`" + `
	G int ` + "`" + `json:",omitempty"` + "`" + `
}

type Rec struct {
	V    int
	Next *Rec ` + "`" + `json:",omitempty"` + "`" + `
}

func show(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(string(b))
}

func main() {
	var nv any
	show(nv)
	show(1)
	show(-7)
	show(uint64(math.MaxUint64))
	show(int64(math.MinInt64))
	show(true)
	show("str\x00\x1f\x7f\xff\"\\/ é😀")
	for _, f := range []float64{0, math.Copysign(0, -1), 1, -1.5, 1e20, 1e21, 123456789012345678, 1e-6, 1e-7, 0.000001234, 5e-324, math.MaxFloat64, 3.14159, 100, 1.0 / 3} {
		show(f)
	}
	show(math.NaN())
	show(math.Inf(1))
	show(math.Inf(-1))
	l0 := []int{4}
	m0 := map[string]any{}
	show([]any{1, "a", nil, l0, m0, 2.5})
	var ns []int
	show(ns)
	var nm map[string]int
	show(nm)
	show([0]int{})
	var nb []byte
	show(nb)
	show([]int{})
	show(make([]string, 0))
	show([]byte{})
	show(map[string]int{})
	show([][]int{{}, nil, {1}})
	show(json.RawMessage{})
	show([]byte{0, 255, 1})
	show(map[int64]string{-5: "neg", 3: "three", 10: "ten"})
	show(map[uint8]int{200: 1, 7: 2})
	y1 := []any{1}
	z1 := map[string]any{"y": y1}
	show(map[string]any{"z": z1, "": 0})
	show(map[float64]int{1: 1})
	show(map[[2]int]int{{1, 2}: 3})
	show(Bad{})
	show(Fails{})
	show([]any{Fails{}})
	show(Embeds{E1: E1{"e1", 1}, E2: E2{"e2", 2}, Y: 3})
	show(Embeds{Inner: &Inner{5, "five"}})
	show(WithUnexp{unexp{1, 2}, 3})
	show(Opt{})

	show(Opt{S: "s", I: 1, U: 2, F: 0.5, B: true, P: intp(0), M: map[string]int{}, Sl: []int{}, Any: 0, ZZ: Z{-1}, ZI: 0, ZS: Inner{}, ZP: nil})
	show(Opt{M: map[string]int{"k": 1}, Sl: []int{1}, St: Inner{}, ZZ: Z{0}, ZS: Inner{B: "x"}, ZP: &Inner{}})

	show(Quoted{I: 1, F: 2.5, B: true, S: "s\"<", P: intp(9), Sl: []int{1}})
	show(Quoted{})
	show(Names{1, 2, 3, 4, 5, 6, 7})
	show(Rec{1, &Rec{2, &Rec{3, nil}}})
	show(&Inner{1, "p"})
	show(struct{}{})
	show(struct {
		A []Inner
		M map[string]*Inner
	}{[]Inner{{1, ""}, {2, "x"}}, map[string]*Inner{"n": nil, "v": {3, ""}}})
	show(json.Number("1e3"))
	show(json.Number(""))
	show(json.Number("01"))
	var r0 json.RawMessage
	show(r0)
	r1 := json.RawMessage(` + "`" + `[1,  2]` + "`" + `)
	show(r1)
	r2 := json.RawMessage(` + "`" + `{` + "`" + `)
	show(r2)

	a2 := []int{1}
	b2 := map[string]int{}
	d2 := map[string]int{"d": 1}
	c2 := []any{1, d2}
	b, err := json.MarshalIndent(map[string]any{"a": a2, "b": b2, "c": c2}, "# ", "\t")
	fmt.Println(string(b), err)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.Encode(1)
	enc.Encode("<&>")
	enc.SetEscapeHTML(false)
	enc.Encode("<&>")
	enc.Encode(Opt{})
	fmt.Print(buf.String())
	fmt.Println(enc.Encode(math.NaN()))

	buf.Reset()
	fmt.Println(json.Compact(&buf, []byte(" { \"a\" : [ 1 , 2 ] , \"<\" : \" \" } ")), buf.String())
	buf.Reset()
	fmt.Println(json.Compact(&buf, []byte(` + "`" + `{"a":}` + "`" + `)), buf.Len())
	buf.Reset()
	fmt.Println(json.Indent(&buf, []byte(` + "`" + `[1,` + "`" + `), "", " "), buf.Len())
	buf.Reset()
	json.HTMLEscape(&buf, []byte(` + "`" + `{"h":"<b>&amp;</b> "}` + "`" + `))
	fmt.Println(buf.String())
	for _, s := range []string{` + "`" + `` + "`" + `, ` + "`" + ` ` + "`" + `, ` + "`" + `1` + "`" + `, ` + "`" + `-` + "`" + `, ` + "`" + `-0` + "`" + `, ` + "`" + `01` + "`" + `, ` + "`" + `1.` + "`" + `, ` + "`" + `1.5e` + "`" + `, ` + "`" + `1e+5` + "`" + `, ` + "`" + `"\u12"` + "`" + `, ` + "`" + `"\ud800"` + "`" + `, ` + "`" + `[1,]` + "`" + `, ` + "`" + `{"a" 1}` + "`" + `, ` + "`" + `{"a":1,}` + "`" + `, ` + "`" + `nul` + "`" + `, ` + "`" + `true false` + "`" + `, ` + "`" + `"a` + "`" + ` + "\x01" + ` + "`" + `"` + "`" + `, strings.Repeat("[", 10001) + strings.Repeat("]", 10001)} {
		var sb strings.Builder
		sb.WriteString(fmt.Sprint(json.Valid([]byte(s))))
		err := json.Compact(&buf, []byte(s))
		if err != nil {
			var se *json.SyntaxError
			if errors.As(err, &se) {
				sb.WriteString(fmt.Sprint(" ", se.Offset))
			}
			sb.WriteString(" " + err.Error())
		}
		fmt.Println(sb.String())
	}
}

func intp(i int) *int {
	p := new(int)
	*p = i
	return p
}
`

const jsonEncMarshalers = `package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type PtrM struct{ N int }

func (p *PtrM) MarshalJSON() ([]byte, error) { return []byte(fmt.Sprint(p.N * 10)), nil }

type ValM struct{ N int }

func (v ValM) MarshalJSON() ([]byte, error) { return []byte(fmt.Sprint(` + "`" + `"v` + "`" + `, v.N, ` + "`" + `"` + "`" + `)), nil }

type Up string

func (u Up) MarshalText() ([]byte, error) { return []byte(strings.ToUpper(string(u))), nil }

type Holder struct {
	P   PtrM
	PP  *PtrM
	V   ValM
	VP  *ValM
	Any any
	U   Up
	UM  map[Up]int
	US  []Up
}

func show(v any) {
	b, err := json.Marshal(v)
	fmt.Println(string(b), err)
}

func main() {
	h := Holder{P: PtrM{1}, PP: &PtrM{2}, V: ValM{3}, VP: &ValM{4}, Any: ValM{5}, U: "up", UM: map[Up]int{"b": 1, "a": 2}, US: []Up{"x"}}
	show(&h)
	p := &PtrM{7}
	show(p)
	v := ValM{8}
	show(v)
}
`
