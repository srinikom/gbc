// gocompat

// expvar.Func (M81 T6, docs/design/0080-html-template-expvar-suffixarray.md
// decision 4, docs/design/0081-image.md "Amends 0013 and 0048"): a Func
// is a static function value, so a named function and a function
// literal that captures nothing are published, and the goroutine
// serving /debug/vars calls them.
package main

import (
	"encoding/json"
	"expvar"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
)

var hits = expvar.NewInt("hits")

// pending reads another published variable when /debug/vars is served.
func pending() any {
	return map[string]int64{"hits": hits.Value(), "limit": 100}
}

func init() {
	expvar.Publish("pending", expvar.Func(pending))
	expvar.Publish("version", expvar.Func(func() any { return []string{"v1", "beta"} }))
}

func main() {
	hits.Add(3)
	f := expvar.Func(pending)
	fmt.Println(f.String(), expvar.Get("version").String())

	var wg sync.WaitGroup
	var body string
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		http.DefaultServeMux.ServeHTTP(rec, httptest.NewRequest("GET", "/debug/vars", nil))
		body = rec.Body.String()
	}()
	wg.Wait()
	var vars map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &vars); err != nil {
		fmt.Println("bad JSON:", err)
		return
	}
	fmt.Println(string(vars["pending"]), string(vars["version"]), string(vars["hits"]))
	v := expvar.Get("pending").(expvar.Func).Value().(map[string]int64)
	fmt.Println(v["hits"], v["limit"])
}
