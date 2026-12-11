package driver_test

import "testing"

// TestStdDifferentialReflect: GBC's read-only reflect (M42 T3, 0038
// amendment) against Go's over a types x values corpus. One program
// walks each value with every read call GBC provides (Kind, Type names,
// fields with tags, Len/Cap/Index, IsNil/IsZero, scalar getters,
// MapRange/MapIndex, Elem, Interface with assertions, CanInterface) and
// prints what it sees; map entries are printed in sorted key order (a
// Value cannot be stored in a map: it borrows). Error values are left
// out: GBC's errors are its own types (errors.errorString differs).
func TestStdDifferentialReflect(t *testing.T) {
	src := `package main

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
)

type Celsius float64
type ID uint32
type Name string
type Flag bool

type Point struct {
	X, Y int ` + "`json:\"x\"`" + `
}

type Base struct {
	Kind  string ` + "`json:\"kind\" yaml:\"k\"`" + `
	level int
}

type Doc struct {
	Base
	Title   Name              ` + "`json:\"title,omitempty\"`" + `
	Pages   []int             ` + "`json:\"pages\"`" + `
	Grid    [2][2]int8        ` + "`json:\"grid\"`" + `
	Meta    map[string]string ` + "`json:\"meta\"`" + `
	Origin  *Point            ` + "`json:\"origin\"`" + `
	Any     any               ` + "`json:\"any\"`" + `
	Err     error
	Temp    Celsius
	Ident   ID
	On      Flag
	private []string
}

func keyString(v reflect.Value) string {
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return fmt.Sprint(v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return fmt.Sprint(v.Uint())
	case reflect.Bool:
		return fmt.Sprint(v.Bool())
	}
	return "?"
}

func walk(b *strings.Builder, v reflect.Value, d int) {
	pad := strings.Repeat(" ", d)
	if !v.IsValid() {
		fmt.Fprintf(b, "%sinvalid\n", pad)
		return
	}
	t := v.Type()
	fmt.Fprintf(b, "%s%s %s name=%q pkg=%q zero=%v", pad, v.Kind(), t.String(), t.Name(), t.PkgPath(), v.IsZero())
	switch v.Kind() {
	case reflect.Struct:
		fmt.Fprintf(b, " fields=%d\n", v.NumField())
		for i := 0; i < v.NumField(); i++ {
			f := t.Field(i)
			j, ok := f.Tag.Lookup("json")
			fmt.Fprintf(b, "%s .%s anon=%v exp=%v pkg=%q tag=%q json=%q,%v yaml=%q index=%v can=%v\n", pad, f.Name, f.Anonymous, f.IsExported(), f.PkgPath, string(f.Tag), j, ok, f.Tag.Get("yaml"), f.Index, v.Field(i).CanInterface())
			walk(b, v.Field(i), d+2)
		}
		if g, ok := t.FieldByName("Title"); ok {
			fmt.Fprintf(b, "%s FieldByName Title: %s %s\n", pad, g.Name, g.Type.String())
		}
	case reflect.Slice, reflect.Array:
		fmt.Fprintf(b, " len=%d elem=%s", v.Len(), t.Elem().String())
		if v.Kind() == reflect.Slice {
			fmt.Fprintf(b, " nil=%v", v.IsNil())
		} else {
			fmt.Fprintf(b, " tlen=%d", t.Len())
		}
		fmt.Fprintln(b)
		for i := 0; i < v.Len(); i++ {
			walk(b, v.Index(i), d+2)
		}
	case reflect.Map:
		fmt.Fprintf(b, " len=%d nil=%v key=%s elem=%s\n", v.Len(), v.IsNil(), t.Key().String(), t.Elem().String())
		var keys []string
		it := v.MapRange()
		for it.Next() {
			keys = append(keys, keyString(it.Key()))
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(b, "%s [%s]\n", pad, k)
			e := v.MapRange()
			for e.Next() {
				if keyString(e.Key()) == k {
					walk(b, e.Value(), d+2)
				}
			}
		}
	case reflect.Pointer:
		fmt.Fprintf(b, " nil=%v elem=%s\n", v.IsNil(), t.Elem().String())
		if !v.IsNil() {
			walk(b, v.Elem(), d+2)
		}
	case reflect.Interface:
		fmt.Fprintf(b, " nil=%v\n", v.IsNil())
		walk(b, v.Elem(), d+2)
	case reflect.String:
		fmt.Fprintf(b, " %q len=%d\n", v.String(), v.Len())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		fmt.Fprintf(b, " %d size=%d\n", v.Int(), t.Size())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		fmt.Fprintf(b, " %d size=%d\n", v.Uint(), t.Size())
	case reflect.Float64:
		fmt.Fprintf(b, " %v signbit=%v\n", v.Float(), math.Signbit(v.Float()))
	case reflect.Bool:
		fmt.Fprintf(b, " %v\n", v.Bool())
	default:
		fmt.Fprintf(b, " %s\n", v.String())
	}
}

func show(label string, x any) {
	var b strings.Builder
	walk(&b, reflect.ValueOf(x), 1)
	fmt.Printf("%s:\n%s", label, b.String())
}

// equal is Value.Equal (M92): Go's == of the values, a panic for an
// uncomparable type.
func equal(a, b any) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("equal panics:", r)
		}
	}()
	fmt.Println("equal:", reflect.ValueOf(a).Equal(reflect.ValueOf(b)))
}

func main() {
	equal(1, 1)
	equal(1, 2)
	equal(1, int64(1))
	equal("a", "a")
	equal(Point{1, 2}, Point{1, 2})
	equal(Point{1, 2}, Point{2, 2})
	equal(math.Copysign(0, -1), 0.0)
	equal([2]int{1, 2}, [2]int{1, 2})
	equal([]int{1}, []int{1})
	show("int", 42)
	show("int8", int8(-8))
	show("int16", int16(-1600))
	show("int32", int32(1<<30))
	show("int64", int64(math.MinInt64))
	show("uint", uint(7))
	show("uint8", uint8(255))
	show("uint16", uint16(65535))
	show("uint32", uint32(1<<31))
	show("uint64", uint64(math.MaxUint64))
	show("float", 2.5)
	show("negzero", math.Copysign(0, -1))
	show("inf", math.Inf(-1))
	show("string", "héllo, 世界")
	show("empty", "")
	show("bool", false)
	show("named", Celsius(-40))
	show("namedstr", Name("n"))
	show("id", ID(9))
	show("flag", Flag(true))
	show("point", Point{1, 2})
	show("zeropoint", Point{})
	var ns []int
	show("nilslice", ns)
	show("strs", []string{"a", "", "c"})
	show("array", [3]bool{true, false, true})
	show("nested", [][]int{{1}, nil, {2, 3}})
	var nm map[string]int
	show("nilmap", nm)
	show("map", map[string]int{"b": 2, "a": 1, "c": 3})
	show("intmap", map[int]Point{3: {3, 3}, 1: {1, 1}})
	show("anys", []any{1, "two", 3.0, nil, Point{4, 4}, []string{"x"}})
	inner := []any{true}
	anyMap := map[string]any{"n": 1.5, "l": inner}
	show("doc", Doc{
		Base:    Base{Kind: "report", level: 2},
		Title:   "T",
		Pages:   []int{1, 2},
		Grid:    [2][2]int8{{1, -1}, {0, 2}},
		Meta:    map[string]string{"k": "v"},
		Origin:  &Point{5, 6},
		Any:     anyMap,
		Temp:    36.6,
		Ident:   12,
		On:      true,
		private: []string{"p"},
	})
	show("zerodoc", Doc{})

	d := Doc{Title: "x", Pages: []int{4}}
	v := reflect.ValueOf(d)
	if s, ok := v.Field(1).Interface().(Name); ok {
		fmt.Println("title", s)
	}
	if p, ok := v.FieldByName("Pages").Interface().([]int); ok {
		fmt.Println("pages", p[0], len(p))
	}
	fmt.Println(v.FieldByName("Nope").IsValid(), v.Field(11).CanInterface(), v.CanSet(), v.CanAddr())
	m := map[string]int{"k": 5}
	mv := reflect.ValueOf(m)
	fmt.Println(mv.MapIndex(reflect.ValueOf("k")).Int(), mv.MapIndex(reflect.ValueOf("absent")).IsValid())
	fmt.Println(reflect.ValueOf(Point{}).String(), reflect.TypeOf(d).Field(0).Type.Kind(), reflect.Struct.String())
	for k := reflect.Invalid; k <= reflect.UnsafePointer+1; k++ {
		fmt.Print(k.String(), " ")
	}
	fmt.Println()
}
`
	goDiffRun(t, src)
}
