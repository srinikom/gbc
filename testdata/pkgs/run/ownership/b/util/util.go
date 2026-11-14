package util

func Name() string { return "b/util" }

type T struct{ V string }

func (t ref[T]) Get() string { return clone(t.V) }
