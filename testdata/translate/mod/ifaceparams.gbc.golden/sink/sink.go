// Package sink declares interfaces whose implementations live in main.
// Their parameter modes are decided here (M49 rule 1): from this
// package's implementations (Counter.Put reads, so Sink.Put's xs would be
// a view) and from //gbc:param on the method, which every implementation
// takes. Filler has no implementation here: without its pin, ReadAll's
// buf would keep Go's owned mode and main's buffer would move.
package sink

type Sink interface {
	//gbc:param xs=mutview
	Put(mut, xs mutview[int])
}

// Counter is this package's implementation: it only reads xs.
type Counter struct{ N int }

func (c mut[Counter]) Put(xs mutview[int]) { c.N += len(xs) }

type Filler interface {
	//gbc:mut
	//gbc:param buf=mutview
	Fill(mut, buf mutview[byte]) int
}

// Feed gives xs to k.
func Feed(k mut[Sink], xs mutview[int]) { k.Put(xs) }

// ReadAll fills buf from f.
func ReadAll(f mut[Filler], buf mutview[byte]) int { return f.Fill(buf) }
