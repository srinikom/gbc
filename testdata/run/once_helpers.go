// gocompat
package main

// Helpers a Do function calls that read the group (0072, M94 T24:
// x/mod/sumdb's mergeLatest, mergeLatestMem, checkTrees): GBC passes
// them the group as a ref[G] parameter, the Do function's own group
// inside Do and c.initOnce.Get() after a dominating Do. initWork (the
// Do function) calls mergeLatest, which calls mergeLatestMem and
// checkTrees; Lookup calls mergeLatest again after c.init(), also from
// a closure; a client whose init fails reports the error. The leak
// check covers the group and the latest tree head.

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

type Verifier struct{ name string }

type Client struct {
	config map[string]string

	initOnce  sync.Once
	initErr   error
	name      string
	verifiers []*Verifier
	height    int

	latestMu sync.Mutex
	latest   []string
}

func NewClient(config map[string]string) *Client {
	return &Client{config: config}
}

func (c *Client) init() error {
	c.initOnce.Do(c.initWork)
	return c.initErr
}

func (c *Client) initWork() {
	key, ok := c.config["key"]
	if !ok {
		c.initErr = errors.New("no key")
		return
	}
	c.verifiers = append(c.verifiers, &Verifier{name: key})
	c.name = key
	c.height = 8
	if err := c.mergeLatest(c.config["latest"]); err != nil {
		c.initErr = err
	}
}

// mergeLatest is called from initWork (inside Do) and from Lookup
func (c *Client) mergeLatest(msg string) error {
	n, err := c.mergeLatestMem(msg)
	if err != nil {
		return err
	}
	if n > 0 {
		fmt.Println(c.name+": merged", n, "entries, height", c.height)
	}
	return nil
}

func (c *Client) mergeLatestMem(msg string) (int, error) {
	if msg == "" {
		return 0, nil
	}
	if !c.checkTrees(msg) {
		return 0, fmt.Errorf("%s: %q not signed by %d verifiers", c.name, msg, len(c.verifiers))
	}
	parts := strings.Split(msg, ",")
	c.latestMu.Lock()
	c.latest = append(c.latest, parts...)
	c.latestMu.Unlock()
	return len(parts), nil
}

func (c *Client) checkTrees(msg string) bool {
	for _, v := range c.verifiers {
		if strings.HasPrefix(msg, v.name) {
			return true
		}
	}
	return false
}

func (c *Client) Lookup(msg string) error {
	if err := c.init(); err != nil {
		// init's result borrows c (0072 1e): a new error leaves Lookup
		return errors.New("init: " + err.Error())
	}
	if err := c.mergeLatest(msg); err != nil {
		return err
	}
	merge := func(m string) error { return c.mergeLatest(m) }
	return merge(msg + ",again")
}

func main() {
	c := NewClient(map[string]string{"key": "k1", "latest": "k1a,k1b"})
	fmt.Println(c.Lookup("k1c"), c.Lookup("x"))
	c.latestMu.Lock()
	fmt.Println(c.latest)
	c.latestMu.Unlock()

	bad := NewClient(map[string]string{"latest": "z"})
	fmt.Println(bad.Lookup("k1c"))
	worse := NewClient(map[string]string{"key": "k2", "latest": "zz"})
	fmt.Println(worse.Lookup("k2a"))
}
