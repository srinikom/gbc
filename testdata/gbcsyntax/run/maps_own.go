//go:build gbc

// GBC map semantics (docs/design/0007-maps.md): entry borrows, Drop values,
// interface values, mutable iteration, maps behind references, closures.
package main

import "fmt"

type Res struct{ ID int }

func (r mut[Res]) Drop() { fmt.Println("drop", r.ID) }

type Counter struct{ N int }

func (c mut[Counter]) Inc()     { c.N++ }
func (c ref[Counter]) Get() int { return c.N }

type Shape interface {
	Area() int
	Scale(mut, k int)
}

type Sq struct{ S int }

func (s ref[Sq]) Area() int      { return s.S * s.S }
func (s mut[Sq]) Scale(k int)    { s.S *= k }
func (s ref[Sq]) String() string { return fmt.Sprintf("Sq(%d)", s.S) }

type Counts map[string]int

func (c mut[Counts]) Add(s string) { c[s]++ }
func (c ref[Counts]) Total() int {
	t := 0
	for _, v := range *c {
		t += v
	}
	return t
}

func lookup(m ref[map[string]Counter], k string) ref[Counter] { return &m[k] }

func fill(m mut[map[int]string], n int) {
	for i := 0; i < n; i++ {
		m[i] = fmt.Sprint("v", i)
	}
}

// comma-ok lookups inside a closure returned directly (the return
// statement around the literal disabled them in its body before the
// 2026-11-22 fix: "assignment mismatch: 2 variables but &g.m[id] returns
// 1 value")
type registry struct{ m map[int64]int }

func remover(a arc[mutex[registry]], id int64) *func() bool {
	return &func() bool {
		g := a.Lock()
		_, ok := &g.m[id]
		v, ok2 := g.m[id]
		if ok && ok2 && v > 0 {
			delete(g.m, id)
		}
		g.Unlock()
		return ok
	}
}

func main() {
	{
		rs := map[string]Res{"a": Res{1}, "b": Res{2}}
		rs["a"] = Res{3} // drops Res{1}
		delete(rs, "b")  // drops Res{2}
		rs["c"] = Res{4}
		fmt.Println("len", len(rs))
		_, ok := rs["c"]
		_, ok2 := &rs["zz"]
		fmt.Println(rs["c"].ID, ok, ok2)
		fmt.Println("end of scope")
	} // drops 3, 4 in insertion order
	cs := map[string]Counter{}
	cs["x"] = Counter{}
	cs["x"].Inc()
	cs["x"].Inc()
	p := mut(cs["x"])
	p.Inc()
	fmt.Println(cs["x"].Get(), lookup(&cs, "x").N, lookup(&cs, "nope").N)
	cs["x"].N += 10
	fmt.Println(cs)

	shapes := map[string]Shape{"s": &Sq{2}, "t": &Sq{3}}
	shapes["s"].Scale(5)
	fmt.Println(shapes["s"].Area(), shapes)
	for k, s := range mut(shapes) {
		s.Scale(2)
		fmt.Println(*k, s.Area())
	}
	var cnt Counts = Counts{}
	cnt.Add("go")
	cnt.Add("go")
	cnt.Add("c")
	fmt.Println(cnt, cnt.Total())

	ms := map[int]string{}
	fill(mut(ms), 4)
	fmt.Println(ms)
	add := func(k int, v string) { ms[k] = v }
	add(10, "ten")
	add(1, "one")
	fmt.Println(ms, len(ms))
	keys := []string{}
	for _, v := range ms {
		keys = append(keys, clone(v))
	}
	fmt.Println(keys)
	name := "dyn"
	ms[99] = name
	fmt.Println(ms[99])
	words := map[string]int{}
	w := "hello"
	words[clone(w)] = 1
	words[clone(w)]++
	words[w]++
	fmt.Println(words)
	own := func() int { return len(words) }
	fmt.Println(own())
	m2 := words
	fmt.Println(m2)
	byLen := map[int][]string{}
	for k := range m2 {
		n := len(*k)
		byLen[n] = append(byLen[n], clone(k))
	}
	fmt.Println(byLen)
	byLen[5][0] = "HELLO"
	fmt.Println(byLen)
	rm := remover(arc(mutex(registry{map[int64]int{7: 1}})), 7)
	fmt.Println(rm(), rm())
}
