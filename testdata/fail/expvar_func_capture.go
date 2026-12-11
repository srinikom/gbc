package main

// expvar.Func (M81 T6, docs/design/0081-image.md "Amends 0013 and
// 0048"): a Func is a static function value, a named function or a
// function literal that captures nothing; a literal capturing a local,
// a function variable and an owning closure are rejected where they are
// converted.

import (
	"expvar"
	"time"
)

func main() {
	start := time.Now()
	expvar.Publish("up", expvar.Func(func() any { return time.Since(start).Seconds() })) // ERROR send "cannot use a closure that captures start as type expvar.Func in conversion: only named functions and function literals that capture nothing are static function values"
	g := func() any { return 1 }
	expvar.Publish("g", expvar.Func(g))                    // ERROR send "only named functions and function literals that capture nothing are static function values"
	var f expvar.Func = func() any { return start.Unix() } // ERROR send "only named functions and function literals that capture nothing are static function values"
	_ = f
}
