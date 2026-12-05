// gocompat
// flag (docs/design/0037-utility-packages.md amendment, decision 4; M41
// T8); verified against Go by TestStdDifferentialFlag. A flag's value is
// a handle the flag set and the program share: *p reads it, *p = v sets
// it, and a variable bound by XxxVar is one too. Goroutines read the
// handles while the main goroutine sets them (run under make tsan).
package main

import (
	"flag"
	"fmt"
	"sync"
	"time"
)

var workers = flag.Int("workers", 4, "number of workers")

func main() {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	name := fs.String("name", "gbc", "a name")
	n := fs.Int("n", 1, "a count")
	verbose := fs.Bool("v", false, "verbose")
	delay := fs.Duration("delay", time.Millisecond, "a delay")
	var ratio float64
	fs.Float64Var(&ratio, "ratio", 0.25, "a ratio")
	fmt.Println(*name, *n, *verbose, *delay, ratio)

	err := fs.Parse([]string{"-name", "flags", "-n=3", "-v", "-delay", "1h2m", "-ratio=1.5", "--", "rest", "-n=9"})
	fmt.Println(err, *name, *n, *verbose, *delay, ratio, fs.Args(), fs.NArg(), fs.NFlag())

	flag.Parse()
	fmt.Println("workers:", *workers, flag.NArg())

	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sum := 0
			for i := 0; i < 1000; i++ {
				sum += *n
			}
			mu.Lock()
			total += sum
			mu.Unlock()
		}()
	}
	*name = "set"
	ratio = ratio * 2
	wg.Wait()
	fmt.Println(total, *name, ratio)
}
