package lib

import "fmt"

type Res struct{ Name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.Name) }

var A = Res{Name: "lib.A"}

func init() { fmt.Println("lib initialized") }
