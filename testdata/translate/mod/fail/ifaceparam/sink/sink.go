// Package sink: Sink.Put's xs is a view (this package's Counter reads
// it); main's implementation, which writes xs, cannot widen it (M49 rule
// 1): it is an error suggesting //gbc:param on the method.
package sink

type Sink interface{ Put(xs []int) }

type Counter struct{ N int }

func (c *Counter) Put(xs []int) { c.N += len(xs) }

func Feed(k Sink, xs []int) { k.Put(xs) }
