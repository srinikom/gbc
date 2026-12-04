// Package signal: GBC standard library (docs/design/0036-files-
// processes.md decision 7). Notify relays incoming signals to channels:
// a notified signal's handler writes its number to a self-pipe, and a
// dispatcher goroutine (started by the first Notify) sends it to every
// channel registered for it without blocking (a full channel misses it,
// as in Go). Synchronous signals (SIGSEGV, SIGBUS, SIGFPE, SIGILL) are
// never relayed: the runtime uses them.
package signal

import (
	"context"
	"errors"
	"os"
	"syscall"
)

func sysPipe() int                       // the self-pipe's read end, or -errno
func sysSetHandler(sig int, how int) int // 0 default, 1 ignore, 2 relay
func sysIgnored(sig int) bool
func sysWaitSignal(fd int) int // blocks; the signal number
func sysChanID(c ref[chan<- os.Signal]) int

const numSig = 65

type handler struct {
	id   int
	ch   chan<- os.Signal
	mask [numSig]bool
}

type state struct {
	handlers []handler
	count    [numSig]int // channels registered per signal
	started  bool
}

var st mutex[state]

func signum(sig ref[os.Signal]) int {
	switch s := sig.(type) {
	case syscall.Signal:
		n := int(*s)
		if n > 0 && n < numSig {
			return n
		}
	}
	return -1
}

// relayable: not the runtime's synchronous signals, nor SIGKILL/SIGSTOP.
func relayable(n int) bool {
	switch syscall.Signal(n) {
	case syscall.SIGSEGV, syscall.SIGBUS, syscall.SIGFPE, syscall.SIGILL, syscall.SIGKILL, syscall.SIGSTOP:
		return false
	}
	return n > 0 && n < numSig
}

// signals returns the numbers of sigs, or all relayable signals if sigs
// is empty.
func signals(sigs view[os.Signal]) []int {
	var out []int
	if len(sigs) == 0 {
		for n := 1; n < 32; n++ {
			if relayable(n) {
				out = append(out, n)
			}
		}
		return out
	}
	for i := range sigs {
		if n := signum(&sigs[i]); n > 0 && relayable(n) {
			out = append(out, n)
		}
	}
	return out
}

// dispatch runs for as long as the program does (the runtime does not
// wait for it at exit). It takes no arguments: a goroutine's argument
// record is freed when it returns.
func dispatch() {
	g0 := st.Lock()
	fd := sysPipe()
	g0.Unlock()
	for {
		n := sysWaitSignal(fd)
		if n <= 0 || n >= numSig {
			continue
		}
		g := st.Lock()
		for i := range g.handlers {
			if g.handlers[i].mask[n] {
				var sig os.Signal = new(syscall.Signal(n))
				select {
				case g.handlers[i].ch <- sig:
				default:
				}
			}
		}
		g.Unlock()
	}
}

// Notify relays the given signals (all if none) to c, a cloned channel
// handle; sends do not block, so c should be buffered. Calling it again
// for the same channel adds signals.
func Notify(c chan<- os.Signal, sig ...os.Signal) {
	id := sysChanID(&c)
	nums := signals(sig)
	g := st.Lock()
	if !g.started {
		fd := sysPipe()
		if fd < 0 {
			g.Unlock()
			panic("os/signal: cannot create the signal pipe")
		}
		g.started = true
		go dispatch()
	}
	k := -1
	for i := range g.handlers {
		if g.handlers[i].id == id {
			k = i
		}
	}
	if k < 0 {
		g.handlers = append(g.handlers, handler{id: id, ch: c})
		k = len(g.handlers) - 1
	}
	for i := range nums {
		n := nums[i]
		if !g.handlers[k].mask[n] {
			g.handlers[k].mask[n] = true
			g.count[n]++
			if g.count[n] == 1 {
				sysSetHandler(n, 2)
			}
		}
	}
	g.Unlock()
}

// remove clears signals n from handler k; a signal no channel wants any
// more gets disposition how (0 default, 1 ignore, -1 unchanged).
func remove(g mut[state], k int, n int, how int) {
	if g.handlers[k].mask[n] {
		g.handlers[k].mask[n] = false
		g.count[n]--
		if g.count[n] == 0 && how >= 0 {
			sysSetHandler(n, how)
		}
	}
}

// Stop stops relaying signals to c (a cloned handle of a channel given
// to Notify); when it returns, c receives no more signals.
func Stop(c chan<- os.Signal) {
	id := sysChanID(&c)
	g := st.Lock()
	for k := range g.handlers {
		if g.handlers[k].id != id {
			continue
		}
		for n := 1; n < numSig; n++ {
			remove(mut(*g), k, n, 0)
		}
		var keep []handler
		for i := range g.handlers {
			if i != k {
				keep = append(keep, take(g.handlers[i]))
			}
		}
		g.handlers = keep
		break
	}
	g.Unlock()
}

// change applies how (0 default, 1 ignore) to sigs (all if none), which
// no channel receives any more.
func change(sigs view[os.Signal], how int) {
	nums := signals(sigs)
	g := st.Lock()
	for i := range nums {
		for k := range g.handlers {
			remove(mut(*g), k, nums[i], -1)
		}
		g.count[nums[i]] = 0
		sysSetHandler(nums[i], how)
	}
	g.Unlock()
}

// Reset undoes the effect of Notify for the given signals (all if none):
// they get their default behaviour.
func Reset(sig ...os.Signal) { change(sig, 0) }

// Ignore causes the given signals (all if none) to be ignored.
func Ignore(sig ...os.Signal) { change(sig, 1) }

// Ignored reports whether sig is currently ignored.
func Ignored(sig os.Signal) bool {
	n := signum(&sig)
	return n > 0 && sysIgnored(n)
}

// NotifyContext returns a copy of parent that is canceled when one of
// the signals arrives, when stop is called, or when parent is canceled.
// stop stops relaying the signals.
func NotifyContext(parent context.Context, sig ...os.Signal) (ctx context.Context, stop context.CancelFunc) {
	// the watcher owns cancelInner; stop owns cancelOuter: a signal
	// cancels inner, and outer (returned) with it
	inner, cancelInner := context.WithCancelCause(parent)
	outer, cancelOuter := context.WithCancel(clone(inner))
	ch := make(chan os.Signal, 1)
	Notify(clone(ch), sig...)
	watch := clone(outer)
	go func(ch chan os.Signal, watch context.Context, cancel context.CancelCauseFunc) {
		select {
		case s := <-ch:
			// Go's cause: "<signal> signal received"
			cancel(errors.New(s.String() + " signal received"))
		case <-watch.Done():
		}
	}(clone(ch), watch, cancelInner)
	stopCh := clone(ch)
	return outer, context.CancelFunc(&func() {
		cancelOuter()
		Stop(clone(stopCh))
	})
}
