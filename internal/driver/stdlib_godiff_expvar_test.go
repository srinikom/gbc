package driver_test

import "testing"

// TestStdDifferentialExpvar: expvar (M81 T5,
// docs/design/0080-html-template-expvar-suffixarray.md decisions 3 (a)
// and 4), lowered from Go 1.26.2: NewInt, NewFloat, NewString, NewMap
// with Add, Set, Value and String (JSON quoting of <, >, &, U+2028,
// control characters); Map.Add, AddFloat, Set (also of a nil Var),
// Get (a handle of the stored *Int, updated through it), Delete, Do,
// Init, new(Map).Init(); Publish of a duplicate name (log.Panicln's text
// on stderr, recovered); Get of a missing name; expvar.Do's order; the
// JSON of /debug/vars through expvar.Handler and the default mux
// (httptest), with cmdline (the program name replaced) and memstats'
// keys only (GBC fills only its allocator's counters). Output equal to
// Go's.
func TestStdDifferentialExpvar(t *testing.T) {
	goDiffRunStderr(t, expvarProg, true, "-v", "two words")
}

const expvarProg = `
package main

import (
	"encoding/json"
	"expvar"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
)

var hits = expvar.NewInt("hits")

type label struct{ s string }

func (l label) String() string { return fmt.Sprintf("%q", l.s) }

func publishDup(name string) {
	defer func() { fmt.Println("recovered:", recover()) }()
	expvar.Publish(name, label{"dup"})
}

func serve(h http.Handler, path string) string {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", path, nil)
	h.ServeHTTP(rec, req)
	fmt.Println("status", rec.Code, rec.Header().Get("Content-Type"))
	return rec.Body.String()
}

// show prints the /debug/vars JSON without memstats, cmdline's program
// name replaced.
func show(body string) {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "\"memstats\"") {
			var m map[string]any
			v := strings.TrimSuffix(strings.TrimPrefix(line, "\"memstats\": "), ",")
			if err := json.Unmarshal([]byte(v), &m); err != nil {
				fmt.Println("memstats:", err)
				continue
			}
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			fmt.Println("memstats keys", len(keys), keys[:5])
			continue
		}
		if strings.HasPrefix(line, "\"cmdline\"") {
			q, _ := json.Marshal(os.Args[0])
			line = strings.Replace(line, string(q), "\"PROG\"", 1)
		}
		fmt.Println(line)
	}
}

func fresh2() *expvar.Map {
	n := new(expvar.Map)
	n.AddFloat("f", 2)
	return n
}

func main() {
	log.SetFlags(0)
	hits.Add(3)
	hits.Add(-1)
	fmt.Println(hits.Value(), hits.String())
	hits.Set(40)
	fmt.Println(hits.Value())

	f := expvar.NewFloat("ratio")
	f.Add(1.5)
	f.Add(0.25)
	fmt.Println(f.Value(), f.String())
	f.Set(-3e100)
	fmt.Println(f.String())

	s := expvar.NewString("name")
	fmt.Println(s.Value() == "", s.String())
	s.Set("a \"quoted\" <b>\n é")
	fmt.Println(s.Value(), s.String())

	m := expvar.NewMap("errs")
	m.Add("timeout", 1)
	m.Add("timeout", 2)
	m.Add("eof", 5)
	m.AddFloat("lat", 0.5)
	m.AddFloat("lat", 0.25)
	m.Set("str", s)
	fmt.Println(m.String())
	h := m.Get("timeout").(*expvar.Int)
	h.Add(10)
	fmt.Println(m.Get("timeout").String(), h.Value())
	fmt.Println(m.Get("missing") == nil)
	m.Add("str", 7) // not an Int: ignored
	m.AddFloat("eof", 1)
	m.Delete("eof")
	m.Delete("none")
	m.Do(func(kv expvar.KeyValue) { fmt.Println("do", kv.Key, kv.Value) })
	m.Init()
	fmt.Println(m.String())
	m.Set("again", f)
	m.Set("nil", nil)
	fmt.Println(m.String(), m.Get("nil") == nil)
	fresh := new(expvar.Map).Init()
	fresh.Add("z", 1)
	fresh.Add("a", 2)
	fresh.Set("m", fresh2())
	fmt.Println(fresh)

	publishDup("hits")
	fmt.Println(expvar.Get("nope") == nil)
	fmt.Println(expvar.Get("hits").String())
	expvar.Publish("label", label{"x"})

	var names []string
	expvar.Do(func(kv expvar.KeyValue) { names = append(names, kv.Key) })
	fmt.Println(names)

	show(serve(expvar.Handler(), "/debug/vars"))
	show(serve(http.DefaultServeMux, "/debug/vars"))
	fmt.Println(serve(http.DefaultServeMux, "/nothing") != "")
}
`
