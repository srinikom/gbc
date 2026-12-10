// A library type marked //gbc:shared arc (docs/design/0076-database-sql.md
// decision 8, M80 T3): *pool.Pool is an arc handle in this package; it
// reaches four goroutines through go f(p), a goroutine literal and a
// struct field; its //gbc:closer Close runs once: when the last handle
// drops (run's pool, which the program forgets to close), or when it
// is called, and then not again (explicit's). Go would leak run's pool;
// the correct Go program, with defer p.Close() at the start of run,
// prints the same output (checked when the fixture was written).
package main

import (
	"fmt"
	"sync"

	"example.com/sharedarc/pool"
)

type server struct {
	p    *pool.Pool
	name string
}

func worker(p *pool.Pool, n int, wg *sync.WaitGroup) {
	defer wg.Done()
	for i := 0; i < n; i++ {
		p.Take()
	}
}

func serve(s server, n int, wg *sync.WaitGroup) {
	defer wg.Done()
	for i := 0; i < n; i++ {
		s.p.Take()
	}
}

func run() {
	p := pool.New("main")
	var wg sync.WaitGroup
	wg.Add(4)
	go worker(p, 100, &wg)
	go worker(p, 50, &wg)
	go func() {
		defer wg.Done()
		for i := 0; i < 25; i++ {
			p.Take()
		}
	}()
	go serve(server{p: p, name: "srv"}, 25, &wg)
	wg.Wait()
	s := server{p: p, name: "after"}
	fmt.Println(p.Name(), p.Hits(), p.Sum(), s.name, s.p.Name())
	q := p
	fmt.Println("closes before scope end:", pool.Closes(), q.Hits())
}

func explicit() {
	p := pool.New("explicit")
	p.Take()
	p.Close()
	fmt.Println("closes after Close:", pool.Closes())
}

func main() {
	run()
	fmt.Println("closes after run:", pool.Closes())
	explicit()
	fmt.Println("closes after explicit:", pool.Closes())
}
