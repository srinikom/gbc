// //gbc:shared sync (M48 T9, docs/design/0040-go-source-mode.md
// decision 4): workers share one *Config. GBC makes *Config an
// arc[mutex[Config]] handle (atomic counts, Send and Sync) and every
// statement that touches it locks it (LockChecked). The Go program is
// race-free: workers only read the config, main writes it before they
// start and after they finish. The output is go run's (TestSharedSync
// runs it under both schedulers and tsan).
package main

import "fmt"

//gbc:shared sync
type Config struct {
	scale int
	name  string
	runs  int
}

// Run counts a run (a mutating method: called under the lock).
func (c *Config) Run() { c.runs++ }

// Label reads under the lock.
func (c *Config) Label() string { return fmt.Sprintf("%s x%d", c.name, c.scale) }

func work(cfg *Config, id int, out chan<- int) {
	sum := 0
	for i := 1; i <= 1000; i++ {
		sum += i % (id + 2) * cfg.scale
	}
	out <- sum
}

func main() {
	cfg := &Config{name: "load"}
	cfg.scale = 3
	out := make(chan int)
	for id := 0; id < 4; id++ {
		go work(cfg, id, out)
	}
	total := 0
	for i := 0; i < 4; i++ {
		total += <-out
	}
	cfg.Run()
	cfg.Run()
	fmt.Println(cfg.Label(), cfg.runs, total)
}
