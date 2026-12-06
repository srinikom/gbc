package testing

import (
	"fmt"
	"strings"
	"time"
)

// Fuzz targets (M52 T8; 0040 "Fuzz targets as seed tests"): gbc test
// runs a FuzzXxx function's fuzz function over its seed corpus, the
// values of f.Add and the files of testdata/fuzz/FuzzXxx, as go test
// does without -fuzz. There is no fuzzing engine.
//
// GBC has no reflection, so Fuzz cannot call a typed function. It takes
// an adapter instead: a function of the seed's T and of the seed's
// values, which asserts each value to its type and clones it out of the
// slice (gbc translate writes it around a Go literal):
//
//	f.Fuzz(func(t mut[testing.T], args ref[[]any]) {
//		check(t, clone(*args[0].(string)), *args[1].(int))
//	}, "string", "int")
//
// The type names after the adapter are Go's (reflect's) names of the
// fuzz function's argument types; Fuzz checks each seed against them
// before running any, with go test's messages. A []byte value is held
// in the any as a box (*[]byte).

// F is the state of one fuzz target. Its reporting methods are
// common's, as in Go.
type F struct {
	common
	corpus     []fuzzEntry
	files      []CorpusEntry
	fuzzCalled bool
}

// fuzzEntry is a seed: f.Add's values (path "seed#N") or a corpus file's.
type fuzzEntry struct {
	path   string
	values []any
}

// CorpusEntry is a file of the target's testdata/fuzz directory as gbc
// test read it when it generated the runner: its values, or why it is
// not a corpus file (go test's unmarshal message).
type CorpusEntry struct {
	Path   string // testdata/fuzz/FuzzXxx/name
	Values []any
	Err    string
}

// InternalFuzzTarget is a fuzz target, its name and its corpus files
// (the runner's table, written by gbc test).
type InternalFuzzTarget struct {
	Name   string
	F      *func(mut[F])
	Corpus []CorpusEntry
}

// Add adds a seed to the corpus: its values must match the fuzz
// function's arguments. Each is cloned (Go's fuzz argument types are
// all cloneable).
func (f mut[F]) Add(args ...any) {
	var values []any
	for i := range args {
		v, ok := cloneFuzzValue(&args[i])
		if !ok {
			panic(fmt.Sprintf("testing: unsupported type to Add %s", fuzzTypeName(&args[i])))
		}
		values = append(values, v)
	}
	f.corpus = append(f.corpus, fuzzEntry{path: fmt.Sprintf("seed#%d", len(f.corpus)), values: values})
}

// cloneFuzzValue clones a value of a type fuzzing supports.
func cloneFuzzValue(v ref[any]) (any, bool) {
	switch x := v.(type) {
	case string:
		return clone(*x), true
	case *[]byte:
		p := new([]byte)
		*p = clone(*x)
		return p, true
	case bool:
		return *x, true
	case float32:
		return *x, true
	case float64:
		return *x, true
	case int:
		return *x, true
	case int8:
		return *x, true
	case int16:
		return *x, true
	case int32:
		return *x, true
	case int64:
		return *x, true
	case uint:
		return *x, true
	case uint8:
		return *x, true
	case uint16:
		return *x, true
	case uint32:
		return *x, true
	case uint64:
		return *x, true
	}
	return nil, false
}

// fuzzTypeName is Go's name of v's dynamic type ([]uint8 for the box of
// a []byte).
func fuzzTypeName(v ref[any]) string {
	n := fmt.Sprintf("%T", v)
	if n == "*[]uint8" {
		return "[]uint8"
	}
	return n
}

// checkCorpus returns go test's message when the values do not match
// the fuzz function's argument types ("" when they do).
func checkCorpus(vals ref[[]any], types ref[[]string]) string {
	if len(vals) != len(types) {
		return fmt.Sprintf("wrong number of values in corpus entry: %d, want %d", len(vals), len(types))
	}
	var got []string
	same := true
	for i := range *vals {
		n := fuzzTypeName(&vals[i])
		if n != types[i] {
			same = false
		}
		got = append(got, n)
	}
	if same {
		return ""
	}
	return fmt.Sprintf("mismatched types in corpus entry: [%s], want [%s]", strings.Join(got[:], &" "), strings.Join(types, &" "))
}

// Fuzz runs the fuzz function, through its adapter ff, on each seed of
// the corpus, as a subtest named after the seed (FuzzXxx/seed#0,
// FuzzXxx/<corpus file>). types are the fuzz function's argument types
// (Go's names). A seed of other types, or a malformed corpus file,
// fails the target before any seed runs, as in go test.
//
//gbc:callsite
func (f mut[F]) Fuzz(ff func(mut[T], ref[[]any]), types ...string) {
	if f.fuzzCalled {
		panic("testing: F.Fuzz called more than once")
	}
	f.fuzzCalled = true
	if f.failed {
		return
	}
	for i := range types {
		if !fuzzSupported(&types[i]) {
			panic(fmt.Sprintf("testing: unsupported type for fuzzing %s", types[i]))
		}
	}
	want := clone(types)
	for i := range f.corpus {
		if msg := checkCorpus(&f.corpus[i].values, &want); msg != "" {
			f.log(callsite, msg)
			f.FailNow()
		}
	}
	var errs []string
	for i := range f.files {
		e := mut(f.files[i])
		msg := clone(e.Err)
		if msg == "" {
			msg = checkCorpus(&e.Values, &want)
		}
		if msg != "" {
			errs = append(errs, fmt.Sprintf("%q: %s", e.Path, msg))
			continue
		}
		f.corpus = append(f.corpus, fuzzEntry{path: clone(e.Path), values: take(e.Values)})
	}
	if len(errs) > 0 {
		f.log(callsite, strings.Join(errs[:], &"\n"))
		f.FailNow()
	}
	for i := range f.corpus {
		e := &f.corpus[i]
		path := &e.path
		base := clone(*path)
		if j := strings.LastIndex(path, &"/"); j >= 0 {
			base = (*path)[j+1:]
		}
		sub := newT(f.name+"/"+base, f.chatty)
		sub.last = take(f.last)
		runT(mut(sub), func(t mut[T]) { ff(t, &e.values) })
		f.last = take(sub.last)
		if sub.failed {
			f.failed = true
		}
		lines := sub.report()
		for k := range lines {
			f.out = append(f.out, take(lines[k]))
		}
	}
}

// fuzzSupported reports whether fuzzing supports the type named name
// (Go's list).
func fuzzSupported(name ref[string]) bool {
	switch *name {
	case "[]uint8", "string", "bool", "float32", "float64", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return true
	}
	return false
}

// RunFuzzTargets runs the fuzz targets in order over their seed corpus,
// printing their reports, and reports whether all passed. chatty is
// -test.v.
func RunFuzzTargets(targets []InternalFuzzTarget, chatty bool) bool {
	ok := true
	leakcheck := flag(&"leakcheck")
	last := ""
	for i := range targets {
		start := time.Now()
		before := liveAllocs() - heapString(&last)
		tg := mut(targets[i])
		failed, report, newLast := runFuzzTarget(&tg.Name, tg.F, take(tg.Corpus), chatty, take(last))
		last = newLast
		if leakcheck {
			if n := liveAllocs() - heapString(&last) - heapString(&report) - before; n > 0 {
				failed = true
				report = leakReport(&tg.Name, &report, n, time.Since(start))
			}
		}
		if report != "" {
			fmt.Println(report)
		}
		if failed {
			ok = false
		}
	}
	return ok
}

// runFuzzTarget runs one fuzz target, as runTest runs a test; its F is
// dropped on return.
func runFuzzTarget(name ref[string], fn func(mut[F]), files []CorpusEntry, chatty bool, last string) (bool, string, string) {
	f := F{common: common{name: clone(*name), chatty: chatty, start: time.Now()}, files: files}
	f.last = last
	if f.chatty {
		fmt.Printf("=== RUN   %s\n", f.name)
		f.last = clone(f.name)
	}
	callF(mut(f), fn)
	f.runCleanups()
	f.finished = true
	lines := f.report()
	return f.failed, strings.Join(lines[:], &"\n"), take(f.last)
}

// callF runs fn(f) and stops the unwinding FailNow and SkipNow start.
func callF(f mut[F], fn func(mut[F])) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); !ok || e != errGoexit {
				panic(r)
			}
		}
	}()
	fn(f)
}
