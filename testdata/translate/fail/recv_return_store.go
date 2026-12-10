package main

// docs/design/0072-translator-corpus-gaps-4.md decision 3: a method
// that returns its receiver but also stores it (gorilla/mux's
// Route.Name keeping the route in a map it reaches) is not
// receiver-returning: no //gbc:result r is inferred for it (whose own
// check rejected it: "r is also stored or reassigned"), and the store
// is reported in the checker's words.

import "fmt"

type Route struct {
	name        string
	err         error
	namedRoutes map[string]*Route
}

func (r *Route) Name(name string) *Route {
	if r.err == nil {
		r.name = name
		r.namedRoutes[name] = r // CANNOT "cannot use r (type mut[Route]) as type *Route in assignment"
	}
	return r // CANNOT "cannot use r (type mut[Route]) as type *Route in return statement"
}

func main() {
	r := &Route{namedRoutes: map[string]*Route{}}
	r.Name("a")
	fmt.Println(r.name)
}
