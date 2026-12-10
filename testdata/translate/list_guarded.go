package main

// container/list elements of a mutex-guarded list
// (docs/design/0072-translator-corpus-gaps-4.md decision 4): the list a
// lowered element access names (L.Value(e)) is the guard's field in a
// lock region and in a //gbc:locked helper.

import (
	"container/list"
	"fmt"
	"sync"
)

type Q struct {
	mu    sync.Mutex
	items list.List
}

func (q *Q) Push(v int) {
	q.mu.Lock()
	q.items.PushBack(v)
	q.mu.Unlock()
}

func (q *Q) Front() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	e := q.items.Front()
	if e == nil {
		return -1
	}
	return e.Value.(int)
}

//gbc:locked mu
func (q *Q) dropFrontLocked() int {
	e := q.items.Front()
	if e == nil {
		return -1
	}
	v := e.Value.(int)
	q.items.Remove(e)
	return v
}

func (q *Q) Pop() int {
	q.mu.Lock()
	v := q.dropFrontLocked()
	q.mu.Unlock()
	return v
}

func main() {
	q := &Q{}
	q.Push(4)
	q.Push(5)
	fmt.Println(q.Front(), q.Pop(), q.Pop(), q.Pop())
}
