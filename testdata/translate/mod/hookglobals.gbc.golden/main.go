package main

// Replaceable hooks (docs/design/0074-globals-written-after-start.md
// decision 4 (B), the human 2026-12-09): unexported package-level
// variables that functions of their package replace without a lock
// (samber/lo's xtime.clock, google/uuid's rander and timeNow) get a lock
// of their own; every statement that uses one holds it. Readers in
// several goroutines while another replaces the hooks, a deferred
// restore, an io.Reader hook replaced and restored to rand.Reader (a
// fresh reader, decision 5), a function hook replaced by a named
// function and by a literal that captures nothing, and the old clock
// values dropped (go run never calls Drop: the program prints only
// whether the count is one GBC or Go could print; the leak check covers
// the drops) on a normal return, an early return and a panic in a call
// through the hook.

import (
	"fmt"
	"sync"
	"time"

	"example.com/hookglobals/uuid"
	"example.com/hookglobals/xtime"
)

func useFake(start time.Time, name ref[string], early bool) bool {
	xtime.SetClock(&xtime.FakeClock{T: start, Res: &xtime.Res{Name: clone(*name)}})
	defer xtime.SetClock(&xtime.RealClock{})
	if early {
		return false
	}
	xtime.Sleep(time.Hour)
	return xtime.Now().Sub(start) == time.Hour
}

func sleepNegative() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	xtime.Sleep(-time.Second)
	return nil
}

type zeros struct{}

func (z ref[zeros]) Read(p mutview[byte]) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

type failing struct{ msg string }

func (f ref[failing]) Read(p mutview[byte]) (int, error) { return 0, fmt.Errorf("%s", f.msg) }

type muGuarded struct {
	seen   map[int64]bool
	stamps map[int64]bool
}

func main() {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	fmt.Println(xtime.Now().After(start))
	xtime.SetClock(&xtime.FakeClock{T: start, Res: &xtime.Res{Name: "readers"}})
	uuid.SetFixed()
	var wg sync.WaitGroup
	mu := mutex(muGuarded{seen: map[int64]bool{}, stamps: map[int64]bool{}})
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			for j := 0; j < 25; j++ {
				u := xtime.Now().Unix()
				s := uuid.Stamp()
				_g := mu.Lock()
				_g.seen[u] = true
				_g.stamps[s] = true
				_g.Unlock()
			}
		})
	}
	wg.Go(func() {
		for j := 0; j < 25; j++ {
			uuid.SetFixed()
		}
	})
	wg.Wait()
	xtime.Sleep(100 * time.Second)
	_g2 := mu.Lock()
	fmt.Println(len(_g2.seen), xtime.Now().Sub(start), _g2.stamps[1700000000], len(_g2.stamps))
	_g2.Unlock()
	fmt.Println(useFake(start, &"normal", false), useFake(start, &"early", true))
	xtime.SetClock(&xtime.FakeClock{T: start, Res: &xtime.Res{Name: "panics"}})
	fmt.Println(sleepNegative())
	xtime.SetClock(&xtime.RealClock{})
	d := xtime.Drops.Load()
	fmt.Println("hook values dropped:", d == 0 || d == 4)

	var b [16]byte
	fmt.Println(uuid.RandomBits(mut(b[:])))
	uuid.SetRand(&zeros{})
	fmt.Println(uuid.RandomBits(mut(b[:])), b[0], b[15])
	uuid.SetRand(&failing{msg: "no entropy"})
	fmt.Println(uuid.RandomBits(mut(b[:])))
	uuid.SetRand(nil)
	fmt.Println(uuid.RandomBits(mut(b[:])))

	uuid.SetFixed()
	fmt.Println(uuid.Stamp(), uuid.HasNow())
	fmt.Println(uuid.WithFake(uuid.Stamp))
	fmt.Println(uuid.Stamp() > 1700000000)
	uuid.Reset()
	fmt.Println(uuid.Stamp() > 1700000000, uuid.HasNow())
}
