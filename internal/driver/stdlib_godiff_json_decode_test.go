package driver_test

import "testing"

// TestStdDifferentialJSONDecode: GBC's encoding/json decoding (M42 T5)
// against Go's, under -leakcheck. "struct": a struct with every field
// kind and tag option (embedded, maps with string and int keys, boxes,
// any, []byte as base64, ",string", time.Time, Number, "-"), case-
// insensitive keys, type errors with their field context, syntax
// errors, slice reuse and truncation, [] and {} decoded to empty
// non-nil values (M65), and a Decoder over a stream with
// DisallowUnknownFields and UseNumber. "unmarshalers": UnmarshalJSON
// and UnmarshalText (also as map values), boxes of boxes, slices of
// boxes, null, ",string" misuse, RawMessage, embedded boxes, existing
// map entries and slice elements, UnmarshalTypeError and SyntaxError
// fields. "values": integer and float ranges, unicode escapes and
// invalid UTF-8, fixed arrays, int- and uint-keyed maps, duplicate
// keys, every syntax error position, generic values and a Decoder's
// More and InputOffset across reads.
// Left out (docs/limitations.md): decoding through a top-level any
// variable (GBC decodes into the value it holds; Go replaces it) and
// into an any holding a pointer.
func TestStdDifferentialJSONDecode(t *testing.T) {
	t.Run("struct", func(t *testing.T) { goDiffRun(t, jsonDecStruct) })
	t.Run("unmarshalers", func(t *testing.T) { goDiffRun(t, jsonDecUnmarshalers) })
	t.Run("values", func(t *testing.T) { goDiffRun(t, jsonDecValues) })
}

const jsonDecStruct = `package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Inner struct {
	X int    ` + "`" + `json:"x"` + "`" + `
	Y string ` + "`" + `json:"y,omitempty"` + "`" + `
}

type Base struct {
	ID int ` + "`" + `json:"id"` + "`" + `
}

type Doc struct {
	Base
	Name    string            ` + "`" + `json:"name"` + "`" + `
	Age     int8              ` + "`" + `json:"age"` + "`" + `
	U       uint16            ` + "`" + `json:"u"` + "`" + `
	F       float64           ` + "`" + `json:"f"` + "`" + `
	OK      bool              ` + "`" + `json:"ok"` + "`" + `
	Tags    []string          ` + "`" + `json:"tags"` + "`" + `
	Arr     [3]int            ` + "`" + `json:"arr"` + "`" + `
	M       map[string]int    ` + "`" + `json:"m"` + "`" + `
	IM      map[int]string    ` + "`" + `json:"im"` + "`" + `
	In      Inner             ` + "`" + `json:"in"` + "`" + `
	P       *Inner            ` + "`" + `json:"p"` + "`" + `
	Any     any               ` + "`" + `json:"any"` + "`" + `
	Bytes   []byte            ` + "`" + `json:"bytes"` + "`" + `
	Num     int               ` + "`" + `json:"num,string"` + "`" + `
	When    time.Time         ` + "`" + `json:"when"` + "`" + `
	Nested  map[string][]Inner ` + "`" + `json:"nested"` + "`" + `
	NumN    json.Number       ` + "`" + `json:"numn"` + "`" + `
	Skip    int               ` + "`" + `json:"-"` + "`" + `
	private int
}

func main() {
	src := ` + "`" + `{"id": 7, "name": "doc", "age": 12, "u": 65535, "f": 1.5e3, "ok": true,
	"tags": ["a", "bé\n"], "arr": [1, 2], "m": {"z": 1, "a": 2}, "im": {"10": "ten", "-2": "neg"},
	"in": {"x": 1, "y": "one", "extra": [1, {"q": null}]}, "p": {"x": 2}, "any": {"k": [1, "s", true, null, {"n": 2.5}]},
	"bytes": "aGVsbG8=", "num": "42", "when": "2024-01-02T03:04:05Z", "nested": {"q": [{"x": 3}]},
	"numn": 12.5, "Skip": 9, "private": 3, "NAME": "upper"}` + "`" + `
	var d Doc
	err := json.Unmarshal([]byte(src), &d)
	fmt.Println(err)
	fmt.Println(d.ID, d.Name, d.Age, d.U, d.F, d.OK, d.Tags, d.Arr, d.M, d.IM, d.In, d.P.X, d.Bytes, d.Num, d.When.Year(), d.Nested, d.NumN, d.Skip, d.private)
	b, _ := json.Marshal(d.Any)
	fmt.Println(string(b))

	// errors
	var d2 Doc
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"age": 300, "name": 5, "tags": "x", "ok": "no", "in": {"x": "s"}}` + "`" + `), &d2), d2.Age, d2.Name)
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"age": 1,}` + "`" + `), &d2))
	fmt.Println(json.Unmarshal([]byte(` + "`" + `[1, 2` + "`" + `), &d2))
	var xs []int
	fmt.Println(json.Unmarshal([]byte(` + "`" + `[1, 2, 3]` + "`" + `), &xs), xs)
	fmt.Println(json.Unmarshal([]byte(` + "`" + `[4]` + "`" + `), &xs), xs)
	fmt.Println(json.Unmarshal([]byte(` + "`" + `null` + "`" + `), &xs), xs == nil)
	fmt.Println(json.Unmarshal([]byte(` + "`" + `[]` + "`" + `), &xs), xs == nil, len(xs))
	var es map[string][]string
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{}` + "`" + `), &es), es == nil, len(es))
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"a": [], "b": ["x"]}` + "`" + `), &es), es["a"] == nil, es["b"])
	var m map[string]any
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"a": 1, "b": [true]}` + "`" + `), &m), len(m), m["a"])
	var a any = map[string]any{}
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"k": [1, "x"]}` + "`" + `), &a))
	b, _ = json.Marshal(a)
	fmt.Println(string(b))
	var f float64
	fmt.Println(json.Unmarshal([]byte(` + "`" + `"x"` + "`" + `), &f), f)
	var s string
	fmt.Println(json.Unmarshal([]byte(` + "`" + ` "a\"b" ` + "`" + `), &s), s)
	var u8 uint8
	fmt.Println(json.Unmarshal([]byte(` + "`" + `-1` + "`" + `), &u8), u8)

	dec := json.NewDecoder(strings.NewReader(` + "`" + `{"x": 1} {"x": 2, "y": "b"}
	[1,2] ` + "`" + `))
	for i := 0; i < 2; i++ {
		var in Inner
		err := dec.Decode(&in)
		fmt.Println(in, err)
	}
	var arr []int
	fmt.Println(dec.Decode(&arr), arr, dec.More())
	var in Inner
	fmt.Println(dec.Decode(&in))
	dec2 := json.NewDecoder(strings.NewReader(` + "`" + `{"x": 1, "zz": 2}` + "`" + `))
	dec2.DisallowUnknownFields()
	fmt.Println(dec2.Decode(&in))
	dec3 := json.NewDecoder(strings.NewReader(` + "`" + `{"n": 12345678901234567890}` + "`" + `))
	dec3.UseNumber()
	var mm map[string]any
	fmt.Println(dec3.Decode(&mm), mm["n"])
}
`

const jsonDecUnmarshalers = `package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type Celsius struct {
	Deg float64
}

func (c *Celsius) UnmarshalJSON(b []byte) error {
	s := strings.TrimSuffix(strings.Trim(string(b), ` + "`" + `"` + "`" + `), "C")
	var f float64
	if err := json.Unmarshal([]byte(s), &f); err != nil {
		return err
	}
	c.Deg = f
	return nil
}

type Color struct {
	R, G, B uint8
}

func (c *Color) UnmarshalText(b []byte) error {
	if len(b) != 7 || b[0] != '#' {
		return errors.New("bad color " + string(b))
	}
	var v [3]uint8
	for i := 0; i < 3; i++ {
		var n uint8
		for _, ch := range b[1+2*i : 3+2*i] {
			n *= 16
			switch {
			case ch >= '0' && ch <= '9':
				n += uint8(ch - '0')
			case ch >= 'a' && ch <= 'f':
				n += uint8(ch-'a') + 10
			}
		}
		v[i] = n
	}
	c.R, c.G, c.B = v[0], v[1], v[2]
	return nil
}

type Namer interface {
	Name() string
}

type Point struct {
	X, Y int
}

type Emb struct {
	*Point
	Name string
}

type Opts struct {
	Temp   Celsius          ` + "`" + `json:"temp"` + "`" + `
	Color  Color            ` + "`" + `json:"color"` + "`" + `
	Colors map[string]Color ` + "`" + `json:"colors"` + "`" + `
	PP     **Point          ` + "`" + `json:"pp"` + "`" + `
	Ptrs   []*Point         ` + "`" + `json:"ptrs"` + "`" + `
	Q      bool             ` + "`" + `json:",string"` + "`" + `
	F      float64          ` + "`" + `json:"f,string"` + "`" + `
	S      string           ` + "`" + `json:"s,string"` + "`" + `
	U8     map[uint8]int    ` + "`" + `json:"u8"` + "`" + `
	Arr    [2]Point         ` + "`" + `json:"arr"` + "`" + `
	Raw    json.RawMessage  ` + "`" + `json:"raw"` + "`" + `
	Iface  Namer            ` + "`" + `json:"iface"` + "`" + `
}

func main() {
	var o Opts
	err := json.Unmarshal([]byte(` + "`" + `{"temp": "21.5C", "color": "#ff8000", "colors": {"a": "#000001"},
		"pp": {"X": 3}, "ptrs": [{"X": 1}, null, {"Y": 2}], "Q": "true", "f": "2.5", "s": "\"q\"",
		"u8": {"7": 1, "255": 2}, "arr": [{"X": 9}], "raw": {"a": [1, 2]}}` + "`" + `), &o)
	fmt.Println(err)
	fmt.Println(o.Temp.Deg, o.Color, o.Colors, (**o.PP).X, len(o.Ptrs), *o.Ptrs[0], o.Ptrs[1] == nil, *o.Ptrs[2], o.Q, o.F, o.S, o.U8, o.Arr, string(o.Raw))

	var o2 Opts
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"color": "nope"}` + "`" + `), &o2))
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"color": 5}` + "`" + `), &o2))
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"u8": {"256": 1}}` + "`" + `), &o2))
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"Q": true}` + "`" + `), &o2))
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"f": "x"}` + "`" + `), &o2))
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"iface": 1}` + "`" + `), &o2))
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"pp": null, "ptrs": null}` + "`" + `), &o2), o2.PP == nil, o2.Ptrs == nil)
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"temp": "xC"}` + "`" + `), &o2))

	var e Emb
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"X": 5, "Y": 6, "Name": "n"}` + "`" + `), &e), e.X, e.Y, e.Name)

	// reuse: existing map entries replaced, slice elements reused
	m := map[string]Point{"a": {1, 1}, "b": {2, 2}}
	fmt.Println(json.Unmarshal([]byte(` + "`" + `{"a": {"Y": 5}}` + "`" + `), &m), m)
	ps := []Point{{1, 1}, {2, 2}, {3, 3}}
	fmt.Println(json.Unmarshal([]byte(` + "`" + `[{"Y": 7}, {}]` + "`" + `), &ps), ps)
	var arr [2]int
	fmt.Println(json.Unmarshal([]byte(` + "`" + `[1, 2, 3]` + "`" + `), &arr), arr)
	var ifs []any
	fmt.Println(json.Unmarshal([]byte(` + "`" + `[1.5, "a", {"b": null}, []]` + "`" + `), &ifs), len(ifs))
	err = json.Unmarshal([]byte(` + "`" + `{"arr": [{"X": "s"}]}` + "`" + `), &o2)
	var ute *json.UnmarshalTypeError
	if errors.As(err, &ute) {
		fmt.Println(ute.Value, ute.Offset, ute.Struct, ute.Field)
	}
	err = json.Unmarshal([]byte(` + "`" + `{"a" 1}` + "`" + `), &m)
	var se *json.SyntaxError
	if errors.As(err, &se) {
		fmt.Println(se.Offset, se)
	}
	fmt.Println(json.Valid([]byte(` + "`" + `{}` + "`" + `)), json.Valid([]byte(` + "`" + `{` + "`" + `)))
}
`

const jsonDecValues = `package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type K struct {
	Kelvin int    ` + "`" + `json:"k"` + "`" + `
	Name   string ` + "`" + `json:"Name"` + "`" + `
	ID     int64
	Small  int8
	Big    uint64
	F32    float64
	Flag   bool
	Arr    [2][2]int
	M8     map[int8]string
	MU     map[uint]bool
	Str    string
}


func main() {
	inputs := []string{
		` + "`" + `{"K": 1, "NAME": "a", "name": "b", "id": 9223372036854775807, "small": -128}` + "`" + `,
		` + "`" + `{"ID": 9223372036854775808}` + "`" + `,
		` + "`" + `{"Small": 1e2}` + "`" + `,
		` + "`" + `{"Small": 1.5}` + "`" + `,
		` + "`" + `{"Big": 18446744073709551615, "F32": 3.4e39}` + "`" + `,
		` + "`" + `{"F32": 1.25, "Flag": null, "Str": null, "ID": null}` + "`" + `,
		` + "`" + `{"Flag": "true"}` + "`" + `,
		` + "`" + `{"Str": true}` + "`" + `,
		` + "`" + `{"Str": "😀 \ud800 é \t"}` + "`" + `,
		` + "`" + `{"Arr": [[1, 2, 3], [4], [5, 6]]}` + "`" + `,
		` + "`" + `{"M8": {"127": "a", "-129": "b", "x": "c"}}` + "`" + `,
		` + "`" + `{"MU": {"1": true, "-1": false}}` + "`" + `,
		` + "`" + `{"ID": 1, "ID": 2}` + "`" + `,
		` + "`" + `{"Arr": {"a": 1}}` + "`" + `,
		` + "`" + `{"M8": [1]}` + "`" + `,
		` + "`" + `[]` + "`" + `,
		` + "`" + `"str"` + "`" + `,
		` + "`" + `` + "`" + `,
		` + "`" + `   ` + "`" + `,
		` + "`" + `{} x` + "`" + `,
		` + "`" + `{"a":}` + "`" + `,
		` + "`" + `{"Str": "a` + "`" + ` + "\x01" + ` + "`" + `"}` + "`" + `,
		` + "`" + `{"Str": "` + "`" + ` + "\xff" + ` + "`" + `"}` + "`" + `,
		` + "`" + `nul` + "`" + `,
		` + "`" + `[1, 2,]` + "`" + `,
		` + "`" + `{"Small": -0}` + "`" + `,
		` + "`" + `{"F32": -0.0, "Big": 0}` + "`" + `,
		` + "`" + `{"Big": -1}` + "`" + `,
		` + "`" + `{"Str": "x", "Unknown": {"deep": [1, {"x": [null]}]}, "Flag": true}` + "`" + `,
	}
	for i, in := range inputs {
		var k K
		err := json.Unmarshal([]byte(in), &k)
		fmt.Printf("%d: err=%v k=%+v\n", i, err, k)
	}

	anys := 0
	for _, in := range []string{` + "`" + `1` + "`" + `, ` + "`" + `-1.5e300` + "`" + `, ` + "`" + `1e400` + "`" + `, ` + "`" + `"s"` + "`" + `, ` + "`" + `true` + "`" + `, ` + "`" + `null` + "`" + `, ` + "`" + `[1, [2]]` + "`" + `, ` + "`" + `{"a": {"b": 1}}` + "`" + `} {
		var v map[string]any
		err := json.Unmarshal([]byte(` + "`" + `{"v": ` + "`" + `+in+` + "`" + `}` + "`" + `), &v)
		fmt.Printf("%s: %v %v\n", in, err, v)
		anys += len(v)
	}
	fmt.Println(anys)

	dec := json.NewDecoder(strings.NewReader(` + "`" + `1 "two"[3]{"four":4}null true` + "`" + ` + "\n" + ` + "`" + ` 5.5 {"bad" 1}` + "`" + `))
	for {
		var v any = map[string]any{}
		var m map[string]any
		var n float64
		var s string
		var b bool
		var xs []int
		var err error
		if !dec.More() {
			fmt.Println("no more")
			break
		}
		off := dec.InputOffset()
		switch off {
		case 0, 31:
			err = dec.Decode(&n)
			fmt.Println(off, n, err)
		case 2:
			err = dec.Decode(&s)
			fmt.Println(off, s, err)
		case 7:
			err = dec.Decode(&xs)
			fmt.Println(off, xs, err)
		case 10, 20, 35:
			err = dec.Decode(&m)
			fmt.Println(off, m, err)
		case 25:
			err = dec.Decode(&b)
			fmt.Println(off, b, err)
		default:
			err = dec.Decode(&v)
			fmt.Println(off, v, err)
		}
		if err != nil {
			break
		}
	}
	dec = json.NewDecoder(strings.NewReader(` + "`" + `{"a": [1, 2` + "`" + `))
	var m map[string][]int
	fmt.Println(dec.Decode(&m))
	dec = json.NewDecoder(strings.NewReader(` + "`" + `` + "`" + `))
	fmt.Println(dec.Decode(&m))
	dec = json.NewDecoder(strings.NewReader(strings.Repeat(" ", 2000) + ` + "`" + `{"long": [` + "`" + ` + strings.Repeat(` + "`" + `1,` + "`" + `, 1000) + ` + "`" + `2]}` + "`" + `))
	fmt.Println(dec.Decode(&m), len(m["long"]), dec.InputOffset())
}
`
