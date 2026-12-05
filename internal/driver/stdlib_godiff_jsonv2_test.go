package driver_test

import "testing"

// TestStdDifferentialJSONv2: encoding/json/v2's core calls (M42 T6:
// Marshal, MarshalWrite, Unmarshal, UnmarshalRead) against Go's with
// GOEXPERIMENT=jsonv2 (set for gbc's Go type check and go build): a
// struct with tags, a box, a one-entry map and an any; scalars and a
// string v2 writes without HTML and U+2028 escapes; decoding a struct,
// a generic map from a reader and a slice. Left out (docs/limitations.md):
// maps with several entries (Go's v2 order is random), nil slices and
// maps, case-insensitive names and error texts, where GBC follows v1.
func TestStdDifferentialJSONv2(t *testing.T) {
	t.Setenv("GOEXPERIMENT", "jsonv2")
	goDiffRun(t, jsonV2Core)
}

const jsonV2Core = `package main

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
)

type Inner struct {
	X int    ` + "`" + `json:"x"` + "`" + `
	S string ` + "`" + `json:"s"` + "`" + `
}

type Doc struct {
	Name  string            ` + "`" + `json:"name"` + "`" + `
	Tags  []string          ` + "`" + `json:"tags"` + "`" + `
	In    Inner             ` + "`" + `json:"in"` + "`" + `
	P     *Inner            ` + "`" + `json:"p"` + "`" + `
	M     map[string]int    ` + "`" + `json:"m"` + "`" + `
	Any   any               ` + "`" + `json:"any"` + "`" + `
	Skip  int               ` + "`" + `json:"-"` + "`" + `
	Plain bool
}

func main() {
	d := Doc{Name: "a<b>&c", Tags: []string{"x", "y"}, In: Inner{1, "s"}, P: &Inner{X: 2}, M: map[string]int{"k": 1}, Any: 1.5, Plain: true}
	b, err := json.Marshal(&d)
	fmt.Println(string(b), err)
	for _, v := range []any{true, 1, -2.5, 1e21, "q\"< ", []int{1, 2}, map[string]string{"only": "one"}} {
		b, err := json.Marshal(v)
		fmt.Println(string(b), err)
	}
	var buf bytes.Buffer
	fmt.Println(json.MarshalWrite(&buf, &d.In), buf.String())
	fmt.Println(json.MarshalWrite(os.Stdout, map[string]int{"n": 1}))
	fmt.Println()

	var d2 Doc
	err = json.Unmarshal([]byte(` + "`" + `{"name": "n", "tags": ["t"], "in": {"x": 5, "s": "five"}, "p": {"x": 6}, "m": {"a": 1}, "any": [1, "s", {"k": null}], "Plain": true}` + "`" + `), &d2)
	fmt.Println(err, d2.Name, d2.Tags, d2.In, d2.P.X, d2.M, d2.Any, d2.Plain)
	var m map[string]any
	fmt.Println(json.UnmarshalRead(strings.NewReader(` + "`" + `{"num": 6.13, "strs": ["a", "b"]}` + "`" + `), &m), m)
	var xs []float64
	fmt.Println(json.Unmarshal([]byte(` + "`" + ` [1, 2.5, -3e2] ` + "`" + `), &xs), xs)
	var in Inner
	fmt.Println(json.UnmarshalRead(strings.NewReader(` + "`" + `{"x": 7}` + "`" + `), &in), in)
}
`
