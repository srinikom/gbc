// gocompat
package main

// sync.Once (docs/design/0072-translator-corpus-gaps-4.md decision 1):
// a local Once and a Once whose Do function writes no field run their
// function at most once (1a); the fields a Once field's Do functions
// write (lazyregexp's rx and str, a lazily loaded config) move into a
// once[G] cell, written only by Do's function and read after Do through
// Get (1b), also from several goroutines. A Do function that returns
// early or panics leaves the Once done: later calls return at once and
// see what it wrote. The destructor counter stays 0 while the values
// live; the leak check covers their destruction on every path.

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

// 1a: a local Once called in a loop
func counter() int {
	var once sync.Once
	n := 0
	for i := 0; i < 5; i++ {
		once.Do(func() { n += 10 })
	}
	return n
}

// 1a: a Once whose Do closes a channel (backoff's ticker)
type Ticker struct {
	stop     chan struct{}
	stopOnce sync.Once
}

func (t *Ticker) Stop() { t.stopOnce.Do(func() { close(t.stop) }) }

// 1b: x/mod's lazyregexp, Do with a method value
type Regexp struct {
	str  string
	once sync.Once
	rx   *regexp.Regexp
}

func (r *Regexp) re() *regexp.Regexp {
	r.once.Do(r.build)
	return r.rx
}

func (r *Regexp) build() {
	r.rx = regexp.MustCompile(r.str)
	r.str = ""
}

func (r *Regexp) FindString(s string) string { return r.re().FindString(s) }

func (r *Regexp) MatchString(s string) bool { return r.re().MatchString(s) }

func New(str string) *Regexp { return &Regexp{str: str} }

var digits = New(`[0-9]+`)

// 1b: a config loaded on first use, with an early exit; init starts
// with the Do, so its callers' reads are after it
type Config struct {
	name   string
	once   sync.Once
	failed bool
	res    *Res
	fields []string
}

func (c *Config) load() {
	if c.name == "" {
		c.failed = true
		return // early exit: res and fields stay zero
	}
	c.res = &Res{name: strings.ToUpper(c.name)}
	c.fields = strings.Split(c.name, ",")
}

func (c *Config) init() bool {
	c.once.Do(c.load)
	return !c.failed
}

func (c *Config) Describe() string {
	if !c.init() {
		return "no config"
	}
	return fmt.Sprint(c.res.name, " ", len(c.fields), " ", c.fields[0])
}

// 1b: a Do function literal that panics after writing part of the group
type Lazy struct {
	once sync.Once
	vals []int
	note string
}

func (l *Lazy) fill(fail bool) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	l.once.Do(func() {
		l.vals = append(l.vals, 1, 2)
		if fail {
			panic("fill failed")
		}
		l.vals = append(l.vals, 3)
		l.note = "complete"
	})
}

func (l *Lazy) Show() string {
	l.once.Do(func() { l.note = "unused" })
	return fmt.Sprint(l.vals, " ", len(l.note))
}

func main() {
	fmt.Println(counter(), counter())

	t := &Ticker{stop: make(chan struct{})}
	t.Stop()
	t.Stop()
	_, open := <-t.stop
	fmt.Println("stopped:", !open)

	fmt.Println(digits.MatchString("abc"), digits.FindString("abc123def45"))
	ch := make(chan string)
	for i := 0; i < 4; i++ {
		go func() {
			ch <- digits.FindString(fmt.Sprint("x", i*11, "y"))
		}()
	}
	var got []string
	for i := 0; i < 4; i++ {
		got = append(got, <-ch)
	}
	sort.Strings(got)
	fmt.Println(got)

	c := &Config{name: "alpha,beta"}
	fmt.Println(c.Describe())
	fmt.Println(c.Describe())
	empty := &Config{}
	fmt.Println(empty.Describe())
	fmt.Println("drops:", drops.Load())

	l := &Lazy{}
	l.fill(true)
	l.fill(false)
	fmt.Println(l.Show())
	ok := &Lazy{}
	ok.fill(false)
	fmt.Println(ok.Show())

	if err := errors.New("done"); err != nil {
		fmt.Println(err, "drops:", drops.Load())
	}
}
