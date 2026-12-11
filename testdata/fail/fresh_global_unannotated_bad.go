package main

// docs/design/0074-globals-written-after-start.md decision 5 (a): only
// library globals annotated as stateless singletons (crypto/rand.Reader)
// are copied as fresh values. Another package's interface global keeps
// 0013's rule (stateful library values: fresh_global_stateful_bad.go).

import (
	"fmt"
	"net/http"
)

var rt = http.DefaultTransport // ERROR send "package-level variable rt of interface type http.RoundTripper must be initialized from a concrete value"

func main() { fmt.Println(rt != nil) }
