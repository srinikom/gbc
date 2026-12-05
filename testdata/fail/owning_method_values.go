package main

// Owning method values (M57, docs/design/0044-consuming-receivers.md
// decision 4): an escaping method value moves its non-Copy receiver, so
// a later use is "use of moved value". Type rules:
// owning_method_values_types.go; Copy receivers:
// testdata/translate/fail/method_value_copy.go.

type Log struct{ lines []string }

func (l *Log) Write(s string) { l.lines = append(l.lines, s) }
func (l *Log) Count() int     { return len(l.lines) }

type T struct{ xs []int }

func (t T) Len() int { return len(t.xs) }

func twoMethodValues() (func(string), func() int) {
	lg := Log{}
	//gbc:move
	w := lg.Write
	return w, lg.Count // ERROR move "use of moved value: lg"
}

func valueReceiver() (func() int, int) {
	t := T{xs: []int{1}}
	//gbc:move
	f := t.Len
	return f, len(t.xs) // ERROR move "use of moved value: t"
}

func main() {}
