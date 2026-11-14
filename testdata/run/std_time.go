// gocompat
package main

// time (docs/design/0015-stdlib-io.md): Duration arithmetic and
// formatting, Unix times, monotonic Sub/Since. Also valid Go; the output
// is deterministic.

import (
	"fmt"
	"time"
)

func main() {
	ds := []time.Duration{0, 1, 999, time.Microsecond, 1500, 1500 * time.Microsecond,
		time.Second, 61 * time.Second, 90 * time.Minute, 100*time.Hour + 30*time.Second + 5,
		-3*time.Hour - 2*time.Millisecond, 1<<63 - 1, -1 << 63}
	for _, d := range ds {
		fmt.Println(d.String(), d.Nanoseconds(), d.Microseconds(), d.Milliseconds(), d.Seconds(), d.Minutes(), d.Hours())
		fmt.Println(" ", d.Round(time.Second).String(), d.Round(time.Hour).String(), d.Truncate(time.Minute).String(), d.Abs().String())
	}
	fmt.Println(time.Duration(2500)*time.Millisecond/time.Second, (2 * time.Hour).Minutes())

	u := time.Unix(1700000000, 123456789)
	v := u.Add(90 * time.Minute)
	fmt.Println(u.Unix(), u.UnixMilli(), u.UnixMicro(), u.UnixNano(), u.Nanosecond())
	fmt.Println(v.Sub(u).String(), u.Sub(v).String(), v.After(u), v.Before(u), u.Equal(u), u.Equal(v))
	fmt.Println(time.Unix(-1, 0).Unix(), time.Unix(-1, 0).UnixMilli(), time.UnixMilli(-1500).Unix(), time.UnixMilli(-1500).Nanosecond())

	start := time.Now()
	time.Sleep(3 * time.Millisecond)
	el := time.Since(start)
	later := start.Add(time.Hour)
	fmt.Println(el >= 3*time.Millisecond, el < 10*time.Second, time.Until(later) > 59*time.Minute, start.Before(time.Now()))
}
