package main

// A generic defined function type is an owning closure type (docs/
// design/0072-translator-corpus-gaps-4.md decision 7e): a literal
// converted to it cannot capture a borrowed receiver.

import "fmt"

type OperationWithData[T any] func() (T, error)

func RetryWithData[T any](o OperationWithData[T], tries int) (T, error) {
	var res T
	var err error
	for i := 0; i < tries; i++ {
		if res, err = o(); err == nil {
			break
		}
	}
	return res, err
}

type Bag struct{ items []int }

func (b *Bag) Sum() (int, error) {
	return RetryWithData(func() (int, error) {
		n := 0
		for _, x := range b.items { // ERROR lifetime "owning closure cannot capture b"
			n += x
		}
		return n, nil
	}, 2)
}

func main() {
	b := &Bag{items: []int{1, 2, 3}}
	fmt.Println(b.Sum())
}
