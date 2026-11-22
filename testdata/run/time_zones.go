package main

// Time zones (docs/design/0035-time-timers-context.md decision 2):
// Location is a Copy handle to an interned zone (Go's *time.Location),
// so Time is Copy; LoadLocation reads the system's TZif files and
// returns Go's errors; Date normalizes and resolves DST gaps and
// overlaps as Go does; FixedZone returns the same handle for the same
// name and offset.

import (
	"fmt"
	"time"
)

type event struct {
	name string
	at   time.Time
}

func describe(t time.Time) {
	name, off := t.Zone()
	y, m, d := t.Date()
	fmt.Println(t.Location(), y, m, d, t.Hour(), t.Minute(), name, off, t.IsDST(), t.Weekday(), t.YearDay())
}

func main() {
	ny, err := time.LoadLocation(&"America/New_York")
	if err != nil {
		fmt.Println(err)
		return
	}
	syd, _ := time.LoadLocation(&"Australia/Sydney")
	t := time.Date(2024, time.March, 10, 1, 30, 0, 0, ny)
	describe(t)
	describe(t.Add(time.Hour))      // across the spring-forward gap
	describe(t.In(syd))              // the same instant elsewhere
	describe(t.UTC())
	gap := time.Date(2024, time.March, 10, 2, 30, 0, 0, ny) // does not exist
	describe(gap)
	fall := time.Date(2024, time.November, 3, 1, 30, 0, 0, ny) // happens twice
	describe(fall)
	describe(fall.Add(time.Hour))
	describe(time.Date(2023, 14, 35, 26, 61, 0, 0, syd)) // normalized

	// Time is Copy: values, struct fields and slices of them
	events := []event{{"launch", t}, {"review", t.AddDate(0, 1, 0)}}
	copied := events[1].at
	for i := range events {
		fmt.Println(events[i].name, events[i].at.Month(), events[i].at.Day())
	}
	fmt.Println(copied.Equal(events[1].at), copied.Sub(t), copied.After(t))

	ist := time.FixedZone(&"IST", 5*3600+1800)
	fmt.Println(ist, time.FixedZone(&"IST", 5*3600+1800), t.In(ist).Hour(), t.In(ist).Minute())
	bad := []string{"Mars/Olympus", "../etc/passwd", "America"}
	for i := range bad {
		_, err := time.LoadLocation(&bad[i])
		fmt.Println(err)
	}
	utc, _ := time.LoadLocation(&"")
	fmt.Println(utc, time.Unix(0, 0).In(utc).Year())
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"fmt"
//		"time"
//	)
//
//	type event struct {
//		name string
//		at   time.Time
//	}
//
//	func describe(t time.Time) {
//		name, off := t.Zone()
//		y, m, d := t.Date()
//		fmt.Println(t.Location(), y, m, d, t.Hour(), t.Minute(), name, off, t.IsDST(), t.Weekday(), t.YearDay())
//	}
//
//	func main() {
//		ny, err := time.LoadLocation("America/New_York")
//		if err != nil {
//			fmt.Println(err)
//			return
//		}
//		syd, _ := time.LoadLocation("Australia/Sydney")
//		t := time.Date(2024, time.March, 10, 1, 30, 0, 0, ny)
//		describe(t)
//		describe(t.Add(time.Hour))
//		describe(t.In(syd))
//		describe(t.UTC())
//		gap := time.Date(2024, time.March, 10, 2, 30, 0, 0, ny)
//		describe(gap)
//		fall := time.Date(2024, time.November, 3, 1, 30, 0, 0, ny)
//		describe(fall)
//		describe(fall.Add(time.Hour))
//		describe(time.Date(2023, 14, 35, 26, 61, 0, 0, syd))
//
//		events := []event{{"launch", t}, {"review", t.AddDate(0, 1, 0)}}
//		copied := events[1].at
//		for i := range events {
//			fmt.Println(events[i].name, events[i].at.Month(), events[i].at.Day())
//		}
//		fmt.Println(copied.Equal(events[1].at), copied.Sub(t), copied.After(t))
//
//		ist := time.FixedZone("IST", 5*3600+1800)
//		fmt.Println(ist, time.FixedZone("IST", 5*3600+1800), t.In(ist).Hour(), t.In(ist).Minute())
//		for _, bad := range []string{"Mars/Olympus", "../etc/passwd", "America"} {
//			_, err := time.LoadLocation(bad)
//			fmt.Println(err)
//		}
//		utc, _ := time.LoadLocation("")
//		fmt.Println(utc, time.Unix(0, 0).In(utc).Year())
//	}
