package main

import (
	"fmt"
	"time"
)

type event struct {
	at   time.Time
	name string
}

type Public struct {
	At   time.Time
	Name string
}

func main() {
	now := time.Now()
	fmt.Println(now.Round(0).IsZero()) // a Time itself prints as in Go (M39)
	e := event{at: now, name: "start"}
	fmt.Printf("%v\n", e) // CANNOT "printing a time.Time in an unexported struct field"
	fmt.Println([]event{e}) // CANNOT "printing a time.Time in an unexported struct field"
	p := Public{At: time.Unix(0, 0).UTC(), Name: "epoch"}
	fmt.Println(p, []Public{p})
	fmt.Println(now.Unix() > 0, time.Since(now) < time.Hour)
}
