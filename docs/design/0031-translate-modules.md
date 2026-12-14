# 0031 — Translating multi-package modules

Status: implemented (M35, 2026-11-19). Builds on 0013 (packages), 0016 (translator),
0025 (translator lifetimes).

## Motivation

`gbc build` compiles modules with several local packages (0013), but
`gbc translate` accepts only one `package main` that imports standard
packages. On a two-package module:

```
$ gbc translate -o out .
main.go:6:2: cannot translate: import "example.com/app/shop": only standard packages can be translated
$ gbc translate -o out ./shop
gbc translate expects package main, got package shop
```

The only way round is merging the packages into one `package main` by
hand, translating, and splitting the result again. Real Go programs are
split into packages, and M34's proposed direction (a Go HTTP layer
translated into `stdlib/_src/net/http`) needs a library package
translated on its own. A second gap blocks that: `gbc check` rejects any
package that is not `main` ("the program's package must be package
main"), and the translator verifies its output with the GBC checker.

## Decisions

Taken in the 2026-11-19 planning session.

1. **Whole-module translation.** `gbc translate` loads the root package
   given on the command line and every local package it reaches through
   imports (0013 resolution: `go.mod` in the directory or a parent, its
   `module` line, `M/sub/dir` → `sub/dir`). All of them are translated
   by **one** analysis: one call graph for mode inference, one set of
   pattern plans (mutexes, globals, borrowing structs, reference and
   index results), and one check-and-repair loop over every output file.
   Everything that today propagates within a package propagates across
   packages unchanged:
   * `-rc`: an aliased `*shop.Item` anywhere in the module makes `Item`
     `rc[cell[Item]]` in `shop`, its declaring package (superseded by
     M49 rule 3: only aliasing in `shop` does; an importer's aliasing
     is an error suggesting `//gbc:shared` on `Item`);
   * a method of an interface declared in one package is `mut` when an
     implementation in any package of the module has a `mut` receiver
     (superseded by 0040 review Q5, M48 T12: only implementations in
     the interface's package make it `mut`; one in another package
     needs `//gbc:mut` on the method);
   * a function used as a function value in any package keeps Go's owned
     parameter modes (0029) (superseded by M49 rule 2: only a use in
     its own package does; another package's use needs
     `//gbc:param NAME=own`, 0040 "Implementation notes (M49)");
   * borrowing structs and lifetime-annotated results (0025) keep their
     lifetime parameters in importers' signatures (M49 rule 2: whether a
     struct borrows is decided by its own package's stores or
     `//gbc:borrows`; writes through a result by its own package, an
     exported pointer result being `mut`);
   * repairs (clones, goroutine clones, rc types) may change any package.

   **Consequence:** a package's translation can depend on its importers.
   `shop` translated alone and `shop` translated as part of a module
   whose `main` aliases `*shop.Item` differ. This is reported, not
   hidden: a `-rc` warning names the aliasing site, which may be in
   another package.
2. **Library packages.** The root may be a non-main package
   (`gbc translate -o out/ ./shop`): it and its local imports are
   translated, with modes inferred from the bodies only (no callers in
   the module — exactly how exported functions are inferred today when
   nothing calls them).
3. **`gbc check` on library packages.** `gbc check DIR` where DIR holds a
   non-main package type-checks and borrow-checks that package and its
   imports, without requiring `func main` and without generating code.
   `gbc build` and `gbc run` still require `package main`. This is a
   driver change, not a language change: the checker already checks
   every imported package in full (0013), it only refuses a non-main
   root. The translator uses it to verify library roots.
4. **Output layout.** With `-o DIR`, each translated package is written
   to the same module-relative directory under `DIR`, and `go.mod` is
   copied, so `gbc build DIR` (main root) or `gbc check DIR/sub` (library
   root) works on the result. A root that reaches more than one package
   needs `-o` ("translating several packages needs -o DIR"); a single
   package keeps today's behaviour (stdout, one `// ---- name ----`
   header per file).
5. **Diagnostics.** All packages' diagnostics are reported, at Go
   positions, sorted by file path relative to the module root, then
   position. `-partial` writes every package, including the ones with
   errors.
6. **Generated helpers** (`_box_T`, `_new_atomic_T`, `_rc_T_next`, …) are
   emitted in the package whose code uses them, and use only operations
   that package's Go code already used (an unexported field is accessed
   only by helpers in its own package, because only that package's Go
   code can access it). No exported name is ever added to a package.
7. **Imports.** Type names from other packages are printed with the
   file's own import name (renamed imports, `import g "M/geom"`, keep
   their name). Standard-library signatures are looked up by import
   path, so a local package named like a standard one (`M/strings`)
   cannot be confused with it.
8. **Out of scope** (third-party modules: superseded by M50 T1, which
   resolves `require` and `replace` with go list and translates the
   required packages with the module; 0040 "Module resolution").
   Third-party modules (`require` lines; rejected at
   the import as today, with the message changed to "not a standard or
   local package"), `replace` directives, vendoring, workspaces
   (`go.work`), test files (`_test.go`, skipped as today), several roots
   on one command line.

## Accepted examples

```go
// shop/shop.go                          // shop/shop.go (GBC)
package shop                             package shop

type Item struct {                       type Item struct {
	Name string                              Name string
	Qty  int                                 Qty  int
}                                        }

func (it *Item) Add(n int) { it.Qty += n }  func (it mut[Item]) Add(n int) { it.Qty += n }

func Label(it Item) string {             func Label(it ref[Item]) string {
	return strings.ToUpper(it.Name)          return strings.ToUpper(&it.Name)
}                                        }

// main.go                               // main.go (GBC)
it := shop.Item{Name: "apple", Qty: 1}   it := shop.Item{Name: "apple", Qty: 1}
it.Add(2)                                it.Add(2)
fmt.Println(shop.Label(it), it.Qty)      fmt.Println(shop.Label(&it), it.Qty)
```

Cross-package `-rc` (decision 1): `bank.Open` stores one `*Account` in a
map and a slice of package `bank`; `main` updates it through the map.
With `-rc`, `Account` becomes `rc[cell[Account]]` in `bank`'s field and
result types, and `main`'s update a `BorrowMut()` guard, as for the
single-package `testdata/translate/bank.go`.

## Rejected examples

```go
// a third-party import
import "github.com/google/uuid"
// cannot translate: import "github.com/google/uuid": not a standard or local package
```

```go
// gbc translate ./... or two roots
// gbc translate: one package per translation (got 2)
```

Every cross-package case that cannot be expressed is rejected with the
same `CANNOT` diagnostics as within one package, at the Go position in
whichever package it occurs.

## Ownership invariants

None new. The translator never weakens GBC's checks: its output must
pass `gbc check` (the full borrow checker over every package) before it
is written, and a program it cannot express is rejected. Library checking
(decision 3) runs exactly the checks a main-rooted build runs on an
imported package. Cross-package ownership was already part of every
signature (0013: "the borrow checker works per function and never looks
into callee bodies").

## Compatibility impact

None on the language. `gbc check` accepts a non-main package where it
reported an error before. `gbc translate` on a single `package main`
produces byte-identical output (the existing translate goldens are the
regression test). The "only standard packages can be translated"
message changes for local imports (they now translate) and third-party
imports (new wording).

## Tests

* `testdata/translate/mod/NAME/`: Go modules (`go.mod`, several
  packages) with a golden tree `NAME.gbc.golden/`; the translation must
  build with `gbc build`, run leak-free and print what `go run` prints;
  translating twice gives identical output (`TestTranslateModules`).
* One module fixture per cross-package coupling: `-rc` across packages,
  an interface implemented in another package with a `mut` method, a
  function value of another package, a generic function and a borrowing
  struct (lifetimes) used across packages, a library with mutable
  package-level state (atomics / mutex pattern) used from `main`, a
  renamed import.
* `testdata/translate/mod/fail/NAME/`: cross-package rejections with
  `// CANNOT "message"` at the Go positions, in any package.
* Library roots: a fixture translated with `./lib` as the root; the
  output passes `gbc check` (decision 3) and a hand-written GBC `main`
  using it runs.
* `gbc check` on libraries: `testdata/pkgs/` fixtures (a library that
  checks; a library with a borrow error reported in the library).
* Proof point: `bank` (`-rc`) and `inventory` (`-clone`) split into 2–3
  packages each; their module translations print what `go run` prints
  and what the single-package translations print, leak-free and under
  `make sanitize`.

## Implementation notes (M35)

* `internal/translate/module.go`: `go.mod` discovery, the local import
  graph in dependency order (root last; import cycles reported), and an
  importer serving the module's packages to `go/types`, which checks them
  in that order into one `types.Info`. A root that reaches no local
  package is translated exactly as before (package path `main`, base-name
  output), so single-package output is byte-identical.
* The translator's single-package assumptions became module-wide:
  package-level variables of any translated package (`global`), generated
  names avoiding every package's scope (`declared`), interfaces of every
  package in `unifyMethods`, standard-library signatures keyed by import
  path, helpers recorded per file (`addHelper`) and the type qualifier
  using the file being generated (`curFile`, renamed imports).
* The GBC check of each repair round writes the output tree with
  `go.mod` and checks the root with `driver.CheckPaths` (decision 3), so
  library roots are verified without a `main`.
* Found on the way: the translator's borrowing-struct planner rejected a
  qualified composite literal (`lex.Lexer{Src: buf}`); and the GBC
  checker could not infer the type parameters of a generic declared in
  another package (`coll.Top(&s)`), fixed as maintenance (4ca3fd5).
* Third-party imports are rejected before type checking, so the message
  does not depend on whether the module is in the Go module cache.

## Unresolved questions

* A stable library API independent of importers (decision 1's
  consequence): a later option could freeze a package's exported
  signatures and turn cross-package couplings into diagnostics.
* Several roots / `./...` in one run, and incremental retranslation of
  one package of a translated module.
* Third-party modules (needs `require` resolution in the compiler first,
  0013).
