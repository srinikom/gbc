package main

// os/signal (docs/design/0036-files-processes.md decision 7): Notify
// relays SIGINT and SIGTERM sent by the program to itself; main may block
// receiving one (the relay is not a deadlock); a channel registered twice
// adds signals; Stop ends relaying (another channel still receives);
// Ignore and Ignored (an ignored signal is survived; Notify undoes
// Ignore); Reset; NotifyContext cancels its context on a signal (with
// Go's cause, "<signal> signal received"), and its stop function cancels
// it too. The leak check still runs at exit.
// tsan: threads ThreadSanitizer defers an asynchronous signal's handler
// until the fiber that took it leaves an intercepted call; on the
// user-space runtime (goroutines on tsan fibers) it may never run.

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func self(sig syscall.Signal) {
	if err := syscall.Kill(os.Getpid(), sig); err != nil {
		panic(err)
	}
}

func main() {
	sigs := make(chan os.Signal, 1)
	signal.Notify(clone(sigs), syscall.SIGINT)
	signal.Notify(clone(sigs), syscall.SIGTERM)
	done := make(chan bool)
	go func(sigs chan os.Signal, done chan bool) {
		sig := <-sigs
		fmt.Println("received", sig)
		done <- true
	}(clone(sigs), clone(done))
	self(syscall.SIGTERM)
	<-done
	self(syscall.SIGINT)
	fmt.Println("received", <-sigs)

	other := make(chan os.Signal, 2)
	signal.Notify(clone(other), clone(os.Interrupt))
	signal.Stop(clone(sigs))
	self(syscall.SIGINT)
	fmt.Println("other received", <-other)
	select {
	case s := <-sigs:
		fmt.Println("stopped channel received", s)
	case <-time.After(50 * time.Millisecond):
		fmt.Println("stopped channel received nothing")
	}
	signal.Stop(clone(other))

	signal.Ignore(syscall.SIGHUP, syscall.SIGUSR1)
	fmt.Println("ignored:", signal.Ignored(syscall.SIGHUP), signal.Ignored(syscall.SIGUSR2))
	self(syscall.SIGHUP)
	usr1 := make(chan os.Signal, 1)
	signal.Notify(clone(usr1), syscall.SIGUSR1)
	fmt.Println("notified:", signal.Ignored(syscall.SIGUSR1))
	self(syscall.SIGUSR1)
	fmt.Println("received", <-usr1)
	signal.Reset(syscall.SIGUSR1)
	fmt.Println("after reset:", signal.Ignored(syscall.SIGUSR1))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGUSR2)
	self(syscall.SIGUSR2)
	<-ctx.Done()
	fmt.Println("context:", ctx.Err(), context.Cause(&ctx))
	stop()

	ctx2, stop2 := signal.NotifyContext(context.Background(), clone(os.Interrupt))
	fmt.Println("before stop:", ctx2.Err())
	stop2()
	<-ctx2.Done()
	fmt.Println("after stop:", ctx2.Err())
	fmt.Println("done")
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"context"
//		"fmt"
//		"os"
//		"os/signal"
//		"syscall"
//		"time"
//	)
//
//	func self(sig syscall.Signal) {
//		if err := syscall.Kill(os.Getpid(), sig); err != nil {
//			panic(err)
//		}
//	}
//
//	func main() {
//		sigs := make(chan os.Signal, 1)
//		signal.Notify(sigs, syscall.SIGINT)
//		signal.Notify(sigs, syscall.SIGTERM)
//		done := make(chan bool)
//		go func(sigs chan os.Signal, done chan bool) {
//			sig := <-sigs
//			fmt.Println("received", sig)
//			done <- true
//		}(sigs, done)
//		self(syscall.SIGTERM)
//		<-done
//		self(syscall.SIGINT)
//		fmt.Println("received", <-sigs)
//
//		other := make(chan os.Signal, 2)
//		signal.Notify(other, os.Interrupt)
//		signal.Stop(sigs)
//		self(syscall.SIGINT)
//		fmt.Println("other received", <-other)
//		select {
//		case s := <-sigs:
//			fmt.Println("stopped channel received", s)
//		case <-time.After(50 * time.Millisecond):
//			fmt.Println("stopped channel received nothing")
//		}
//		signal.Stop(other)
//
//		signal.Ignore(syscall.SIGHUP, syscall.SIGUSR1)
//		fmt.Println("ignored:", signal.Ignored(syscall.SIGHUP), signal.Ignored(syscall.SIGUSR2))
//		self(syscall.SIGHUP)
//		usr1 := make(chan os.Signal, 1)
//		signal.Notify(usr1, syscall.SIGUSR1)
//		fmt.Println("notified:", signal.Ignored(syscall.SIGUSR1))
//		self(syscall.SIGUSR1)
//		fmt.Println("received", <-usr1)
//		signal.Reset(syscall.SIGUSR1)
//		fmt.Println("after reset:", signal.Ignored(syscall.SIGUSR1))
//
//		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGUSR2)
//		self(syscall.SIGUSR2)
//		<-ctx.Done()
//		fmt.Println("context:", ctx.Err(), context.Cause(ctx))
//		stop()
//
//		ctx2, stop2 := signal.NotifyContext(context.Background(), os.Interrupt)
//		fmt.Println("before stop:", ctx2.Err())
//		stop2()
//		<-ctx2.Done()
//		fmt.Println("after stop:", ctx2.Err())
//		fmt.Println("done")
//	}
