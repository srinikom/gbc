// Types that fail the //gbc:shared arc check are directive errors in
// their package.
package main

import (
	"fmt"

	"example.com/sharedarccheck/store"
)

func main() {
	c := store.NewCounter()
	c.Add()
	l := store.NewLog()
	l.Write("x")
	o := store.NewOpen()
	v := store.NewValue()
	fmt.Println(c.N(), l.String(), o.Name, v.Get())
}
