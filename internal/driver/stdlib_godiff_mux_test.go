package driver_test

import (
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestStdDifferentialHTTPMux: Go 1.22 ServeMux patterns (M99 T7, 0078
// decision 14) over Go's own test tables (pattern_test.go,
// routing_tree_test.go, request_test.go, server_test.go, serve_test.go):
// pattern parse errors and their offsets, conflicts and their panic
// texts (the "registered at" locations normalized), matching and
// precedence (methods, HEAD over GET, hosts, {name}, {name...}, {$},
// escaped segments), 405 with Allow, redirects for /dir and unclean
// paths (query kept, host patterns, CONNECT), Request.Pattern,
// PathValue and SetPathValue, Handler's patterns.
func TestStdDifferentialHTTPMux(t *testing.T) {
	goDiffRun(t, httpMuxProg)
}

const httpMuxProg = `
//go:debug httpmuxgo121=0
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
)

var names = []string{"a", "b", "c", "d", "x", "y", "z", "w", "user", "id", "p", "name", "other", "rest", "path"}

func normalize(s string) string {
	for {
		i := strings.Index(s, " (registered at ")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], ")")
		s = s[:i] + s[i+j+1:]
	}
}

func handle(mux *http.ServeMux, pat string) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("register %q: panic: %s\n", pat, normalize(fmt.Sprint(r)))
		}
	}()
	name := pat
	mux.HandleFunc(pat, func(w http.ResponseWriter, r *http.Request) {
		var vs []string
		for _, n := range names {
			if v := r.PathValue(n); v != "" {
				vs = append(vs, n+"="+v)
			}
		}
		fmt.Fprintf(w, "handler %s pattern %s values %v", name, r.Pattern, vs)
	})
}

func newMux(pats ...string) *http.ServeMux {
	mux := http.NewServeMux()
	for _, p := range pats {
		handle(mux, p)
	}
	return mux
}

func serve(mux *http.ServeMux, method, host, target string) {
	req := httptest.NewRequest(method, target, nil)
	if host != "" {
		req.Host = host
	}
	_, pat := mux.Handler(req)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	fmt.Printf("%s %s %s -> [%s] %d loc=%q allow=%q %q\n", method, host, target, pat, rec.Code,
		rec.Header().Get("Location"), rec.Header().Get("Allow"), strings.TrimSpace(rec.Body.String()))
}

func main() {
	// parse errors (pattern_test.go TestParsePatternError)
	for _, p := range []string{"", "A=B /", " ", "/{w}x", "/x{w}", "/{wx", "/a/{/}/c", "/a/{%61}/c", "/{a$}", "/{}",
		"POST a.com/x/{}/y", "/{...}", "/{$...}", "/{$}/", "/{$}/x", "/abc/{$}/x", "/{a...}/", "/{a...}/x", "{a}/b",
		"/a/{x}/b/{x...}", "GET //", "GET /a/../b", "x", "GET", "GET\t /a", "/{1x}", "/{_x1}", "/{é}"} {
		handle(http.NewServeMux(), p)
	}

	// conflicts (TestConflictsWith, TestDescribeConflict)
	pairs := [][2]string{
		{"/a", "/a"}, {"/a", "/ab"}, {"/a/b/cd", "/a/b/cd"}, {"/a/b/cd", "/a/b/c"}, {"/a/b/c", "/a/c/c"},
		{"/{x}", "/{y}"}, {"/{x}", "/a"}, {"/{x}/{y}", "/{x}/a"}, {"/{x}/{y}", "/{x}/a/b"}, {"/{x}", "/a/{y}"},
		{"/{x}/{y}", "/{x}/a/"}, {"/{x}", "/a/{y...}"}, {"/{x}/a/{y}", "/{x}/a/{y...}"}, {"/{x}/{y}", "/{x}/a/{$}"},
		{"/{x}/{y}/{$}", "/{x}/a/{$}"}, {"/a/{x}", "/{x}/b"}, {"/", "GET /"}, {"/", "GET /foo"}, {"GET /", "GET /foo"},
		{"GET /", "/foo"}, {"GET /foo", "HEAD /"}, {"/a/{x}", "/a/{y}"}, {"/", "/{m...}"}, {"/a/{x}", "/{y}/b"},
		{"/a", "GET /{x}"}, {"GET /a", "HEAD /"}, {"POST /", "/a"},
		{"/a/{z}/", "/{z}/a/"}, {"/a/{z}/{m...}", "/{z}/a/"}, {"/{z}/{$}", "/a/"}, {"/{z}/{$}", "/a/{x...}"},
		{"/a/{z}/{$}", "/{z}/a/"}, {"/a/{x}/b/{y...}", "/{x}/c/{y...}"}, {"/a/{x}/b/", "/{x}/c/{y...}"},
		{"/a/{x}/b/{$}", "/{x}/c/{y...}"}, {"/a/{z}/{x...}", "/{z}/b/{y...}"}, {"/{a}/a/", "/a/{z}/"},
		{"/a/", "/{z}/{$}"}, {"/a/{foo...}", "/{z}/{$}"}, {"/a/{c}/b/", "/{x}/c/{y...}"},
		{"a.com/x", "b.com/x"}, {"a.com/x", "a.com/{y}"}, {"a.com/{y}", "a.com/{z}"},
	}
	for _, p := range pairs {
		a, b := p[0]+"", p[1]+""
		newMux(a, b)
		a, b = p[1]+"", p[0]+""
		newMux(a, b)
	}

	// matching (TestRoutingNodeMatch)
	m1 := newMux("/a", "/a/b", "/a/{x}", "/a/b/{y}", "/a/b/{$}", "/a/b/{x...}", "/g/h/i", "/g/{x}/j")
	for _, c := range [][2]string{{"GET", "/a"}, {"Get", "/b"}, {"Get", "/a/b"}, {"Get", "/a/c"}, {"Get", "/a/b/"},
		{"Get", "/a/b/c"}, {"Get", "/a/b/c/d"}, {"Get", "/g/h/i"}, {"Get", "/g/h/j"}, {"GET", "/g/h"}, {"GET", "/g/x/j/"}} {
		serve(m1, c[0], "", c[1])
	}
	m2 := newMux("/item/", "POST /item/{user}", "GET /item/{user}", "/item/{user}", "/item/{user}/{id}",
		"/item/{user}/new", "/item/{$}", "POST alt.com/item/{user}", "GET /headwins", "HEAD /headwins", "/path/{p...}")
	for _, c := range [][3]string{{"GET", "", "/item/jba"}, {"POST", "", "/item/jba"}, {"HEAD", "", "/item/jba"},
		{"get", "", "/item/jba"}, {"POST", "", "/item/jba/17"}, {"GET", "", "/item/jba/new"}, {"GET", "", "/item/"},
		{"GET", "", "/item/jba/17/line2"}, {"POST", "alt.com", "/item/jba"}, {"GET", "alt.com", "/item/jba"},
		{"POST", "alt.com:8080", "/item/jba"}, {"GET", "", "/item"}, {"GET", "", "/headwins"}, {"HEAD", "", "/headwins"},
		{"GET", "", "/path/to/file"}, {"GET", "", "/path/*"}, {"GET", "", "/path/a%2Fb/c"}, {"GET", "", "/item?q=1"}} {
		serve(m2, c[0], c[1], c[2])
	}
	for _, pats := range [][]string{{"/a/b/{$}"}, {"/a/b/{w}"}, {"/a/b/{w...}"}, {"/a/b/{$}", "/a/b/{w}", "/a/b/{w...}"}} {
		m := newMux(pats...)
		for _, p := range []string{"/a/b", "/a/b/", "/a/b/c", "/a/b/c/d"} {
			serve(m, "GET", "", p)
		}
	}

	// 405 and Allow (TestMatchingMethods)
	serve(newMux("POST /"), "GET", "", "/foo")
	serve(newMux("GET /"), "POST", "", "/foo")
	hosts := newMux("GET a.com/", "PUT b.com/", "POST /foo/{x}")
	serve(hosts, "DELETE", "", "/foo")
	serve(hosts, "DELETE", "", "/foo/bar")
	serve(hosts, "DELETE", "a.com", "/foo/bar")
	serve(hosts, "DELETE", "b.com", "/bar")
	serve(newMux("GET /x/", "PUT /x/{y}"), "POST", "", "/x")
	serve(newMux("GET /x/", "PUT /x/{y}"), "POST", "", "/x/z")

	// redirects (serve_test.go)
	r := newMux("/dir/", "/dir2/{$}", "a.com/h/", "GET /m/", "/exact", "/q/")
	for _, c := range [][3]string{{"GET", "", "/dir"}, {"GET", "", "/dir?x=1&y=2"}, {"POST", "", "/dir"}, {"GET", "", "/dir2"},
		{"GET", "a.com", "/h"}, {"GET", "b.com", "/h"}, {"GET", "", "/m"}, {"POST", "", "/m"}, {"GET", "", "/exact/"},
		{"GET", "", "/dir/../exact"}, {"GET", "", "/dir//x"}, {"GET", "", "/dir/./x?k=v"}, {"GET", "", "//dir"},
		{"GET", "", "/q?a=%20b"}, {"GET", "", "/dir/x/.."}, {"CONNECT", "", "/dir"}, {"CONNECT", "", "/dir/../exact"}} {
		serve(r, c[0], c[1], c[2])
	}

	// escaped paths and patterns (TestEscapedPathsAndPatterns)
	e := newMux("/a", "/%62", "/%7B/%7D", "/%x")
	for _, p := range []string{"/a", "/%61", "/b", "/%62", "/{/}", "/%7b/}", "/{/%7d", "/%7B/%7D", "/%25x", "/%2562"} {
		serve(e, "GET", "", p)
	}

	// PathValue and Pattern (TestPathValueAndPattern)
	serve(newMux("/{a}/is/{b}/{c...}"), "GET", "", "/now/is/the/time/for/all")
	pv := newMux("/names/{name}/{other...}")
	for _, p := range []string{"/names/%2fjohn/address", "/names/john%2Fdoe/there/is%2F/more", "/names/n/*"} {
		serve(pv, "GET", "", p)
	}

	// SetPathValue (TestSetPathValue)
	sp := http.NewServeMux()
	sp.HandleFunc("/a/{b}/c/{d...}", func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("b", "X")
		r.SetPathValue("d", "Y")
		r.SetPathValue("a", "Z")
		fmt.Fprintln(w, r.PathValue("a"), r.PathValue("b"), r.PathValue("d"), r.PathValue("none") == "")
	})
	serve(sp, "GET", "", "/a/b/c/d/e")
	req := httptest.NewRequest("GET", "/x", nil)
	fmt.Printf("%q %q\n", req.PathValue("x"), req.Pattern)
	req.SetPathValue("x", "1")
	fmt.Printf("%q\n", req.PathValue("x"))
	req2 := req.Clone(req.Context())
	fmt.Printf("%q\n", req2.PathValue("x"))

	// the default mux and misc
	serve(newMux("/"), "GET", "", "/anything")
	serve(newMux("/"), "OPTIONS", "", "*")
	handle(http.DefaultServeMux, "GET /default/{id}")
	serve(http.DefaultServeMux, "GET", "", "/default/7")
	serve(http.DefaultServeMux, "GET", "", "/other")
}
`

// FuzzHTTPMuxPattern registers the patterns of the input (split at
// '|', at most two) in a new ServeMux and compares the panics (parse
// errors and conflicts, "registered at" locations cut) and the
// Request.Pattern and PathValue of a GET of the first pattern's text
// as a path with GBC's and Go's.
func FuzzHTTPMuxPattern(f *testing.F) {
	for _, s := range []string{"/", "GET /a/{x}", "/a/{x...}|/a/b", "/{$}", "a.com/x|/x", "/{x}/{y}|/{x}/a/b",
		"POST /a/{x}/c|GET /a/b/{y}", "/a/{%61}", "/{a$}", "GET //", "/a/../b", "/{é}|/{x}", "HEAD /x|GET /x"} {
		f.Add(s)
	}
	c := startCoproc(f, "muxpattern", httpMuxFuzzProg)
	f.Fuzz(func(t *testing.T, s string) {
		if strings.ContainsAny(s, "\n") || !utf8.ValidString(s) {
			return
		}
		got := c.ask(t, hex.EncodeToString([]byte(s)))
		if want := muxPatternAnswer(s); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", s, got, want)
		}
	})
}

// muxPatternAnswer is the fuzz program's answer, computed by Go (the
// same code as answer in httpMuxFuzzProg).
func muxPatternAnswer(s string) string {
	out := ""
	mux := http.NewServeMux()
	pats := strings.SplitN(s, "|", 2)
	for _, p := range pats {
		out += muxRegister(mux, p)
	}
	target := pats[0]
	if i := strings.IndexByte(target, '/'); i >= 0 {
		target = target[i:]
	} else {
		target = "/"
	}
	if u, err := url.ParseRequestURI(target); err == nil && strings.HasPrefix(u.Path, "/") {
		req := &http.Request{Method: "GET", URL: u, Host: "a.com"}
		_, pat := mux.Handler(req)
		out += fmt.Sprintln("handler", pat)
	}
	return out
}

func muxRegister(mux *http.ServeMux, p string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprintln("panic", muxNormalize(fmt.Sprint(r)))
		}
	}()
	mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {})
	return fmt.Sprintln("ok")
}

func muxNormalize(s string) string {
	for {
		i := strings.Index(s, " (registered at ")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], ")")
		s = s[:i] + s[i+j+1:]
	}
}

const httpMuxFuzzProg = `//go:debug httpmuxgo121=0
package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
)

func normalize(s string) string {
	for {
		i := strings.Index(s, " (registered at ")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], ")")
		s = s[:i] + s[i+j+1:]
	}
}

func register(mux *http.ServeMux, p string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprintln("panic", normalize(fmt.Sprint(r)))
		}
	}()
	mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {})
	return fmt.Sprintln("ok")
}

func answer(s string) string {
	out := ""
	mux := http.NewServeMux()
	pats := strings.SplitN(s, "|", 2)
	for _, p := range pats {
		out += register(mux, p)
	}
	target := pats[0]
	if i := strings.IndexByte(target, '/'); i >= 0 {
		target = target[i:]
	} else {
		target = "/"
	}
	if u, err := url.ParseRequestURI(target); err == nil && strings.HasPrefix(u.Path, "/") {
		req := &http.Request{Method: "GET", URL: u, Host: "a.com"}
		_, pat := mux.Handler(req)
		out += fmt.Sprintln("handler", pat)
	}
	return out
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println("bad query")
			fmt.Println(".")
			continue
		}
		fmt.Print(answer(string(data)))
		fmt.Println(".")
	}
}
`
