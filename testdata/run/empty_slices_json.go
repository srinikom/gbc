// gocompat
package main

// Empty non-nil slices and maps in fmt, reflect, encoding/json and
// encoding/xml (docs/design/0054-empty-slices.md decision 5): json
// writes [] and {} for empty values and null for nil ones, decodes []
// to an empty non-nil slice and {} into a nil map as an empty map;
// reflect's IsNil and IsZero tell them apart; xml stores an empty
// element's bytes as an empty non-nil slice; bytes.Clone keeps nil and
// empty apart.

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"reflect"
)

type Doc struct {
	Nil      []int          `json:"nil"`
	Empty    []int          `json:"empty"`
	Names    []string       `json:"names"`
	Raw      []byte         `json:"raw"`
	RawEmpty []byte         `json:"rawEmpty"`
	M        map[string]int `json:"m"`
	MEmpty   map[string]int `json:"mEmpty"`
	Nested   [][]int        `json:"nested"`
	Omit     []int          `json:"omit,omitempty"`
}

type Target struct {
	A []int
	B []string
	M map[string]int
	N map[string][]int
	C []int
}

type Item struct {
	Name  string `xml:"name"`
	Data  []byte `xml:"data"`
	Other []byte `xml:"other"`
}

func marshal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "error: " + err.Error()
	}
	return string(b)
}

func main() {
	d := Doc{
		Empty:    []int{},
		Names:    make([]string, 0),
		RawEmpty: []byte{},
		MEmpty:   map[string]int{},
		Nested:   [][]int{{}, nil, {1}},
		Omit:     []int{},
	}
	fmt.Println(marshal(d))
	fmt.Println(marshal([]int{}), marshal(map[string]int{}), marshal([]string(nil)))
	b, _ := json.MarshalIndent(Doc{Empty: []int{}}, "", " ")
	fmt.Println(string(b))

	// decoding: [] and {} give empty non-nil values
	var t Target
	err := json.Unmarshal([]byte(`{"A":[],"B":["x"],"M":{},"N":{"k":[]},"C":null}`), &t)
	fmt.Println(err, t.A == nil, len(t.A), t.B, t.M == nil, len(t.M), t.N["k"] == nil, t.C == nil)
	fmt.Println(marshal(t))
	// decoding [] into a filled slice empties it (non-nil)
	t2 := Target{A: []int{1, 2}, B: []string{fmt.Sprint("a", 1), fmt.Sprint("b", 2)}, M: map[string]int{"z": 1}}
	err = json.Unmarshal([]byte(`{"A":[],"B":[],"M":{}}`), &t2)
	fmt.Println(err, t2.A == nil, t2.B == nil, len(t2.B), t2.M == nil, len(t2.M))
	var top []int
	err = json.Unmarshal([]byte(`[]`), &top)
	fmt.Println(err, top == nil, len(top))
	var topm map[string]bool
	err = json.Unmarshal([]byte(`{}`), &topm)
	fmt.Println(err, topm == nil, len(topm))
	var nul []int
	err = json.Unmarshal([]byte(`null`), &nul)
	fmt.Println(err, nul == nil)

	// RawMessage: nil is null, an empty message is an error
	var raw json.RawMessage
	fmt.Println(marshal(raw))
	fmt.Println(marshal(json.RawMessage{}))

	// reflect
	for _, v := range []any{[]int(nil), []int{}, make([]int, 0, 3), map[string]int(nil), map[string]int{}} {
		rv := reflect.ValueOf(v)
		fmt.Println(rv.Kind(), rv.IsNil(), rv.IsZero(), rv.Len())
	}
	fmt.Println(reflect.ValueOf([]int{}).Cap(), reflect.ValueOf(make([]int, 0, 3)).Cap())

	// fmt
	fmt.Printf("%v %v %#v %#v %d %q\n", []int{}, []int(nil), []string{}, []string(nil), []int{}, []string{})

	// xml: an empty element's bytes are empty, not nil
	var it Item
	err = xml.Unmarshal([]byte(`<Item><name>n</name><data></data></Item>`), &it)
	fmt.Println(err, it.Name, it.Data == nil, len(it.Data), it.Other == nil)
	out, _ := xml.Marshal(Item{Name: "m", Data: []byte{}})
	fmt.Println(string(out))

	// bytes.Clone
	var nb []byte
	eb := []byte{}
	fmt.Println(bytes.Clone(nb) == nil, bytes.Clone(eb) == nil, string(bytes.Clone([]byte("ab"))))
}
