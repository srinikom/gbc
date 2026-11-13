package main

import "fmt"

type Account struct {
	Owner   string
	Balance int
	History []int
}

func (a mut[Account]) Deposit(n int) {
	a.Balance += n
	a.History = append(a.History, n)
}

func (a ref[Account]) Report() string {
	return fmt.Sprintf("%s: %d after %d ops", a.Owner, a.Balance, len(a.History))
}

func largest(xs ref[[]int]) ref[int] {
	best := &(*xs)[0]
	for i := range *xs {
		if (*xs)[i] > *best {
			best = &(*xs)[i]
		}
	}
	return best
}

func ownerOf(a ref[Account]) ref[string] { return &a.Owner }

func bump(n mut[int]) { *n += 1 }

func twice(a mut[Account]) {
	a.Deposit(1) // implicit reborrow keeps `a` usable
	a.Deposit(2)
}

type Pair struct{ L, R int }

func main() {
	acct := Account{Owner: "bob"}
	acct.Deposit(10)
	twice(mut(acct))
	fmt.Println(acct.Report())
	// non-lexical lifetimes: the shared borrow ends after its last use
	r := &acct
	fmt.Println(r.Balance)
	acct.Deposit(5)
	fmt.Println(acct.Balance)
	// returned references keep their source borrowed only while used
	xs := []int{3, 9, 4}
	big := largest(&xs)
	fmt.Println(*big)
	xs = append(xs, 100)
	fmt.Println(*largest(&xs))
	name := ownerOf(&acct)
	fmt.Println(*name)
	// disjoint fields can be borrowed independently
	p := Pair{1, 2}
	l := mut(p.L)
	rr := mut(p.R)
	bump(l)
	bump(rr)
	bump(l)
	fmt.Println(p)
	// many shared borrows at once
	a1, a2 := &p, &p
	fmt.Println(a1.L+a2.R, p.L)
	// mut[T] coerces to ref[T]
	m := mut(acct)
	fmt.Println(m.Report())
	m.Deposit(1)
	fmt.Println(acct.Balance)
	// borrow in a loop, released each iteration
	total := 0
	for i := 0; i < 3; i++ {
		q := &xs
		total += len(*q)
		xs = append(xs, i)
	}
	fmt.Println(total, len(xs))
	// reborrow through a mutable reference
	n := 5
	pn := mut(n)
	bump(pn)
	*pn *= 2
	fmt.Println(n)
}
