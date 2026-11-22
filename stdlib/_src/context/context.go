// Package context carries deadlines, cancellation and request-scoped
// values (docs/design/0035-time-timers-context.md decision 6).
//
// A Context is a cloneable interface (0039): its implementations are
// handles to shared, immutable nodes (arc), so assignment moves a handle
// and clone(ctx) adds one; pass clone(ctx) where Go copies a context.
// Cancellation state lives in a separate arc[mutex[cstate]] per
// cancelable context. A parent's state holds its live children's states
// (strongly, so a Done channel taken before every handle was dropped is
// still closed); a child's node holds its parent's handle. States never
// point upwards, so no cycle keeps a tree alive: canceling a child
// removes it from its parent; canceling a parent cancels and releases all
// its children.
package context

import (
	"errors"
	"sync/atomic"
	"time"
)

// keyEqual reports whether two context keys are equal: the same dynamic
// type, comparable (basic types and empty structs), and == (gbc_type.eq).
func keyEqual(a ref[any], b ref[any]) bool

// keyComparable reports whether a key's dynamic type has ==.
func keyComparable(a ref[any]) bool

// A Context carries a deadline, a cancellation signal and values across
// API boundaries; its methods may be called from several goroutines,
// each with its own handle.
type Context interface {
	cloneable
	Deadline() (deadline time.Time, ok bool)
	Done() <-chan struct{}
	Err() error
	// Value returns the value associated with key, or a nil interface;
	// the result borrows the context.
	Value(key any) ref[any]
}

// Canceled is the error returned by Context.Err when the context is canceled.
var Canceled = errors.New("context canceled")

// DeadlineExceeded is the error returned by Context.Err when the
// context's deadline passes.
var DeadlineExceeded = errors.New("context deadline exceeded")

// A CancelFunc tells an operation to abandon its work. Calling it more
// than once does nothing more; destroying it does not cancel.
type CancelFunc *func()

// A CancelCauseFunc cancels with a cause (nil means Canceled).
type CancelCauseFunc *func(cause error)

const (
	live     = 0
	canceled = 1
	expired  = 2
)

var ids atomic.Int64

var noValue any

func codeErr(code int) error {
	switch code {
	case canceled:
		return Canceled
	case expired:
		return DeadlineExceeded
	}
	return nil
}

// cstate is the cancellation state of a cancelable context.
type cstate struct {
	code     int
	cause    []arc[error] // the cause, if given (at most one)
	done     chan struct{}
	children map[int64]arc[mutex[cstate]]
	afters   map[int64]arc[mutex[*func()]]
	timer    *time.Timer
}

func newState(done chan struct{}) arc[mutex[cstate]] {
	return arc(mutex(cstate{
		done:     done,
		children: map[int64]arc[mutex[cstate]]{},
		afters:   map[int64]arc[mutex[*func()]]{},
	}))
}

func runAfter(f arc[mutex[*func()]]) {
	g := f.Lock()
	(*g)()
	g.Unlock()
}

// cancel cancels s and its children with code and cause, closes Done,
// stops the deadline timer and starts the AfterFunc functions. It
// returns false if s was already canceled.
func cancel(s ref[arc[mutex[cstate]]], code int, cause []arc[error]) bool {
	g := s.Lock()
	if g.code != live {
		g.Unlock()
		return false
	}
	g.code = code
	g.cause = cause
	close(g.done)
	kids := take(g.children)
	afters := take(g.afters)
	tm := take(g.timer)
	cc := clone(g.cause)
	g.Unlock()
	if tm != nil {
		tm.Stop()
	}
	for id := range afters {
		if f, ok := &afters[id]; ok {
			go runAfter(clone(*f))
		}
	}
	for id := range kids {
		if k, ok := &kids[id]; ok {
			cancel(k, code, clone(cc))
		}
	}
	return true
}

// unregister removes child id from its parent's state, if any.
func unregister(parent ref[[]arc[mutex[cstate]]], id int64) {
	if len(*parent) == 0 {
		return
	}
	g := (*parent)[0].Lock()
	delete(g.children, id)
	g.Unlock()
}

// stateOf returns the cancellation state of the nearest cancelable
// context in c's chain (none for Background, TODO, WithoutCancel).
func stateOf(c ref[Context]) []arc[mutex[cstate]] {
	switch p := c.(type) {
	case cancelCtx:
		return []arc[mutex[cstate]]{clone(p.n.cs)}
	case valueCtx:
		return stateOf(&p.n.parent)
	}
	return nil
}

// emptyCtx is Background and TODO.
type emptyCtx struct{ todo bool }

func (e ref[emptyCtx]) Deadline() (time.Time, bool) { return time.Time{}, false }
func (e ref[emptyCtx]) Done() <-chan struct{} {
	var none <-chan struct{}
	return none
}
func (e ref[emptyCtx]) Err() error             { return nil }
func (e ref[emptyCtx]) Value(key any) ref[any] { return &noValue }
func (e ref[emptyCtx]) String() string {
	if e.todo {
		return "context.TODO"
	}
	return "context.Background"
}

// Background returns a non-nil, empty Context: never canceled, no
// values, no deadline.
func Background() Context { return &emptyCtx{} }

// TODO returns a non-nil, empty Context, for code that does not know
// yet which Context to use.
func TODO() Context { return &emptyCtx{todo: true} }

type cancelNode struct {
	parent   Context
	cs       arc[mutex[cstate]]
	done     chan struct{} // Done returns clones
	deadline time.Time
	hasDL    bool
	name     string
}

type cancelCtx struct{ n arc[cancelNode] }

func (c ref[cancelCtx]) Deadline() (time.Time, bool) {
	if c.n.hasDL {
		return c.n.deadline, true
	}
	return c.n.parent.Deadline()
}

func (c ref[cancelCtx]) Done() <-chan struct{} { return clone(c.n.done) }

func (c ref[cancelCtx]) Err() error {
	g := c.n.cs.Lock()
	code := g.code
	g.Unlock()
	return codeErr(code)
}

func (c ref[cancelCtx]) Value(key any) ref[any] { return c.n.parent.Value(key) }

func (c ref[cancelCtx]) String() string {
	return contextName(&c.n.parent) + "." + c.n.name
}

func contextName(c ref[Context]) string {
	switch p := c.(type) {
	case emptyCtx:
		return p.String()
	case cancelCtx:
		return p.String()
	case valueCtx:
		return p.String()
	case withoutCancelCtx:
		return p.String()
	}
	return "context"
}

// newCancel makes a cancelable child of parent and links it into the
// parent's cancellation (canceling it at once if the parent is already
// canceled). It returns the context, its state, the parent's state (if
// any) and the child's id there.
func newCancel(parent Context, deadline time.Time, hasDL bool, name string) (Context, arc[mutex[cstate]], []arc[mutex[cstate]], int64) {
	done := make(chan struct{})
	cs := newState(clone(done))
	id := ids.Add(1)
	pcs := stateOf(&parent)
	if len(pcs) == 1 {
		g := pcs[0].Lock()
		if g.code != live {
			code := g.code
			cc := clone(g.cause)
			g.Unlock()
			cancel(&cs, code, cc)
		} else {
			g.children[id] = clone(cs)
			g.Unlock()
		}
	} else {
		watchCustom(&parent, &cs)
	}
	n := cancelNode{parent: parent, cs: clone(cs), done: done, deadline: deadline, hasDL: hasDL, name: name}
	return &cancelCtx{arc(n)}, cs, pcs, id
}

// watchCustom propagates the cancellation of a parent implemented
// outside this package (a non-nil Done) with a goroutine, as Go does.
func watchCustom(parent ref[Context], cs ref[arc[mutex[cstate]]]) {
	switch parent.(type) {
	case emptyCtx, withoutCancelCtx, cancelCtx, valueCtx:
		return
	}
	pdone := parent.Done() // nil: never ready, the watcher ends with the child
	g := cs.Lock()
	mine := clone(g.done)
	g.Unlock()
	go watch(clone(parent), pdone, mine, clone(*cs))
}

func watch(parent Context, pdone <-chan struct{}, mine chan struct{}, cs arc[mutex[cstate]]) {
	select {
	case <-pdone:
		perr := parent.Err()
		code := canceled
		if perr == DeadlineExceeded {
			code = expired
		}
		var cause []arc[error]
		if perr != nil && code == canceled {
			cause = []arc[error]{arc(perr)}
		}
		cancel(&cs, code, cause)
	case <-mine:
	}
}

func causeOf(err error) []arc[error] {
	if err == nil {
		return nil
	}
	return []arc[error]{arc(err)}
}

// WithCancel returns a copy of parent with a new Done channel, closed
// when the returned cancel function is called or when the parent's Done
// channel is closed, whichever happens first.
func WithCancel(parent Context) (Context, CancelFunc) {
	c, cs, pcs, id := newCancel(parent, time.Time{}, false, "WithCancel")
	return c, CancelFunc(&func() {
		cancel(&cs, canceled, nil)
		unregister(&pcs, id)
	})
}

// WithCancelCause is WithCancel whose cancel function records a cause,
// returned by Cause (nil: Canceled).
func WithCancelCause(parent Context) (Context, CancelCauseFunc) {
	c, cs, pcs, id := newCancel(parent, time.Time{}, false, "WithCancel")
	return c, CancelCauseFunc(&func(cause error) {
		cancel(&cs, canceled, causeOf(cause))
		unregister(&pcs, id)
	})
}

// WithDeadline returns a copy of parent whose deadline is no later than
// d: its Done channel is closed when d passes, when cancel is called or
// when the parent's Done channel is closed, whichever happens first.
func WithDeadline(parent Context, d time.Time) (Context, CancelFunc) {
	return WithDeadlineCause(parent, d, nil)
}

// WithDeadlineCause is WithDeadline whose expiry records cause.
func WithDeadlineCause(parent Context, d time.Time, cause error) (Context, CancelFunc) {
	if pd, ok := parent.Deadline(); ok && pd.Before(d) {
		return WithCancel(parent) // the parent's deadline comes first
	}
	c, cs, pcs, id := newCancel(parent, d, true, "WithDeadline")
	dur := time.Until(d)
	if dur <= 0 {
		cancel(&cs, expired, causeOf(cause))
		unregister(&pcs, id)
	} else {
		tcs := clone(cs)
		tpcs := clone(pcs)
		tcause := causeOf(cause)
		t := time.AfterFunc(dur, &func() {
			cancel(&tcs, expired, clone(tcause))
			unregister(&tpcs, id)
		})
		g := cs.Lock()
		if g.code == live {
			g.timer = t // destroyed (stopped) on cancel
		}
		g.Unlock()
	}
	return c, CancelFunc(&func() {
		cancel(&cs, canceled, nil)
		unregister(&pcs, id)
	})
}

// WithTimeout returns WithDeadline(parent, time.Now().Add(timeout)).
func WithTimeout(parent Context, timeout time.Duration) (Context, CancelFunc) {
	return WithDeadline(parent, time.Now().Add(timeout))
}

// WithTimeoutCause returns WithDeadlineCause(parent, time.Now().Add(timeout), cause).
func WithTimeoutCause(parent Context, timeout time.Duration, cause error) (Context, CancelFunc) {
	return WithDeadlineCause(parent, time.Now().Add(timeout), cause)
}

// causeError is the result of Cause for a cause given to a cancel
// function: it prints and unwraps to that error (shared, not copied).
type causeError struct{ e arc[error] }

func (c ref[causeError]) Error() string      { return c.e.Error() }
func (c ref[causeError]) Unwrap() ref[error] { return &*c.e }

// Cause returns why c was canceled: the cause given to a
// CancelCauseFunc (or a deadline's cause), else c.Err(). A cause given
// by the program comes back wrapped (errors.Is and printing see the
// original); Canceled and DeadlineExceeded come back as themselves.
func Cause(c ref[Context]) error {
	s := stateOf(c)
	if len(s) == 0 {
		return c.Err()
	}
	g := s[0].Lock()
	code := g.code
	var e []arc[error]
	if len(g.cause) == 1 {
		e = clone(g.cause)
	}
	g.Unlock()
	if code == live {
		return nil
	}
	if len(e) == 1 {
		return &causeError{take(e[0])}
	}
	return codeErr(code)
}

// AfterFunc arranges to call f in its own goroutine after c is canceled
// (at once if it already is). Calling stop stops that association and
// reports whether it stopped f from being run.
func AfterFunc(c ref[Context], f *func()) (stop *func() bool) {
	s := stateOf(c)
	if len(s) == 0 {
		return &func() bool { return true } // never canceled: f never runs
	}
	af := arc(mutex(f))
	g := s[0].Lock()
	if g.code != live {
		g.Unlock()
		go runAfter(af)
		return &func() bool { return false }
	}
	id := ids.Add(1)
	g.afters[id] = af
	g.Unlock()
	st := take(s[0])
	return &func() bool {
		g := st.Lock()
		n := len(g.afters)
		delete(g.afters, id)
		had := len(g.afters) < n
		g.Unlock()
		return had
	}
}

type valueNode struct {
	parent Context
	key    any
	val    any
}

type valueCtx struct{ n arc[valueNode] }

func (c ref[valueCtx]) Deadline() (time.Time, bool) { return c.n.parent.Deadline() }
func (c ref[valueCtx]) Done() <-chan struct{}       { return c.n.parent.Done() }
func (c ref[valueCtx]) Err() error                  { return c.n.parent.Err() }
func (c ref[valueCtx]) Value(key any) ref[any] {
	if keyEqual(&key, &c.n.key) {
		return &c.n.val
	}
	return c.n.parent.Value(key)
}
func (c ref[valueCtx]) String() string {
	return contextName(&c.n.parent) + ".WithValue(" + valueName(&c.n.key) + ", " + valueName(&c.n.val) + ")"
}

func valueName(v ref[any]) string {
	switch s := v.(type) {
	case string:
		return clone(*s)
	}
	return "<not Stringer>"
}

// WithValue returns a copy of parent in which key is associated with
// val. The key must be comparable (a basic type or an empty struct; GBC
// compares only those) and should be of a package's own type.
func WithValue(parent Context, key, val any) Context {
	if key == nil {
		panic("nil key")
	}
	if !keyComparable(&key) {
		panic("key is not comparable")
	}
	return &valueCtx{arc(valueNode{parent: parent, key: key, val: val})}
}

type withoutCancelCtx struct{ parent Context }

func (c ref[withoutCancelCtx]) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c ref[withoutCancelCtx]) Done() <-chan struct{} {
	var none <-chan struct{}
	return none
}
func (c ref[withoutCancelCtx]) Err() error             { return nil }
func (c ref[withoutCancelCtx]) Value(key any) ref[any] { return c.parent.Value(key) }
func (c ref[withoutCancelCtx]) String() string {
	return contextName(&c.parent) + ".WithoutCancel"
}

// WithoutCancel returns a copy of parent that is not canceled when
// parent is: no deadline, no Done channel, no error; values are kept.
func WithoutCancel(parent Context) Context {
	return &withoutCancelCtx{parent}
}
