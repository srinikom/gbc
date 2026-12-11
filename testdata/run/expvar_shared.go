// gocompat

// expvar (M81 T5, docs/design/0080-html-template-expvar-suffixarray.md
// decisions 3 (a) and 4): a counter published from a package-level
// initializer is incremented by several goroutines while a handler
// serves /debug/vars from another; *expvar.Int and the handle Map.Get
// returns are arc handles of the same variable, so two goroutines
// updating one Map entry through Get handles both count.
package main

import (
	"encoding/json"
	"expvar"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

var requests = expvar.NewInt("requests")

var stats = expvar.NewMap("stats")

func init() {
	stats.Add("hits", 0)
}

// read serves /debug/vars and returns the value of requests it shows.
func read() int64 {
	rec := httptest.NewRecorder()
	expvar.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/debug/vars", nil))
	var vars map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &vars); err != nil {
		fmt.Println("bad JSON:", err)
		return -1
	}
	n, _ := vars["requests"].(float64)
	return int64(n)
}

func main() {
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				requests.Add(1)
			}
		}()
	}
	// a reader serving the variables while the counter changes
	wg.Add(1)
	go func() {
		defer wg.Done()
		last := int64(0)
		for i := 0; i < 20; i++ {
			n := read()
			if n < last || n > 2000 {
				fmt.Println("reader saw", n, "after", last)
			}
			last = n
		}
	}()
	// two goroutines updating one Map entry through Get handles
	for g := 0; g < 2; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h := stats.Get("hits").(*expvar.Int)
			for i := 0; i < 300; i++ {
				h.Add(1)
			}
		}()
	}
	wg.Wait()
	fmt.Println("requests", requests.Value(), read())
	fmt.Println("stats", stats.String())
	fmt.Println(strings.Contains(expvar.Get("stats").String(), `"hits": 600`))
	rec := httptest.NewRecorder()
	http.DefaultServeMux.ServeHTTP(rec, httptest.NewRequest("GET", "/debug/vars", nil))
	fmt.Println(rec.Code, strings.Contains(rec.Body.String(), "\"requests\": 2000"))
}
