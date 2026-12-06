// gocompat

package main

// float32 in the library (docs/design/0056-float32.md decisions 10, 11):
// reflect kinds and Value.Float, encoding/json and encoding/xml of
// float32 values and fields (Go's bitSize-32 formats, range errors),
// cmp.Ordered and the slices helpers.

import (
	"cmp"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"reflect"
	"slices"
)

type Point struct {
	X float32 `json:"x" xml:"x,attr"`
	Y float32 `json:"y,omitempty" xml:"y"`
	S float32 `json:"s,string"`
	W float64 `json:"w"`
}

type Temp float32

func main() {
	f := float32(0.1)
	v := reflect.ValueOf(f)
	fmt.Println(v.Kind(), v.Float(), reflect.TypeOf(Temp(1)).Kind(), reflect.ValueOf(Temp(2.5)).Float(), reflect.Float32, reflect.Complex64)

	p := Point{X: 0.1, Y: 0, S: 1e-7, W: 0.1}
	b, err := json.Marshal(p)
	fmt.Println(string(b), err)
	b, err = json.Marshal([]float32{1e21, 1e20, 1e-6, 1e-7, 3.4028235e38, -0.33333334, 16777216})
	fmt.Println(string(b), err)
	var q Point
	err = json.Unmarshal([]byte(`{"x":0.1,"y":1e-45,"s":"2.5","w":0.1}`), &q)
	fmt.Println(q, err, q.X == 0.1, float64(q.X))
	err = json.Unmarshal([]byte(`{"x":3.5e38}`), &q)
	fmt.Println(q.X, err)
	var fs []float32
	err = json.Unmarshal([]byte(`[1.5, 0.3, 1e-50, 16777217]`), &fs)
	fmt.Println(fs, err)

	x, err := xml.Marshal(Point{X: 0.1, Y: 1e-7, S: 2})
	fmt.Println(string(x), err)
	var r Point
	err = xml.Unmarshal([]byte(`<Point x="0.3"><y>1e-7</y></Point>`), &r)
	fmt.Println(r.X, r.Y, err)
	err = xml.Unmarshal([]byte(`<Point x="1e39"></Point>`), &r)
	fmt.Println(r.X, err != nil)

	xs := []float32{3, -1, 0.5, 2.25, -0.0}
	slices.Sort(xs)
	fmt.Println(xs, slices.Max(xs), slices.Min(xs), cmp.Compare(xs[0], xs[1]), cmp.Less(f, 0.2))
	i, found := slices.BinarySearch(xs, 0.5)
	fmt.Println(i, found, slices.Index(xs, 2.25), slices.Contains(xs, 4))
	ts := []Temp{20.5, 18, 22.25}
	slices.Sort(ts)
	fmt.Println(ts, max(ts[0], ts[1]))
}
