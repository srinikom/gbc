// gocompat

// x/sync/semaphore's shape (docs/design/0072-translator-corpus-gaps-4.md
// decision 4): a Weighted whose waiters are a mutex-guarded list.List
// and whose notifyWaiters helper (//gbc:locked mu) reads and removes
// list elements (next.Value, s.waiters.Remove(next)) through the
// caller's guard. Acquire, TryAcquire and Release from several
// goroutines, a context that is cancelled while waiting, and an early
// cancellation that removes the front waiter.
package main

import (
	"container/list"
	"context"
	"fmt"
	"sync"
)

type waiter struct {
	n     int64
	ready chan<- struct{}
}

type Weighted struct {
	size    int64
	cur     int64
	mu      sync.Mutex
	waiters list.List
}

func NewWeighted(n int64) *Weighted {
	return &Weighted{size: n}
}

func (s *Weighted) Acquire(ctx context.Context, n int64) error {
	done := ctx.Done()
	s.mu.Lock()
	select {
	case <-done:
		s.mu.Unlock()
		return ctx.Err()
	default:
	}
	if s.size-s.cur >= n && s.waiters.Len() == 0 {
		s.cur += n
		s.mu.Unlock()
		return nil
	}
	if n > s.size {
		s.mu.Unlock()
		<-done
		return ctx.Err()
	}
	ready := make(chan struct{})
	w := waiter{n: n, ready: ready}
	elem := s.waiters.PushBack(w)
	s.mu.Unlock()

	select {
	case <-done:
		s.mu.Lock()
		select {
		case <-ready:
			s.cur -= n
			s.notifyWaiters()
		default:
			isFront := s.waiters.Front() == elem
			s.waiters.Remove(elem)
			if isFront && s.size > s.cur {
				s.notifyWaiters()
			}
		}
		s.mu.Unlock()
		return ctx.Err()
	case <-ready:
		return nil
	}
}

func (s *Weighted) TryAcquire(n int64) bool {
	s.mu.Lock()
	success := s.size-s.cur >= n && s.waiters.Len() == 0
	if success {
		s.cur += n
	}
	s.mu.Unlock()
	return success
}

func (s *Weighted) Release(n int64) {
	s.mu.Lock()
	s.cur -= n
	if s.cur < 0 {
		s.mu.Unlock()
		panic("semaphore: released more than held")
	}
	s.notifyWaiters()
	s.mu.Unlock()
}

func (s *Weighted) Waiting() int {
	s.mu.Lock()
	n := s.waiters.Len()
	s.mu.Unlock()
	return n
}

//gbc:locked mu
func (s *Weighted) notifyWaiters() {
	for {
		next := s.waiters.Front()
		if next == nil {
			break
		}
		w := next.Value.(waiter)
		if s.size-s.cur < w.n {
			break
		}
		s.cur += w.n
		s.waiters.Remove(next)
		close(w.ready)
	}
}

func main() {
	sem := NewWeighted(3)
	ctx := context.Background()

	// workers limited to 3 tokens at a time
	var mu sync.Mutex
	active := 0
	peak := 0
	total := 0
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			n := int64(1 + i%2)
			if err := sem.Acquire(ctx, n); err != nil {
				fmt.Println("acquire:", err)
				return
			}
			mu.Lock()
			active += int(n)
			if active > peak {
				peak = active
			}
			total += i
			mu.Unlock()
			mu.Lock()
			active -= int(n)
			mu.Unlock()
			sem.Release(n)
		}(i)
	}
	wg.Wait()
	fmt.Println("peak within size:", peak <= 3, "total:", total)

	// all tokens taken: TryAcquire fails, then succeeds after Release
	fmt.Println(sem.TryAcquire(3), sem.TryAcquire(1))
	sem.Release(3)
	fmt.Println(sem.TryAcquire(2), sem.TryAcquire(2))
	sem.Release(2)

	// a waiter cancelled while queued is removed from the list
	sem2 := NewWeighted(1)
	_ = sem2.Acquire(ctx, 1)
	cctx, cancel := context.WithCancel(ctx)
	errc := make(chan error, 1)
	var wg2 sync.WaitGroup
	wg2.Add(1)
	go func() {
		defer wg2.Done()
		errc <- sem2.Acquire(cctx, 1)
	}()
	for sem2.Waiting() == 0 {
	}
	cancel()
	wg2.Wait()
	fmt.Println("cancelled:", <-errc, "waiting:", sem2.Waiting())

	// queued waiters woken in order as the token comes back
	order := make(chan int, 3)
	for i := 1; i <= 3; i++ {
		wg2.Add(1)
		go func(i int) {
			defer wg2.Done()
			if err := sem2.Acquire(ctx, 1); err == nil {
				order <- i
				sem2.Release(1)
			}
		}(i)
		for sem2.Waiting() != i {
		}
	}
	sem2.Release(1)
	wg2.Wait()
	fmt.Println("woken:", <-order, <-order, <-order, "waiting:", sem2.Waiting(), sem2.TryAcquire(1))
}
