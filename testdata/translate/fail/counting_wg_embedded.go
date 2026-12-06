// An embedded sync.WaitGroup (promoted Add/Done/Wait) is not translated
// (docs/design/0060-shared-waitgroup.md decision 4): name the field.
package main

import "sync"

type pool struct {
	sync.WaitGroup // CANNOT "an embedded sync.WaitGroup is not supported: name the field"
	n              int
}

func main() {
	p := &pool{}
	p.Add(1)
	go func() { p.Done() }()
	p.Wait()
}
