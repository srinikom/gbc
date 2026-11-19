// flags: -rc
// single: ../../bank.go
package main

// testdata/translate/bank.go split into packages bank and report (M35
// T5): the module translation must print what the single-package
// translation prints.

import (
	"fmt"

	"example.com/bank/bank"
	"example.com/bank/report"
)

func main() {
	b := bank.NewBank()
	b.Open(&"alice", 100)
	b.Open(&"bob", 20)
	fmt.Println(report.Explain(b.Withdraw(&"alice", 30)))
	fmt.Println(report.Explain(b.Withdraw(&"bob", 50)))
	fmt.Println(report.Explain(b.Deposit(&"carol", 5)))
	fmt.Println(report.Explain(b.Deposit(&"bob", 5)))
	_t1 := b.Names()
	for _i := range _t1 {
		n := &_t1[_i]
		a := b.Lookup(n)
		fmt.Println(n, a.Borrow().Balance, a.Borrow().History)
	}
	fmt.Println(b.LogLen(), b.LastLog())
}
