package main

// sync.Once (docs/design/0072-translator-corpus-gaps-4.md decision 1):
// a Once whose Do writes no field stays a sync.Once; the fields a Once
// field's Do functions write move into a once[G] cell, the Do functions
// get the group as mut[G], and the reads after Do go through Get.

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
)

type Ticker struct {
	stop     chan struct{}
	stopOnce sync.Once
}

func (t *Ticker) Stop() { t.stopOnce.Do(func() { close(t.stop) }) }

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

func (r *Regexp) MatchString(s string) bool { return r.re().MatchString(s) }

func New(str string) *Regexp { return &Regexp{str: str} }

var word = New(`^[a-z]+$`)

type Config struct {
	name   string
	once   sync.Once
	failed bool
	fields []string
}

func (c *Config) init() bool {
	c.once.Do(func() {
		if c.name == "" {
			c.failed = true
			return
		}
		c.fields = strings.Split(c.name, ",")
	})
	return !c.failed
}

func (c *Config) Count() int {
	if !c.init() {
		return -1
	}
	return len(c.fields)
}

func main() {
	t := &Ticker{stop: make(chan struct{})}
	t.Stop()
	t.Stop()
	fmt.Println(word.MatchString("abc"), word.MatchString("a1"))
	c := &Config{name: "a,b,c"}
	fmt.Println(c.Count(), c.Count(), (&Config{}).Count())
}
