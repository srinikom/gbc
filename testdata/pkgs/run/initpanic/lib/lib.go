package lib

import "fmt"

type Res struct{ Name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.Name) }

var A = Res{Name: "lib.A"}

func init() { fmt.Println("lib initialized") }
