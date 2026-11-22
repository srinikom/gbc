package main

// context (docs/design/0035-time-timers-context.md decision 6): a
// Context is a cloneable interface (0039) of handles to shared nodes.
// Cancellation trees (a parent cancels its descendants, a child never its
// parent), WithTimeout and WithDeadline firing, a parent's earlier
// deadline, WithValue lookups (shadowing, distinct key types, empty
// struct keys), AfterFunc and its stop function, cancel causes,
// WithoutCancel, and contexts passed to goroutines with clone. Runs on
// both goroutine runtimes under the leak check.

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type key string

type otherKey string

type emptyKey struct{}

var errQuota = errors.New("quota exceeded")

func errs(names ref[[]string], ctxs ref[[]context.Context]) {
	for i := range *names {
		fmt.Printf("  %s: %v\n", (*names)[i], (*ctxs)[i].Err())
	}
}

func tree() {
	fmt.Println("tree:")
	root, cancelRoot := context.WithCancel(context.Background())
	a, cancelA := context.WithCancel(clone(root))
	b := context.WithValue(clone(a), key("k"), "v")
	c, cancelC := context.WithTimeout(clone(b), time.Hour)
	sib, cancelSib := context.WithCancel(clone(root))
	names := []string{"root", "a", "b", "c", "sibling"}
	ctxs := []context.Context{clone(root), clone(a), clone(b), clone(c), clone(sib)}
	errs(&names, &ctxs)
	cancelC() // a leaf: nothing else
	fmt.Println(" after cancelC:", c.Err(), a.Err())
	cancelA()
	<-b.Done()
	fmt.Println(" after cancelA:")
	errs(&names, &ctxs)
	fmt.Println(" c still has its value:", c.Value(key("k")))
	cancelRoot()
	<-sib.Done()
	fmt.Println(" after cancelRoot:")
	errs(&names, &ctxs)
	cancelSib()
	cancelA() // again: no effect
	fmt.Println(" names:", root, sib)
}

func worker(ctx context.Context, id int, started chan<- int, result chan<- string) {
	started <- id
	for {
		select {
		case <-ctx.Done():
			result <- fmt.Sprintf("worker %d: %v", id, ctx.Err())
			return
		case <-time.After(time.Millisecond):
		}
	}
}

func goroutines() {
	fmt.Println("goroutines:")
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan int)
	result := make(chan string)
	for id := 1; id <= 3; id++ {
		go worker(clone(ctx), id, clone(started), clone(result))
	}
	for i := 0; i < 3; i++ {
		<-started
	}
	cancel()
	got := map[string]bool{}
	for i := 0; i < 3; i++ {
		got[<-result] = true
	}
	fmt.Println(" ", got["worker 1: context canceled"], got["worker 2: context canceled"], got["worker 3: context canceled"])
}

func deadlines() {
	fmt.Println("deadlines:")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	select {
	case <-ctx.Done():
		fmt.Println("  timeout fired:", ctx.Err(), context.Cause(&ctx))
	case <-time.After(5 * time.Second):
		fmt.Println("  timeout did not fire")
	}
	past, cancelPast := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	fmt.Println("  past deadline:", past.Err())
	cancelPast()
	d := time.Now().Add(time.Hour)
	parent, cancelParent := context.WithDeadline(context.Background(), d)
	child, cancelChild := context.WithTimeout(clone(parent), 2*time.Hour)
	cd, ok := child.Deadline()
	fmt.Println("  child keeps the parent's earlier deadline:", ok, cd.Equal(d))
	_, ok = context.Background().Deadline()
	fmt.Println("  Background has a deadline:", ok)
	cancelChild()
	fmt.Println("  child canceled, parent:", child.Err(), parent.Err())
	cancelParent()
	tc, cancelTC := context.WithTimeoutCause(context.Background(), time.Millisecond, errQuota)
	<-tc.Done()
	fmt.Println("  timeout cause:", tc.Err(), context.Cause(&tc))
	cancelTC()
}

func values() {
	fmt.Println("values:")
	ctx := context.WithValue(context.Background(), key("user"), "ann")
	ctx = context.WithValue(ctx, key("role"), "admin")
	ctx = context.WithValue(ctx, key("user"), "bob") // shadows
	ctx = context.WithValue(ctx, &emptyKey{}, 42)
	fmt.Println(" ", ctx.Value(key("user")), ctx.Value(key("role")), ctx.Value(key("missing")))
	fmt.Println("  other key type:", ctx.Value(otherKey("user")), ctx.Value("user"))
	fmt.Println("  empty struct key:", ctx.Value(&emptyKey{}))
	c, cancel := context.WithCancel(clone(ctx))
	fmt.Println("  through a cancel context:", c.Value(key("role")))
	cancel()
	wc := context.WithoutCancel(c)
	fmt.Println("  WithoutCancel:", wc.Err(), wc.Value(key("user")), wc.Done() == nil)
}

func afterFuncs() {
	fmt.Println("AfterFunc:")
	ctx, cancel := context.WithCancel(context.Background())
	ran := make(chan string, 4)
	r1 := clone(ran)
	stop1 := context.AfterFunc(&ctx, &func() { r1 <- "first" })
	r2 := clone(ran)
	stop2 := context.AfterFunc(&ctx, &func() { r2 <- "second" })
	fmt.Println("  stop before cancel:", stop2())
	cancel()
	fmt.Println("  ran:", <-ran)
	fmt.Println("  stop after it ran:", stop1())
	r3 := clone(ran)
	stop3 := context.AfterFunc(&ctx, &func() { r3 <- "already canceled" })
	fmt.Println("  ran:", <-ran, stop3())
	bg := context.Background()
	stop4 := context.AfterFunc(&bg, &func() { fmt.Println("never") })
	fmt.Println("  Background stop:", stop4())
	select {
	case s := <-ran:
		fmt.Println("  unexpected:", s)
	case <-time.After(20 * time.Millisecond):
		fmt.Println("  nothing else ran")
	}
}

func causes() {
	fmt.Println("causes:")
	ctx, cancel := context.WithCancelCause(context.Background())
	child, cancelChild := context.WithCancel(clone(ctx))
	cancel(errQuota)
	cause := context.Cause(&ctx)
	fmt.Println(" ", ctx.Err(), cause, errors.Is(&cause, &errQuota))
	fmt.Println("  child:", child.Err(), context.Cause(&child))
	cancelChild()
	cancel(errors.New("later")) // no effect
	fmt.Println("  first cause stays:", context.Cause(&ctx))
	c2, cancel2 := context.WithCancelCause(context.Background())
	cancel2(nil)
	fmt.Println("  nil cause:", context.Cause(&c2))
	bg := context.Background()
	fmt.Println("  Background cause:", context.Cause(&bg))
}

func main() {
	tree()
	goroutines()
	deadlines()
	values()
	afterFuncs()
	causes()
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"context"
//		"errors"
//		"fmt"
//		"time"
//	)
//
//	type key string
//
//	type otherKey string
//
//	type emptyKey struct{}
//
//	var errQuota = errors.New("quota exceeded")
//
//	func errs(names []string, ctxs []context.Context) {
//		for i := range names {
//			fmt.Printf("  %s: %v\n", names[i], ctxs[i].Err())
//		}
//	}
//
//	func tree() {
//		fmt.Println("tree:")
//		root, cancelRoot := context.WithCancel(context.Background())
//		a, cancelA := context.WithCancel(root)
//		b := context.WithValue(a, key("k"), "v")
//		c, cancelC := context.WithTimeout(b, time.Hour)
//		sib, cancelSib := context.WithCancel(root)
//		names := []string{"root", "a", "b", "c", "sibling"}
//		ctxs := []context.Context{root, a, b, c, sib}
//		errs(names, ctxs)
//		cancelC()
//		fmt.Println(" after cancelC:", c.Err(), a.Err())
//		cancelA()
//		<-b.Done()
//		fmt.Println(" after cancelA:")
//		errs(names, ctxs)
//		fmt.Println(" c still has its value:", c.Value(key("k")))
//		cancelRoot()
//		<-sib.Done()
//		fmt.Println(" after cancelRoot:")
//		errs(names, ctxs)
//		cancelSib()
//		cancelA()
//		fmt.Println(" names:", root, sib)
//	}
//
//	func worker(ctx context.Context, id int, started chan<- int, result chan<- string) {
//		started <- id
//		for {
//			select {
//			case <-ctx.Done():
//				result <- fmt.Sprintf("worker %d: %v", id, ctx.Err())
//				return
//			case <-time.After(time.Millisecond):
//			}
//		}
//	}
//
//	func goroutines() {
//		fmt.Println("goroutines:")
//		ctx, cancel := context.WithCancel(context.Background())
//		started := make(chan int)
//		result := make(chan string)
//		for id := 1; id <= 3; id++ {
//			go worker(ctx, id, started, result)
//		}
//		for i := 0; i < 3; i++ {
//			<-started
//		}
//		cancel()
//		got := map[string]bool{}
//		for i := 0; i < 3; i++ {
//			got[<-result] = true
//		}
//		fmt.Println(" ", got["worker 1: context canceled"], got["worker 2: context canceled"], got["worker 3: context canceled"])
//	}
//
//	func deadlines() {
//		fmt.Println("deadlines:")
//		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
//		defer cancel()
//		select {
//		case <-ctx.Done():
//			fmt.Println("  timeout fired:", ctx.Err(), context.Cause(ctx))
//		case <-time.After(5 * time.Second):
//			fmt.Println("  timeout did not fire")
//		}
//		past, cancelPast := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
//		fmt.Println("  past deadline:", past.Err())
//		cancelPast()
//		d := time.Now().Add(time.Hour)
//		parent, cancelParent := context.WithDeadline(context.Background(), d)
//		child, cancelChild := context.WithTimeout(parent, 2*time.Hour)
//		cd, ok := child.Deadline()
//		fmt.Println("  child keeps the parent's earlier deadline:", ok, cd.Equal(d))
//		_, ok = context.Background().Deadline()
//		fmt.Println("  Background has a deadline:", ok)
//		cancelChild()
//		fmt.Println("  child canceled, parent:", child.Err(), parent.Err())
//		cancelParent()
//		tc, cancelTC := context.WithTimeoutCause(context.Background(), time.Millisecond, errQuota)
//		<-tc.Done()
//		fmt.Println("  timeout cause:", tc.Err(), context.Cause(tc))
//		cancelTC()
//	}
//
//	func values() {
//		fmt.Println("values:")
//		ctx := context.WithValue(context.Background(), key("user"), "ann")
//		ctx = context.WithValue(ctx, key("role"), "admin")
//		ctx = context.WithValue(ctx, key("user"), "bob")
//		ctx = context.WithValue(ctx, emptyKey{}, 42)
//		fmt.Println(" ", ctx.Value(key("user")), ctx.Value(key("role")), ctx.Value(key("missing")))
//		fmt.Println("  other key type:", ctx.Value(otherKey("user")), ctx.Value("user"))
//		fmt.Println("  empty struct key:", ctx.Value(emptyKey{}))
//		c, cancel := context.WithCancel(ctx)
//		fmt.Println("  through a cancel context:", c.Value(key("role")))
//		cancel()
//		wc := context.WithoutCancel(c)
//		fmt.Println("  WithoutCancel:", wc.Err(), wc.Value(key("user")), wc.Done() == nil)
//	}
//
//	func afterFuncs() {
//		fmt.Println("AfterFunc:")
//		ctx, cancel := context.WithCancel(context.Background())
//		ran := make(chan string, 4)
//		stop1 := context.AfterFunc(ctx, func() { ran <- "first" })
//		stop2 := context.AfterFunc(ctx, func() { ran <- "second" })
//		fmt.Println("  stop before cancel:", stop2())
//		cancel()
//		fmt.Println("  ran:", <-ran)
//		fmt.Println("  stop after it ran:", stop1())
//		stop3 := context.AfterFunc(ctx, func() { ran <- "already canceled" })
//		fmt.Println("  ran:", <-ran, stop3())
//		bg := context.Background()
//		stop4 := context.AfterFunc(bg, func() { fmt.Println("never") })
//		fmt.Println("  Background stop:", stop4())
//		select {
//		case s := <-ran:
//			fmt.Println("  unexpected:", s)
//		case <-time.After(20 * time.Millisecond):
//			fmt.Println("  nothing else ran")
//		}
//	}
//
//	func causes() {
//		fmt.Println("causes:")
//		ctx, cancel := context.WithCancelCause(context.Background())
//		child, cancelChild := context.WithCancel(ctx)
//		cancel(errQuota)
//		cause := context.Cause(ctx)
//		fmt.Println(" ", ctx.Err(), cause, errors.Is(cause, errQuota))
//		fmt.Println("  child:", child.Err(), context.Cause(child))
//		cancelChild()
//		cancel(errors.New("later"))
//		fmt.Println("  first cause stays:", context.Cause(ctx))
//		c2, cancel2 := context.WithCancelCause(context.Background())
//		cancel2(nil)
//		fmt.Println("  nil cause:", context.Cause(c2))
//		bg := context.Background()
//		fmt.Println("  Background cause:", context.Cause(bg))
//	}
//
//	func main() {
//		tree()
//		goroutines()
//		deadlines()
//		values()
//		afterFuncs()
//		causes()
//	}
