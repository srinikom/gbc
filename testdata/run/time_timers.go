package main

// Timers and tickers in the scheduler (docs/design/0035-time-timers-
// context.md decisions 4 and 5): a timer sends the time on its channel
// without blocking; Stop and Reset report whether the timer was pending
// and discard a value not yet received (Go 1.23); After in select;
// tickers with Stop and Reset; AfterFunc runs its closure on its own
// goroutine; the channels of After and Tick are collected with their
// last handle (the leak check runs at exit); a goroutine waiting on a
// timer is not deadlocked.

import (
	"fmt"
	"time"
)

func main() {
	start := time.Now()
	t := time.NewTimer(20 * time.Millisecond)
	v := <-t.C // main alone, waiting on a timer: not a deadlock
	fmt.Println("timer fired:", v.Sub(start) >= 20*time.Millisecond, v.Location())
	fmt.Println("stop after receive:", t.Stop(), "reset:", t.Reset(5*time.Millisecond))
	<-t.C

	// a value sent but not received is discarded by Stop, which reports it
	t2 := time.NewTimer(time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	fmt.Println("len, cap:", len(t2.C), cap(t2.C), "stop:", t2.Stop())
	select {
	case <-t2.C:
		fmt.Println("stale value")
	default:
		fmt.Println("no stale value")
	}
	t3 := time.NewTimer(time.Hour)
	fmt.Println("stop pending:", t3.Stop(), "again:", t3.Stop(), "reset:", t3.Reset(time.Millisecond))
	<-t3.C

	// After in select: the first ready case wins
	results := make(chan string, 1)
	res := clone(results)
	go func() {
		time.Sleep(5 * time.Millisecond)
		res <- "result"
	}()
	select {
	case r := <-results:
		fmt.Println(r)
	case <-time.After(time.Second):
		fmt.Println("timeout")
	}
	select {
	case r := <-results:
		fmt.Println(r)
	case <-time.After(10 * time.Millisecond):
		fmt.Println("timeout")
	}

	// tickers
	tk := time.NewTicker(2 * time.Millisecond)
	n := 0
	for range tk.C {
		n++
		if n == 5 {
			break
		}
	}
	tk.Stop()
	time.Sleep(10 * time.Millisecond)
	select {
	case <-tk.C:
		fmt.Println("tick after Stop")
	default:
		fmt.Println("ticks:", n, "none after Stop")
	}
	tk.Reset(3 * time.Millisecond)
	<-tk.C
	<-tk.C
	fmt.Println("ticks after Reset")

	// AfterFunc: f runs on its own goroutine; Stop cancels it
	done := make(chan string)
	d1 := clone(done)
	time.AfterFunc(5*time.Millisecond, &func() { d1 <- "afterfunc ran" })
	fmt.Println(<-done)
	cancelled := time.AfterFunc(time.Hour, &func() { fmt.Println("never") })
	fmt.Println("stop afterfunc:", cancelled.Stop())
	d2 := clone(done)
	again := time.AfterFunc(time.Hour, &func() { d2 <- "after reset" })
	fmt.Println("reset afterfunc:", again.Reset(time.Millisecond))
	fmt.Println(<-done)
	time.AfterFunc(time.Hour, &func() { fmt.Println("pending at exit") })

	// timers whose channels are dropped are collected (checked at exit)
	for i := 0; i < 1000; i++ {
		c := time.After(time.Hour)
		k := time.Tick(time.Hour)
		_, _ = c, k
	}
	fmt.Println("nil tick:", time.Tick(0) == nil)
	fmt.Println("elapsed under a second:", time.Since(start) < time.Second)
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
//	func main() {
//		start := time.Now()
//		t := time.NewTimer(20 * time.Millisecond)
//		v := <-t.C
//		fmt.Println("timer fired:", v.Sub(start) >= 20*time.Millisecond, v.Location())
//		fmt.Println("stop after receive:", t.Stop(), "reset:", t.Reset(5*time.Millisecond))
//		<-t.C
//
//		t2 := time.NewTimer(time.Millisecond)
//		time.Sleep(10 * time.Millisecond)
//		fmt.Println("len, cap:", len(t2.C), cap(t2.C), "stop:", t2.Stop())
//		select {
//		case <-t2.C:
//			fmt.Println("stale value")
//		default:
//			fmt.Println("no stale value")
//		}
//		t3 := time.NewTimer(time.Hour)
//		fmt.Println("stop pending:", t3.Stop(), "again:", t3.Stop(), "reset:", t3.Reset(time.Millisecond))
//		<-t3.C
//
//		results := make(chan string, 1)
//		go func() {
//			time.Sleep(5 * time.Millisecond)
//			results <- "result"
//		}()
//		select {
//		case r := <-results:
//			fmt.Println(r)
//		case <-time.After(time.Second):
//			fmt.Println("timeout")
//		}
//		select {
//		case r := <-results:
//			fmt.Println(r)
//		case <-time.After(10 * time.Millisecond):
//			fmt.Println("timeout")
//		}
//
//		tk := time.NewTicker(2 * time.Millisecond)
//		n := 0
//		for range tk.C {
//			n++
//			if n == 5 {
//				break
//			}
//		}
//		tk.Stop()
//		time.Sleep(10 * time.Millisecond)
//		select {
//		case <-tk.C:
//			fmt.Println("tick after Stop")
//		default:
//			fmt.Println("ticks:", n, "none after Stop")
//		}
//		tk.Reset(3 * time.Millisecond)
//		<-tk.C
//		<-tk.C
//		fmt.Println("ticks after Reset")
//
//		done := make(chan string)
//		time.AfterFunc(5*time.Millisecond, func() { done <- "afterfunc ran" })
//		fmt.Println(<-done)
//		cancelled := time.AfterFunc(time.Hour, func() { fmt.Println("never") })
//		fmt.Println("stop afterfunc:", cancelled.Stop())
//		again := time.AfterFunc(time.Hour, func() { done <- "after reset" })
//		fmt.Println("reset afterfunc:", again.Reset(time.Millisecond))
//		fmt.Println(<-done)
//		time.AfterFunc(time.Hour, func() { fmt.Println("pending at exit") })
//
//		for i := 0; i < 1000; i++ {
//			c := time.After(time.Hour)
//			k := time.Tick(time.Hour)
//			_, _ = c, k
//		}
//		fmt.Println("nil tick:", time.Tick(0) == nil)
//		fmt.Println("elapsed under a second:", time.Since(start) < time.Second)
//	}
