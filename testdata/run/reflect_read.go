// gocompat
// Read-only reflect (docs/design/0038-type-descriptors.md, amendment A1,
// A2; M42 T3): a walker over structs (tags, unexported and embedded
// fields), slices, arrays, maps, pointers and interface fields, the way
// the corpus encoders read values. reflect.ValueOf(x) borrows x; every
// Value made from it borrows x too.
package main

import (
	"fmt"
	"reflect"
	"strings"
)

type Celsius float64

type Inner struct {
	Label string `json:"label"`
	N     int8
}

type Record struct {
	Name   string            `json:"name,omitempty" xml:"n,attr"`
	Count  int               `json:"count"`
	Ratio  float64           `json:"-"`
	OK     bool              `json:"ok,string"`
	Temp   Celsius           `json:"temp"`
	Tags   []string          `json:"tags"`
	Pair   [2]uint16         `json:"pair"`
	Attrs  map[string]int    `json:"attrs"`
	Inner                    // embedded
	Next   *Inner            `json:"next"`
	Extra  any               `json:"extra"`
	Nested map[string][]bool `json:"nested"`
	secret string
}

func walk(b *strings.Builder, v reflect.Value, depth int) {
	pad := strings.Repeat("  ", depth)
	switch v.Kind() {
	case reflect.Struct:
		t := v.Type()
		fmt.Fprintf(b, "%sstruct %s (%d fields)\n", pad, t.String(), v.NumField())
		for i := 0; i < v.NumField(); i++ {
			f := t.Field(i)
			tag, ok := f.Tag.Lookup("json")
			fmt.Fprintf(b, "%s field %s exported=%v embedded=%v json=%q/%v zero=%v\n", pad, f.Name, f.IsExported(), f.Anonymous, tag, ok, v.Field(i).IsZero())
			if f.IsExported() {
				walk(b, v.Field(i), depth+1)
			}
		}
	case reflect.Slice, reflect.Array:
		fmt.Fprintf(b, "%s%s len %d\n", pad, v.Kind(), v.Len())
		for i := 0; i < v.Len(); i++ {
			walk(b, v.Index(i), depth+1)
		}
	case reflect.Map:
		fmt.Fprintf(b, "%smap %s len %d\n", pad, v.Type().String(), v.Len())
		var keys []string
		it := v.MapRange()
		for it.Next() {
			keys = append(keys, it.Key().String())
		}
		sortStrings(keys)
		for _, k := range keys {
			fmt.Fprintf(b, "%s key %s:\n", pad, k)
			walk(b, v.MapIndex(reflect.ValueOf(k)), depth+1)
		}
	case reflect.Pointer:
		if v.IsNil() {
			fmt.Fprintf(b, "%snil %s\n", pad, v.Type().String())
			return
		}
		fmt.Fprintf(b, "%spointer to %s\n", pad, v.Type().Elem().String())
		walk(b, v.Elem(), depth+1)
	case reflect.Interface:
		if v.IsNil() {
			fmt.Fprintf(b, "%snil interface\n", pad)
			return
		}
		fmt.Fprintf(b, "%sinterface holding %s\n", pad, v.Elem().Type().String())
		walk(b, v.Elem(), depth+1)
	case reflect.String:
		fmt.Fprintf(b, "%sstring %q\n", pad, v.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		fmt.Fprintf(b, "%s%s %d\n", pad, v.Type().String(), v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		fmt.Fprintf(b, "%s%s %d\n", pad, v.Type().String(), v.Uint())
	case reflect.Float64:
		fmt.Fprintf(b, "%s%s %g (named %q, pkg %q)\n", pad, v.Type().String(), v.Float(), v.Type().Name(), v.Type().PkgPath())
	case reflect.Bool:
		fmt.Fprintf(b, "%sbool %v\n", pad, v.Bool())
	default:
		fmt.Fprintf(b, "%sother %s\n", pad, v.Kind())
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func describe(x any) string {
	var b strings.Builder
	walk(&b, reflect.ValueOf(x), 0)
	return b.String()
}

func main() {
	r := Record{
		Name:   "probe",
		Count:  3,
		Ratio:  0.5,
		OK:     true,
		Temp:   21.5,
		Tags:   []string{"a", "b"},
		Pair:   [2]uint16{7, 0},
		Attrs:  map[string]int{"x": 1, "y": 2},
		Inner:  Inner{Label: "in", N: -4},
		Extra:  []int{9},
		Nested: map[string][]bool{"t": {true, false}},
		secret: "hidden",
	}
	fmt.Print(describe(r))
	r.Next = &Inner{Label: "next"}
	r.Extra = nil
	fmt.Print(describe(r))

	v := reflect.ValueOf(r)
	fmt.Println(v.Field(0).Interface().(string), v.FieldByName("Count").Int(), v.FieldByName("Missing").IsValid())
	fmt.Println(v.Field(12).CanInterface(), v.Field(1).CanInterface(), v.CanSet())
	fmt.Println(reflect.TypeOf(r).Field(8).Name, reflect.TypeOf(r).NumField(), reflect.TypeOf(r.Attrs).Key().Kind())
	fmt.Println(reflect.Indirect(reflect.ValueOf(r.Next)).Field(0).String(), v.Field(5).Cap() >= 2, v.Field(0).Len())
	fmt.Println(reflect.ValueOf(3).String(), reflect.ValueOf("s").String(), reflect.Ptr == reflect.Pointer, reflect.Kind(99))
	if _, ok := v.Field(10).Interface().([]int); !ok {
		fmt.Println("extra is not []int")
	}
}
