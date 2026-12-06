// gocompat
// Go's reflect setters (docs/design/0057-reflect-mutvalue.md decision 9;
// M64 T2): a small map-to-struct decoder in the style of mapstructure.
// The translator makes the Values that are set reflect.MutValue
// (decode's out and everything navigated from it), lends the target
// mutably (reflect.ValueOf(out) of an any parameter), reborrows a
// settable Value navigated again, and turns Set's arguments into the
// owned values GBC's setters take. (Index loops and fixed keys: ranging
// over a slice or map asserted from a borrowed any, and converting an
// int asserted from one, are not translated yet.)
package main

import (
	"fmt"
	"reflect"
	"strings"
)

type Inner struct {
	Label string
	Score float32
}

type Config struct {
	Name    string
	Port    uint16
	Retries int8
	Ratio   float64
	Debug   bool
	Tags    []string
	Limits  map[string]int64
	Inner   Inner
	Next    *Inner
	Extra   any
	skipped int
}

// limitKeys are the keys decodeStruct looks up in a map field's input.
var limitKeys = []string{"cpu", "drop", "mem"}

func setScalar(f reflect.Value, raw any) error {
	switch f.Kind() {
	case reflect.String:
		s, ok := raw.(string)
		if !ok {
			return fmt.Errorf("want string, got %T", raw)
		}
		f.SetString(s)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, ok := raw.(int64)
		if !ok {
			return fmt.Errorf("want int64, got %T", raw)
		}
		if f.OverflowInt(n) {
			return fmt.Errorf("%d overflows %s", n, f.Type().String())
		}
		f.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, ok := raw.(uint64)
		if !ok {
			return fmt.Errorf("want uint64, got %T", raw)
		}
		if f.OverflowUint(n) {
			return fmt.Errorf("%d overflows %s", n, f.Type().String())
		}
		f.SetUint(n)
	case reflect.Float32, reflect.Float64:
		x, ok := raw.(float64)
		if !ok {
			return fmt.Errorf("want float, got %T", raw)
		}
		if f.OverflowFloat(x) {
			return fmt.Errorf("%g overflows %s", x, f.Type().String())
		}
		f.SetFloat(x)
	case reflect.Bool:
		b, ok := raw.(bool)
		if !ok {
			return fmt.Errorf("want bool, got %T", raw)
		}
		f.SetBool(b)
	default:
		return fmt.Errorf("unsupported kind %s", f.Kind())
	}
	return nil
}

func decodeStruct(v reflect.Value, raw any) []string {
	in, ok := raw.(map[string]any)
	if !ok {
		return []string{v.Type().Name() + ": want object"}
	}
	var errs []string
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		raw, ok := in[strings.ToLower(sf.Name)]
		if !ok {
			continue
		}
		f := v.Field(i)
		switch f.Kind() {
		case reflect.Slice:
			items, ok := raw.([]any)
			if !ok {
				errs = append(errs, sf.Name+": want list")
				continue
			}
			f.Set(reflect.MakeSlice(f.Type(), 0, len(items)))
			for j := 0; j < len(items); j++ {
				s, _ := items[j].(string)
				f.Set(reflect.Append(f, reflect.ValueOf(s)))
			}
		case reflect.Map:
			m, ok := raw.(map[string]any)
			if !ok {
				errs = append(errs, sf.Name+": want map")
				continue
			}
			if f.IsNil() {
				f.Set(reflect.MakeMap(f.Type()))
			}
			for _, k := range limitKeys {
				raw, present := m[k]
				if !present {
					continue
				}
				n, ok := raw.(int64)
				if !ok {
					f.SetMapIndex(reflect.ValueOf(k), reflect.Value{}) // deletes
					continue
				}
				f.SetMapIndex(reflect.ValueOf(k), reflect.ValueOf(n))
			}
		case reflect.Struct:
			for _, e := range decodeStruct(f, raw) {
				errs = append(errs, e)
			}
		case reflect.Pointer:
			if _, ok := raw.(map[string]any); !ok {
				f.Set(reflect.Zero(f.Type()))
				continue
			}
			if f.IsNil() {
				f.Set(reflect.New(f.Type().Elem()))
			}
			for _, e := range decodeStruct(f.Elem(), raw) {
				errs = append(errs, e)
			}
		case reflect.Interface:
			if s, ok := raw.(string); ok {
				f.Set(reflect.ValueOf(s))
			}
		default:
			if err := setScalar(f, raw); err != nil {
				errs = append(errs, sf.Name+": "+err.Error())
			}
		}
	}
	return errs
}

func decode(in any, out any) []string {
	rv := reflect.ValueOf(out)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return []string{"decode: want a non-nil pointer"}
	}
	return decodeStruct(rv.Elem(), in)
}

func main() {
	c := Config{Name: "old", Limits: map[string]int64{"keep": 1, "drop": 2}, skipped: 7}
	in := map[string]any{
		"name":    "server",
		"port":    uint64(8080),
		"retries": int64(300),
		"ratio":   0.25,
		"debug":   true,
		"tags":    []any{"a", "b", "c"},
		"limits":  map[string]any{"cpu": int64(4), "drop": nil},
		"inner":   map[string]any{"label": "in", "score": 1.5},
		"next":    map[string]any{"label": "next"},
		"extra":   "anything",
		"skipped": int64(1),
	}
	errs := decode(in, &c)
	fmt.Println(errs)
	fmt.Println(c.Name, c.Port, c.Retries, c.Ratio, c.Debug, c.Tags, len(c.Tags))
	fmt.Println(c.Limits, c.Inner, *c.Next, c.Extra, c.skipped)

	errs = decode(map[string]any{"next": "none", "port": uint64(70000), "name": 5, "ratio": "x", "inner": 1}, &c)
	fmt.Println(errs, c.Next == nil, c.Port, c.Name)
	var none any
	fmt.Println(decode(1, &c), decode(nil, none))
}
