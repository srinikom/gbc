package main

// Time.String and the monotonic clock reading (docs/design/0035-time-
// timers-context.md decision 1): Now carries a reading printed as
// " m=+<seconds since start>"; Add keeps it, Round(0), In, UTC, Local and
// AddDate drop it, as in Go. The readings change every run, so the
// program prints their shape.

import (
	"fmt"
	"strings"
	"time"
)

// shape replaces digits with '9' after " m=", so the output is stable.
func shape(t time.Time) string {
	s := t.String()
	i := strings.Index(&s, &" m=")
	if i < 0 {
		return "no reading"
	}
	b := []byte(s[i:])
	for k := range b {
		if b[k] >= '0' && b[k] <= '9' {
			b[k] = '9'
		}
	}
	return string(b)
}

func main() {
	now := time.Now()
	later := now.Add(1500 * time.Millisecond)
	earlier := now.Add(-time.Hour)
	fmt.Println(shape(now), shape(later), shape(earlier))
	fmt.Println(shape(now.Round(0)), shape(now.UTC()), shape(now.In(time.UTC)), shape(now.Local()), shape(now.AddDate(0, 0, 1)), shape(now.Truncate(time.Hour)))
	fmt.Println(later.Sub(now), now.Sub(earlier), later.After(now), now.Equal(now.Round(0)))
	el := time.Since(now)
	fmt.Println(el >= 0, el < time.Minute, time.Until(later) > 0)
	t := time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)
	fmt.Println(t, shape(t))
	fmt.Printf("%v|%s|%d|%#v\n", t, t, t.Year(), t.Add(5*time.Nanosecond))
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"fmt"
//		"strings"
//		"time"
//	)
//
//	func shape(t time.Time) string {
//		s := t.String()
//		i := strings.Index(s, " m=")
//		if i < 0 {
//			return "no reading"
//		}
//		b := []byte(s[i:])
//		for k := range b {
//			if b[k] >= '0' && b[k] <= '9' {
//				b[k] = '9'
//			}
//		}
//		return string(b)
//	}
//
//	func main() {
//		now := time.Now()
//		later := now.Add(1500 * time.Millisecond)
//		earlier := now.Add(-time.Hour)
//		fmt.Println(shape(now), shape(later), shape(earlier))
//		fmt.Println(shape(now.Round(0)), shape(now.UTC()), shape(now.In(time.UTC)), shape(now.Local()), shape(now.AddDate(0, 0, 1)), shape(now.Truncate(time.Hour)))
//		fmt.Println(later.Sub(now), now.Sub(earlier), later.After(now), now.Equal(now.Round(0)))
//		el := time.Since(now)
//		fmt.Println(el >= 0, el < time.Minute, time.Until(later) > 0)
//		t := time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)
//		fmt.Println(t, shape(t))
//		fmt.Printf("%v|%s|%d|%#v\n", t, t, t.Year(), t.Add(5*time.Nanosecond))
//	}
