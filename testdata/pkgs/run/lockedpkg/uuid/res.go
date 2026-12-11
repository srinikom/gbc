package uuid

import "sync/atomic"

var Drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { Drops.Add(1) }
