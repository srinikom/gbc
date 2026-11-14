package util

func Name() string { return "a/util" }

type T struct{ V int }

func (t T) Get() int { return t.V }
