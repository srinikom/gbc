// gocompat
//go:debug httpmuxgo121=0
package main

// Go 1.22 ServeMux patterns (M99 T7, docs/design/0078-os-net-http-
// slog-coverage.md decision 14): a REST-style item store with
// GET /items/{id}, POST /items/, DELETE /items/{id}, /files/{path...}
// and the exact root /{$}, served to concurrent clients; PathValue and
// Request.Pattern in handlers, 405 with Allow, 404 below the exact
// root, the /items redirect.

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
)

type store struct {
	mu    sync.Mutex
	items map[string]string
	next  int
}

var db = &store{items: map[string]string{}}

func (s *store) add(v string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	id := fmt.Sprint(s.next)
	s.items[id] = v
	return id
}

func (s *store) get(id string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.items[id]
	return v, ok
}

func (s *store) del(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.items[id]
	delete(s.items, id)
	return ok
}

func getItem(w http.ResponseWriter, r *http.Request) {
	v, ok := db.get(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	fmt.Fprintf(w, "item %s = %s (%s)", r.PathValue("id"), v, r.Pattern)
}

func postItem(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	id := db.add(string(b))
	w.WriteHeader(http.StatusCreated)
	fmt.Fprintf(w, "created %s", id)
}

func deleteItem(w http.ResponseWriter, r *http.Request) {
	if !db.del(r.PathValue("id")) {
		http.NotFound(w, r)
		return
	}
	fmt.Fprintf(w, "deleted %s", r.PathValue("id"))
}

func file(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "file %q", r.PathValue("path"))
}

func root(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, "root")
}

func do(method, url, body string) string {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		return err.Error()
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return fmt.Sprintf("%d %s allow=%q loc=%q", resp.StatusCode, strings.TrimSpace(string(b)), resp.Header.Get("Allow"), resp.Header.Get("Location"))
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", getItem)
	mux.HandleFunc("POST /items/", postItem)
	mux.HandleFunc("DELETE /items/{id}", deleteItem)
	mux.HandleFunc("/files/{path...}", file)
	mux.HandleFunc("/{$}", root)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// concurrent clients create items
	var wg sync.WaitGroup
	out := make(chan string, 8)
	for i := range 8 {
		wg.Go(func() {
			out <- do("POST", srv.URL+"/items/", fmt.Sprintf("v%d", i))
		})
	}
	wg.Wait()
	close(out)
	var created []string
	for s := range out {
		created = append(created, s[:len("201 created")])
	}
	sort.Strings(created)
	fmt.Println(created)

	// concurrent readers of every item
	got := make(chan string, 8)
	for i := range 8 {
		wg.Go(func() {
			r := do("GET", fmt.Sprintf("%s/items/%d", srv.URL, i+1), "")
			got <- r[:strings.Index(r, " = ")]
		})
	}
	wg.Wait()
	close(got)
	var res []string
	for r := range got {
		res = append(res, r)
	}
	sort.Strings(res)
	fmt.Println(res)

	for _, c := range [][3]string{
		{"POST", "/items/", "solo"},
		{"GET", "/items/9", ""},
		{"DELETE", "/items/3", ""},
		{"GET", "/items/3", ""},
		{"DELETE", "/items/3", ""},
		{"PUT", "/items/1", ""},
		{"GET", "/items", ""},
		{"GET", "/files/a/b/c.txt", ""},
		{"GET", "/files/", ""},
		{"GET", "/", ""},
		{"GET", "/nothing", ""},
		{"HEAD", "/items/1", ""},
	} {
		fmt.Println(c[0], c[1], "->", do(c[0], srv.URL+c[1], c[2]))
	}
}
