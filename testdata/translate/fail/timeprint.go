package main

import (
	"fmt"
	"time"
)

type event struct {
	at   time.Time
	name string
}

func main() {
	now := time.Now()
	fmt.Println(now) // CANNOT "printing a time.Time is not supported yet"
	e := event{at: now, name: "start"}
	fmt.Printf("%v\n", e) // CANNOT "printing a time.Time is not supported yet"
	fmt.Println(now.Unix() > 0, time.Since(now) < time.Hour)
}
