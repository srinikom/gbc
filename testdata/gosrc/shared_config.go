// //gbc:shared on a type (M48 T8, docs/design/0040-go-source-mode.md
// decision 4): two services share one *Config, as in Go. GBC makes
// *Config an rc[cell[Config]] handle; reads and writes take run-time
// borrows. The output is go run's (TestSharedConfig).
package main

import "fmt"

// Config is shared by every service that holds it.
//
//gbc:shared
type Config struct {
	Verbose bool
	Name    string
	hits    int
}

// Hit counts a use (a mutating method: called through BorrowMut).
func (c *Config) Hit() { c.hits++ }

// Label reads (called through Borrow).
func (c *Config) Label() string { return fmt.Sprintf("%s/%v", c.Name, c.Verbose) }

type Service struct {
	name string
	cfg  *Config
}

func (s Service) Describe() string {
	s.cfg.Hit()
	return s.name + " " + s.cfg.Label()
}

func main() {
	cfg := &Config{Name: "dev"}
	api := Service{"api", cfg}
	db := Service{"db", cfg}
	cfg.Verbose = true
	db.cfg.Name = "prod"
	fmt.Println(api.Describe())
	fmt.Println(db.Describe())
	fmt.Println(cfg.hits, api.cfg.hits, db.cfg.hits)
}
