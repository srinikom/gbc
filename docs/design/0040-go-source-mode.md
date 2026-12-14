# 0040 — Go source mode: Go code as the source of truth, `//gbc:` directives

Status: implemented (M47-M53; closed 2026-12-03 and 2026-12-04).
Accepted 2026-12-02 (human; planning branch `go-compatible-directives`):
decisions 1, 2 and 5 with M47, the rest with M48-M53. Still open: making
untagged GBC syntax an error by default (M53 T7 step 2, opt-in with
`-strict`), and the directive gaps queued as M55-M60.
Builds on 0016 (translator), 0025 (translator lifetimes), 0031 (modules),
0013 (packages), 0014 (stdlib). Related: M36 (erase GBC to Go: the
opposite direction, which this proposal would mostly replace), 0041 (C
package tree).

## Motivation

Today a Go program reaches GBC in two steps: `gbc translate` writes GBC
source (`ref[T]`, `mut(x)`, `&func`, `mutex[T]` …), and from then on the
program lives in GBC. That source is no longer Go: `go build`, `go vet`,
`go test -race`, gopls and every Go tool reject it, and M36 found that no
shim package can make it Go again (methods cannot be declared on generic
aliases, `ref`/`mut`/`clone` cannot be exported, `&"lit"` and `&func` are
not Go).

Go's greatest asset is its ecosystem: its modules, its tools and the
people who know them. A user who must fork their code into a new language
to try GBC, and cannot go back, will not try it.

The theory to test: **keep the Go code as the only source.** GBC compiles
Go directly. Everything the translator can infer stays implicit; the few
decisions it cannot make (share or copy? who owns this pointer? which
method is the destructor?) are written as `//gbc:` comment directives,
which Go ignores. The same files then:

1. build, vet, test and race-check with the Go toolchain, unchanged;
2. compile with GBC to a GC-free, borrow-checked binary that behaves like
   the Go one;
3. can use other Go modules, translated the same way, with hints kept
   outside the module when its source cannot be edited.

GBC syntax is retired as a user language (review, 2026-12-02): Go plus
directives is the only way to write programs. GBC syntax survives only in
`gbc`-tagged escape-hatch files (decision 5) and in the standard library
until a later milestone converts it (M53).

## Facts checked (Go 1.26.2, 2026-12-02)

* A file with `//go:build gbc` may contain GBC syntax (`view[int]`
  parameters, `mut[T]` receivers, `&func`, `&"lit"`, `mut(s)`):
  `go build`, `go vet` and `go run` skip it, and `gofmt` parses it.
* `//gbc:...` comments are ignored by `go build` and `go vet`. So are
  unknown `//go:xxx` comments today, but the `//go:` prefix is reserved
  for the Go toolchain.
* `gbc` reads every non-test `.go` file and ignores `//go:build` lines
  (`internal/frontend/load.go`); third-party imports are rejected at load
  time.
* The translator type-checks Go with `go/types` and `importer.Default()`
  (`internal/translate/translate.go`), so it already needs a host Go
  toolchain.

## Review outcome (human, 2026-12-02)

These answers are folded into the decisions below and the plans
(M47-M53).

| Question | Answer |
|---|---|
| Q1 directive prefix | `//gbc:` |
| Q2 role of Go-source mode | **Go only**: GBC syntax retired as an input language; kept only in `gbc`-tagged escape-hatch files and in the standard library until M53 converts it |
| Q3 `//gbc:closer` | auto-close at end of scope if the program did not call `Close`; GBC tracks a closed flag, so `Close` is idempotent |
| Q4 flag for class 2 differences | no flag: the directive is the acknowledgement; `gbc build -explain` lists every divergent site |
| Q5 interface mutability across packages | interface methods are read-only unless marked `//gbc:mut` in the interface's package (or a hint); a mutating implementation elsewhere is an error suggesting it |
| Q6 hints | one `gbc.hints` per main module, keyed by module@version; a shared registry later, not in M50 |
| Q7 reachability | compile only code reachable from `main` |
| Q9 tests | `gbc test` as its own queued milestone (M52) |
| Q10 unsafe/reflect/cgo | reachable use rejected with the call chain; `//gbc:unsupported` (in source or hints) or a `gbc`-tagged twin replaces the function |
| M36 (erase GBC to Go) | dropped: superseded by this proposal |

## Decisions (accepted 2026-12-02)

### 1. Pipeline

`gbc build|run|check` accept a Go package or module as they accept GBC
today. For Go input:

1. **Load.** Read `go.mod`; select files with Go's build constraints for
   the target GOOS/GOARCH plus the `gbc` tag (decision 5); resolve
   imports (local packages, standard library, and since M50 module
   dependencies).
2. **Type-check** with `go/types`, as the translator does.
3. **Parse directives** (decision 3) and attach them to declarations,
   fields and statements. Unknown or misplaced directives are errors.
4. **Infer** modes, borrows, clones, mutex grouping and lifetimes with the
   translator's analysis (0016, 0025), directives acting as fixed points
   the inference must respect.
5. **Lower** to GBC in memory and check with GBC's type and borrow
   checker; repair as the translator does today.
6. **Report** every diagnostic at its Go source position, with the
   directive that would resolve it when there is one
   (`add //gbc:clone to copy here`).
7. **Generate** C (0041) with `#line` directives pointing at the Go
   files, so debuggers and panics show Go positions.

The first version may lower through GBC source text held in memory
(today's translator output) with a position map; a direct AST lowering is
a later optimisation, not a semantic change.

### 2. The compatibility invariant

A Go package that GBC accepts:

* **is unchanged**: GBC never rewrites the user's files (only `gbc
  translate -w` edits them, and only to add or remove `//gbc:` lines);
* **still builds with Go**: directives are comments; `gbc`-tagged files
  always have a `!gbc` twin (decision 5);
* **behaves as the Go build does**, except where the source says
  otherwise. Behaviour differences fall in three classes:
  1. *within Go's own freedom*: map iteration order (Go randomises; GBC's
     insertion order is one valid Go order), goroutine scheduling,
     `%p`-style addresses. Not differences: no directive needed.
  2. *acknowledged*: a directive makes the choice (`//gbc:clone` copies
     where Go would share). Allowed only where the user wrote it; no
     build flag is needed (review Q4), and `gbc build -explain` lists
     every such site.
  3. *limits*: fixed goroutine stacks, the goroutine count, no
     preemption (docs/gbc_vs_go.md). Documented, not per-site.
  Anything else is rejected with a diagnostic, never compiled with a
  silently different meaning. This is the translator's existing rule
  ("exact clones only") promoted to a guarantee.

### 3. Directive syntax

* Form: `//gbc:NAME args`, no space after `//`, like `//go:` directives.
  Placed on the line(s) directly above a declaration, field, interface
  method or statement, or at the end of the same line.
* Prefix `//gbc:` (not `//go:gbc...`): the `//go:` namespace belongs to
  the Go toolchain, and gofmt, linters and `go vet` treat other `//x:`
  prefixes as ordinary comments.
* Every directive is validated: unknown name, wrong placement, a name
  that refers to no parameter, or a directive the inference no longer
  needs (stale) are errors (stale: a warning, `-strict` makes it an
  error).
* The same directives may live in a **hints file** outside the source
  (decision 6), addressed by qualified name.

### 4. Directive catalog (initial)

Each entry is one implementation task (M48). "Inferred" means the
translator already decides it; the directive only pins or overrides it.

| Directive | Placement | Meaning | Today's translator |
|---|---|---|---|
| `//gbc:param x=MODE ...` | func/method, interface method (M49 T4; confirmed by the human at the M49 close-out, 2026-12-04) | pin a parameter's mode: `own`, `ref`, `mut`, `view`, `mutview`; on an interface method every implementation, in any package, takes the mode | inferred (0016 table) |
| `//gbc:recv ref\|mut` | method | pin the receiver mode | inferred |
| `//gbc:result borrows(x)` | func/method | the result borrows from parameter `x` (`ref`/`view` result) | inferred in simple cases (0025) |
| `//gbc:mut` | interface method | the method mutates its receiver | inferred within one package only |
| `//gbc:clone` | statement | copying is acceptable here where Go shares (the `-clone` flag, per site) | `-clone` (whole program) |
| `//gbc:clone` | slice field, struct type (M97, 0073 decision 2) | the field (every slice field of the type whose elements copy exactly and own nothing) owns a copy of each borrowed slice stored into it; it never makes its struct borrowing | not available |
| `//gbc:shared` | type | `*T` values are shared: `rc[cell[T]]` | `-rc` (whole program) |
| `//gbc:shared sync` | type | shared across goroutines: `arc[mutex[T]]` | not available |
| `//gbc:shared` | `x := ...` of a map or slice | the value is shared by its copies in the function: `rc[cell[...]]` (M53 P5) | not available |
| `//gbc:shared` | `x := ...` or `var x T` of another Copy type (float, struct, array) | the variable is shared with the closures and goroutines that capture it: `arc[mutex[T]]` (M56, 0046) | not available |
| `//gbc:weak` | field | a back pointer (parent, prev): `weak[...]` | not available |
| `//gbc:borrows` | struct type | pointer/slice fields borrow (lifetime struct, 0025) | inferred |
| `//gbc:guards f1 f2` | `sync.Mutex` field | the fields this mutex protects: they move into `mutex[struct{...}]` | inferred from lock regions |
| `//gbc:locked mu` | method | a "Locked" helper: runs with the caller's lock of the receiver's `mu`, through a hidden guard parameter (0047, M60) | not available (an error names it) |
| `//gbc:closer` | `Close` method | the type's destructor: called at end of scope unless the program already called `Close` (a hidden closed flag makes `Close` idempotent) | not available |
| `//gbc:take` | statement | move out and leave the zero value | inferred in patterns |
| `//gbc:move` | statement | the values assigned or passed move, as GBC moves them; a later use is an error (M53 P1) | not available |
| `//gbc:drop` | `Drop` method | the method is the destructor, run when the value is destroyed (M53 P3); a `Drop` method without it is an error | not available |
| `//gbc:unsupported "why"` | func | GBC does not compile this function; a call to it is a compile error naming the reason | not available |

Directives are deliberately coarse and few. A directive that is needed in
many places is a sign the inference should learn the pattern instead.

### 5. Build constraints and escape hatches

* GBC selects files exactly as `go build` does (`go/build/constraint`,
  `_GOOS`/`_GOARCH` suffixes), with the extra tag `gbc` set. `_test.go`
  files stay excluded until a test runner exists (open question 9).
* A file tagged `//go:build gbc` may be written in **GBC syntax**: the
  escape hatch for code the inference cannot express, and the only place
  user code may use GBC syntax. Go never compiles it, so it must have a
  `//go:build !gbc` twin. A GBC-syntax file without the `gbc` tag is an
  error once M53 retires GBC input.
* `gbc vet` checks the pair: the two files declare the same exported API
  (names and, after mapping modes away, Go-identical signatures).

### 6. Hints files for code you cannot edit

Third-party modules live read-only in the module cache. Their directives
go in a hints file in the main module:

```
# gbc.hints — directives for packages outside this module
example.com/lib@v1.4.0
  func (*Tree).Insert    //gbc:param n=own
  type Node              //gbc:shared
  field Node.parent      //gbc:weak
```

* Addressed by package path and version (a version change makes stale
  hints visible).
* Same validation as in-source directives.
* `gbc translate -hints` writes suggested entries for a dependency.
* One `gbc.hints` per main module (review Q6). A shared, community hints
  registry is a later idea, not part of M50.

### 7. `gbc translate` changes meaning

`gbc translate` no longer needs to emit GBC. Its new default:

* `gbc translate ./...`: report what GBC would decide, and every place a
  directive is needed, with the directive text;
* `gbc translate -w ./...`: insert those directives into the Go files
  (the only command that edits user code; gofmt-stable; nothing else
  changes);
* `gbc translate -pin`: also write inferred `//gbc:param`/`//gbc:recv`
  for exported API, so a later change in a body cannot silently change a
  package's GBC signature;
* `gbc translate -emit-gbc -o dir`: today's behaviour, for inspection.

### 8. Standard library calls

Go code calls Go's standard library. The translator already maps those
calls onto GBC's library signatures (`stdsig.go`). Coverage of GBC's
library is therefore the limit on what Go code compiles, and M50's
corpus measures it per package and function.

## Accepted examples

```go
// Plain Go: everything is inferred. go build and gbc build both accept it.
type Stack struct{ items []string }

func (s *Stack) Push(v string) { s.items = append(s.items, v) }
func (s *Stack) Len() int      { return len(s.items) }
```

```go
// Go shares cfg between two services. GBC needs to know that is meant.
//gbc:shared
type Config struct{ Verbose bool }

func main() {
	cfg := &Config{}
	api := Service{"api", cfg}
	db := Service{"db", cfg}
	cfg.Verbose = true
	...
}
```

```go
type Node struct {
	children []*Node
	//gbc:weak
	parent *Node // Go: a plain pointer; GBC: weak[...], no cycle leak
}
```

```go
a := []int{1, 2, 3}
//gbc:clone
b := a // GBC copies; this program never writes through both names
```

## Rejected examples

```go
a := []int{1, 2, 3}
b := a
b[0] = 9
fmt.Println(a, b)
// gbc: main.go:7:7: a is shared with b and changed through b (line 8);
//   GBC values have one owner. Add //gbc:clone to copy (changes this
//   program's output), or share it: make it a *[]int with //gbc:shared
```

```go
//gbc:clone
b := a
b[0] = 9
fmt.Println(a, b)
// accepted; behaves differently from Go, and the source says so
```

```go
//gbc:parm x=ref   // error: unknown directive gbc:parm (did you mean gbc:param?)
```

As implemented (M48; `gbc check`, each in its own `main`), the first
and the last are reported as:

```
main.go:9:2: error[translate]: cannot translate: a is used after it was moved (at line 7); Go slices share their elements, GBC slices have one owner (add //gbc:clone above line 7 to copy here, which changes behavior if a copy is modified)
main.go:3:1: error[translate]: unknown directive //gbc:parm (did you mean //gbc:param?)
```

and the `//gbc:clone` program prints `[1 2 3] [9 2 3]`.

## Ownership invariants

Unchanged: every program is checked by GBC's own type and borrow checker
after lowering, exactly as today's translator output is. Directives can
only choose among forms the checker then verifies (a wrong `//gbc:param
x=ref` produces a borrow or mutability error, not unsafety). `//gbc:shared`
and `//gbc:weak` introduce run-time checks (`cell` borrow panics) that Go
does not have: a class 2 difference, reported when a check fails.

## Compatibility impact

* New input language for `gbc build/run/check`: Go modules. GBC syntax
  input keeps working until M53, then only in `gbc`-tagged files and the
  standard library.
* `gbc translate`'s default output changes (decision 7); `-emit-gbc`
  keeps the old one, for inspection only.
* The run and fail fixtures (several hundred GBC-syntax programs) test the
  checker itself; M53 decides whether they are converted, tagged, or kept
  as an internal test input.
* M36 (erase GBC to Go) is dropped: superseded.

## Tests

* Every `testdata/translate/*.go` input becomes a Go-source-mode run
  fixture: `go build` + `go vet` clean, `gbc run` output equal to
  `go run`'s.
* Go by Example runs through Go-source mode (manifest unchanged).
* Directive fixtures: one run and one fail fixture per directive;
  misplaced, unknown and stale directives.
* `TestGoSourceUnchanged`: building never modifies a source file.
* `TestGoStillBuilds`: every Go-source fixture, with its directives and
  `gbc`-tagged files, passes `go vet` and `go build`.
* Ecosystem corpus (M50).

## Implementation notes (M47)

**Input language (T1).** `translate.DetectLang` decides from syntax
alone. A package is GBC if any file uses a name that GBC predeclares and
Go does not (`ref`, `mut`, `view`, `mutview`, `take`, `clone`, `split`,
`mutex`, `rwmutex`, `cell`, `rc`, `arc`, `weak`, `copyable`,
`cloneable`, `lifetime`) as a free identifier the package does not
declare and no import is named, or takes `&` of a function literal or a
basic literal. Otherwise it is Go. Free identifiers come from the
parser's object resolution (`ast.File.Unresolved`), so Go fields,
composite-literal keys, locals, parameters and labels named `view` or
`mut` do not count. The driver (T4) adds a fallback: a package detected
as Go whose Go type check fails is compiled as GBC, for GBC programs that
use only Go syntax with GBC library signatures (`strconv.Atoi(&s)`); the
fallback ends with M53. `-lang=go|gbc|auto` (default `auto`) overrides
detection; the test harness passes `gbc` for the existing GBC fixtures
(the 40 `// gocompat` run fixtures stay on the GBC path until M53, as
decided). Measured on 2026-12-02: all 36 `testdata/translate` inputs
detect as Go; of 148 run fixtures, 47 detect as Go (40 gocompat, 7
panic/scheduler programs in Go syntax); of 98 fail fixtures, 21 do (Go
programs GBC rejects, such as use after move).

**Build constraints (T2).** `internal/gofiles.List(dir, withTag)` selects
a directory's files with `go/build`'s `Context.MatchFile`: `//go:build`
lines, `_GOOS`/`_GOARCH` suffixes, `_`/`.` files skipped, cgo files
excluded (cgo is off), `_test.go` skipped; the host GOOS/GOARCH from the
environment, as `go/build` reads them. The frontend (root directory and
local imports) selects with the `gbc` tag; the translator, which reads
the package as Go, without it. Explicitly named files are always used,
as with `go run file.go`, so `bench/*.go` (`//go:build ignore`) still
build. A package with a `gbc`/`!gbc` pair builds with `gbc` (the `gbc`
file) and with `go` (its twin).

**Lowered files (T3).** `translate.Result.Lowered` lists every output
file before formatting, in input order, with its Go file, output name and
package path. The translator builds output by source edits, so the
lowered text maps back byte by byte: `GoOffset` (copied text to the same
Go byte, inserted text to the offset it was inserted at, flagged
`inserted`) and `GoPosition` (line and column). `Result.Files` (gofmt'd,
what `gbc translate` writes) is unchanged; Go-source builds compile the
unformatted text so the map stays exact.

**Driver wiring (T4).** `internal/gosrc.Compile` sits above the
translator and the driver (the translator already calls the driver to
check its output, so the driver cannot call the translator). With
`-lang=auto` (the CLI default) it detects the root package's language
(T1) on the files `go build` would select; GBC input goes to the driver
as before; Go input is translated, and each lowered file replaces its Go
file through a `frontend.Overlay` (absolute path → contents) in the
driver's loader. The translator's own check (`gbcCheck`) uses the same
overlay instead of a temporary copy of the program, so Go-source builds
write no file (`TestCompileWritesNothing`): it loads the root package
from the paths it was given, so local imports resolve against the
module's own `go.mod` and `gbc`-tagged files beside the Go files are read
from disk (which makes `testdata/gosrc/constraints` translate and run;
T5 adds its fixture). In-memory sources (`TranslateSources`) are checked
under a nonexistent root so that no `go.mod` above the working directory
applies. Translation failures are `error[translate]` diagnostics at Go
positions. `-clone` and `-rc` pass through to the translator for Go
input until directives replace them (M48). `bench/run.sh` and
`bench/translate.sh` pass `-lang=gbc`: their programs are hand-written
GBC, some in plain Go syntax.

**Mixed packages (T5).** A package with a `gbc`/`!gbc` pair is Go
input: the translator reads it without the tag (the `!gbc` twin), the
overlay replaces the Go files, and the loader, selecting with the tag,
reads the `gbc` file from disk beside them, so GBC checks the lowered Go
files together with the hand-written GBC file. Call sites in Go files
are lowered against the modes inferred from the `!gbc` twin: a `gbc`
twin must declare the same modes (`testdata/gosrc/mixed`: `Add(s
ref[string])` because the twin only reads `s`). Before checking, the
translator compares each function of a `gbc` file with the lowered
declaration of the same receiver type and name, and reports a function
whose types differ once, at its Go declaration, with both signatures:
`the gbc twin counter_gbc.go:9 declares (c mut[Counter]) Add(s string),
but this function lowers to (c mut[Counter]) Add(s ref[string])`
(decision 2026-12-02: report the mismatch; the translator does not read
GBC signatures; `TestMixedErrors`, `testdata/gosrc/fail/twinmodes`).
Errors inside a `gbc` file are reported at its own position as
`error[translate]: <category>: <message>`.

**Diagnostics at Go positions (T6).** Errors reach the user at Go
positions by two routes. The translator checks its output and reports
what remains as `error[translate]` at Go positions (`explain`, with the
cause's line in the message: "v is used after it was moved (at line
12)"). Anything the compilation of the lowered files reports afterwards
is moved by `gosrc.toGoPositions`: a position in copied text goes to
the same Go text, and one in inserted text (a borrow `&`, a `clone(...)`,
a temporary) goes to the Go position it was inserted at, which is inside
the statement that produced it. Positions in `gbc` files and the
standard library are left alone. Errors in imported packages of the
module name their own Go file (`testdata/gosrc/fail/pkgerr`).

**Sources stay untouched (T7).** Go-source builds only read user files
(`os.ReadFile` through the overlay); lowered text, objects and caches
live in memory, `$GBC_CACHE` and the output path. `TestGoSourceUnchanged`
runs the CLI on a read-only package and compares hashes and mtimes.

**`#line` directives (T8).** For Go input `gosrc` passes
`driver.CompileOptions.Lines` (lowered position → absolute Go file and
line), and codegen writes `#line N "file.go"` before each IR statement
and terminator whose line changes. A `#line` numbers only the next
line, so it is repeated before every C line of the statement; after
each function a `#line` returns the following code to its place in the
C file. The CLI compiles Go input with `-g` (`BuildOptions.Debug`), so
gdb, addr2line and sanitizer reports name Go lines: a panic in
`testdata/gosrc/lines/panic` traces to `main.go:9` (the index) and
`main.go:15` (the call); ASan's leak report for the `rc` cycle in
`lines/cycle` names the allocations at `main.go:15` and `:16`. GBC
input is unchanged (no `Lines`, no directives, no `-g`). The standard
library, which has no file on disk, keeps C lines.

**Go by Example (T11).** `TestGoByExample` moved to `internal/gosrc`
(the translator's tests cannot import it) and compiles each example as
Go source; statuses are unchanged, and the run takes about as long
(translation and checking dominate either way).

**Lowering cache (T12).** Successful lowerings are stored in the cache
directory's `lowered/` (the object cache's directory: `$GBC_CACHE`,
`off`, `gbc clean -cache` empties both). An entry is looked up by the gbc
executable's hash, the translator flags and the absolute root paths; it
records every file the translation read (Go files, `gbc` files beside
them, `go.mod`) with its SHA-256, and each package directory's Go files
with and without the `gbc` tag. A hit requires all of them unchanged
(mtimes are not used), restores the lowered text and its position maps,
and skips translation; `gbc build -x` prints `lowering cache hit` or
`miss`. Failed translations are not cached. Debug builds use
`-fdebug-prefix-map` for the temporary directory (outside the object
cache key), so cold and warm builds produce identical binaries.

**Docs (T13).** README "Compiling Go source" (a quick start whose
commands and output were run on 2026-12-02), `docs/gbc_vs_go.md` "Compiling
Go source directly", `docs/limitations.md` "Go source mode".

**`-explain` (T14).** Errors in Go files show Go only. With
`-explain` (`gosrc.Options.Explain`), each gets notes at its position:
`in GBC: ...` for every lowered line made from the error's Go line
(text copied from it or inserted for it, comments dropped, at most 4),
and `inferred: func ...` with the lowered signature of the enclosing
function, unless the error is on the declaration itself
(`translate.Lowered.Explain`; `testdata/gosrc/explain`). Listing every
class-2 divergent site (decision 2) needs the directives of M48: see
"gbc build -explain lists divergences (T25)".

## Implementation notes (M48)

One-page user reference for every directive and tool:
`docs/directives.md`.

### Directive parser (T1, 2026-12-03)

`internal/directive.Collect` returns a Go file's `//gbc:` directives in
source order, each with its name, arguments (split at spaces; a quoted
argument, as in `//gbc:unsupported "why"`, is unquoted) and target:

* a directive on the lines directly above (in the comment group's last
  run of consecutive lines, as `//go:` directives and doc comments) or
  at the end of the first line of a target attaches to the outermost
  target starting on that line;
* targets: a function or method (`*ast.FuncDecl`), a type or var/const
  spec (a lone `type T ...` attaches to its spec; in a `type ( ... )`
  group, to each spec), a struct field, an interface method, and a
  statement in a block or case clause (including function literals'
  bodies);
* a directive inside an expression (a multi-line composite literal or
  call, also at the end of an expression's line) is an error; so is one
  attached to nothing (an import, a parameter, a closing brace, a blank
  line before the target) and a malformed one (upper-case or empty
  name, unterminated string). `// gbc:x`, with a space, is an ordinary
  comment, as with `//go:`.

What each directive means, where it is allowed and whether its name
exists is the consumers' business (validation, did-you-mean: T2).
`internal/directive` tests: every placement, the rejected ones, and
`Collect` over the 500 Go files under `testdata/` with no error.

### Validation (T2, 2026-12-03)

The translator collects each Go file's directives as it parses it and
checks them with `directive.Validate`; every problem is an error at the
directive's Go line (category `translate`), and translation stops there:

| problem | message |
|---|---|
| unknown name | `unknown directive //gbc:parm (did you mean //gbc:param?)` (edit distance ≤ 2) |
| wrong placement | `//gbc:move applies to a statement, not a function` |
| malformed arguments | `//gbc:param: name=MODE expected, not "a"`, `//gbc:recv: ref or mut expected`, `//gbc:shared: no argument, sync or arc expected`, `//gbc:unsupported: one "reason" expected`, `//gbc:mut: takes no arguments` |
| missing parameter or field | `//gbc:param: C has no parameter c`, `//gbc:result: E has no parameter or receiver x`, `//gbc:guards: the struct has no field Missing` |
| wrong target type | `//gbc:weak: the field is not a pointer`, `//gbc:borrows: the type is not a struct`, `//gbc:guards: the field is not a sync.Mutex or sync.RWMutex`, `//gbc:closer: applies to a Close method`, `//gbc:recv: E is not a method` |
| duplicate | `duplicate //gbc:clone`, `//gbc:param: parameter a pinned twice` |
| conflict | `conflicting //gbc:shared and //gbc:shared sync on one type`, `conflicting //gbc:clone and //gbc:take on one statement` |

A `// comment` after a directive's arguments is ignored (the fixtures
annotate directive lines that way). Valid directives are recorded on
the translator (`translator.directives`) and change nothing yet: each
takes effect in its own task (T5-T16). Fixture:
`testdata/translate/fail/directives_bad.go` (25 errors, valid
directives alongside; builds with Go).

### Mode pins: //gbc:param and //gbc:recv (T5, 2026-12-03)

A pinned parameter or receiver starts mode inference at its pin and
never moves: neither its uses nor interface-method unification widen
it, and the pin is applied again after the fixed point. So a body edit
cannot change an exported signature that importers compiled against.
Modes: `own`, `ref`, `mut` for maps, pointers, strings, interfaces and
structs; `view`, `mutview` (or `own`) for slices; `recv ref|mut` for a
pointer receiver.

```go
// Total only reads xs today; the pin keeps room to write later.
//
//gbc:param xs=mutview
func Total(xs []int) int   // lowers to func Total(xs mutview[int]) int
```

A pin the body contradicts is kept, and GBC's checker reports the use
at its Go line (`testdata/translate/fail/pins_mutated.go`):

```go
//gbc:param m=ref
func Set(m map[string]int, k string) {
	m[k] = 1 // cannot insert into map *m, which is behind a shared reference
}
```

Pins the parameter cannot take are errors at the directive
(`testdata/translate/fail/pins_bad.go`): a Copy type passed by value
(`n (int) is passed by value in GBC; only own applies`), `ref`/`mut` on
a slice, `view`/`mutview` on a non-slice, and any pin on a function
used as a function value (its parameters keep Go's modes, 0029).
Run fixture: `testdata/gosrc/pins` (a pinned package API;
`TestPinnedAPI` checks that its lowered signatures survive body edits
that change the unpinned mode).

### //gbc:clone (T6, 2026-12-03)

`//gbc:clone` on a statement turns on the translator's `-clone` rewrite
(copy where Go shares: a slice, map or struct holding them assigned,
passed to an owning parameter, stored, taken as a range element, or a
sub-slice defined there and appended to later, `part := s[1:3]` then
`part = append(part, v)`, M53 T6) for that statement only. For a compound statement (`for`, `range`, `if`,
`switch`, `select`, a block) the site is the header, not the body. The
copy is acknowledged in the source, so it prints no warning (the
`-clone` flag still warns at each site it rewrites). The program's
output may differ from Go's where a copy is written afterwards: a class
2 difference.

```go
a := []int{1, 2, 3}
//gbc:clone
b := a
b[0] = 9
fmt.Println(a, b) // gbc: [1 2 3] [9 2 3]; go run: [9 2 3] [9 2 3]
```

Fixtures: `testdata/gosrc/clone_sites.go` (assignment, call argument,
append, range header; both outputs documented in the file and checked
by `TestCloneSites`, which also checks that the program is rejected
without the directives) and `testdata/translate/fail/clone_scope.go`
(a loop body is not covered). The diagnostic without the directive still
suggests `-clone`; suggesting the directive is T4.

### //gbc:take (T7, 2026-12-03)

`//gbc:take` on a statement turns a move GBC rejects (out of a field or
element behind a reference, or of a variable used again) into
`take(place)` for that statement only (a compound statement's header):
the value moves and the place is left zero. Inference counts the take
as a write, so a pointer receiver becomes `mut`. A local defined by
the statement (`out := b.items`) is the moved value, never a borrow of
the place (M53 T6). No warning is printed.

```go
func (b *Buf) Flush() []string {
	//gbc:take
	out := b.items // lowers to out := take(b.items); b is mut[Buf]
	b.items = nil
	return out
}
```

Go keeps the old value in the place, so the output is Go's only if the
program writes the place before reading it again, as `Flush` does;
otherwise (`out := b.items; return out` alone) the field reads empty in
GBC and not in Go: a class 2 difference the directive acknowledges.
Fixture: `testdata/gosrc/take_sites.go` (a slice field, a map field and
slice elements; `TestTakeSites` compares with `go run` and checks the
three moves are rejected without the directive).

### //gbc:move (M53 T2, proposal P1, 2026-12-04)

`//gbc:move` on a statement (a compound statement's header) asserts
that the values it assigns, or passes to owned parameters, move as GBC
moves them, where Go copies a string or struct. Without the directive
the translator repairs a move followed by a use with an exact copy
(`clone`). With it the move stands, and the later use is GBC's own
error at the use:

```go
s := "hello"
//gbc:move
t := s
fmt.Println(t, s) // use of moved value: s (moved at line 3, //gbc:move)
```

An argument moves only when the parameter is owned. Inference
borrows a parameter the body only reads, so a move into a call needs
`//gbc:param x=own` on the callee too. A marked move out of a place GBC
cannot move from (a field behind a reference, a slice element, a
package-level variable: `//gbc:move` above `return p.Name`) is GBC's
`cannot move out of` error, not repaired with a copy (fixed in M53 T6).
A marked move out of a parameter inferred borrowed is the translator's
error, never a copy: `//gbc:move cannot move s: it is a borrowed
parameter of f (inferred, not owned); pin it owned with //gbc:param
s=own on f to move it`.
The directive only rejects
programs, and an accepted program behaves as under Go, so `-explain`
does not list it. It is never reported stale, since it asserts the
move whether or not a later use exists. It conflicts with
`//gbc:clone` and `//gbc:take` on the same statement. It lets the fail
fixtures that test moves (91 `use of moved value` expectations, M53
T1) be written in Go.

Fixtures: `testdata/translate/fail/move_sites.go` (a string, a struct,
a slice, and arguments to pinned owned parameters, each used after the
move), `testdata/translate/fail/move_borrowed.go` (moves out of borrowed
parameters) and `testdata/gosrc/move_sites.go` (`TestMoveSites`: moves with
no later use print what go run prints, with no stale warning).

### Split inference (M53 T2, proposal P2, 2026-12-04)

A sub-slice in Go shares its slice. In GBC a local defined by one
(`lo := xs[a:b]`) is a shared view. The translator infers mutable
views and splits without a directive:

* a local defined by a sub-slice and written through (`lo[0] = v`,
  passed where a `mutview` is needed, assigned to a `mutview`, the
  destination of `copy`) becomes `lo := mut(xs[a:b])`; a sub-slice
  written by `copy` or `clear` directly becomes `copy(mut(xs[a:]), src)`,
  `clear(mut(xs[a:b]))` (M53 T6);
* two adjacent halves defined by one statement, at least one of them
  written, become one `split`, the only way GBC lets both be live
  while one is written (0008):

  ```go
  lo, hi := xs[:i], xs[i:]     // lo, hi := split(mut(xs[:]), i)
  a, b := xs[1:3], xs[3:5]     // a, b := split(mut(xs[1:5]), (3) - (1))
  lo, hi := v[:len(v)/2], v[len(v)/2:]
                               // mid := len(v)/2; lo, hi := split(mut(v[:]), mid)
  ```

  `split`'s second argument is evaluated while the slice is mutably
  borrowed, so a midpoint that reads the slice goes into a fresh
  variable first. Bounds must have no side effects (constants,
  variables, arithmetic, `len`/`cap`);
* a slice parameter written through such locals, and narrowed by
  assigning one of them back (`v = rest`, `rest := out; rest = tail`),
  is a `mutview` (`reverse(v mutview[int])`, as in
  `testdata/gbcsyntax/run/lifetimes.go`).

Other pairs remain two mutable borrows of one slice, which GBC
rejects, with advice to write them as adjacent halves:
halves with a gap between them, halves defined in two statements, and
two sub-slices passed as call arguments. The proposal's fallback
directive, `//gbc:split`, was not needed for the fixtures' patterns
and is not provided.

Fixtures: `testdata/gosrc/split_sites.go` (`TestSplitInference`: a
written sub-slice, adjacent halves with variable, constant and
`len`-based bounds, the loops of `reverse` and `fill`, the halves
written from goroutines; output equals go run) and
`testdata/translate/fail/split_bad.go` (the rejected pairs).

### //gbc:shared on a variable (M53 T2, proposal P5, 2026-12-04)

Since M56 the directive also applies to a Copy-typed local captured by
closures (a float, a struct, an array: `arc[mutex[T]]`, locked per
statement that changes it); captured integers and bools are shared as
atomics without it. See 0046-shared-captures.md.

Go maps and slices assigned to several variables share their
elements. On a type, `//gbc:shared` shares `*T` values; on the
declaration of a local map or slice it shares that one value:

```go
//gbc:shared
hits := map[string]int{}
a, b := hits, hits
a["x"]++
fmt.Println(hits["x"]) // 1
```

The value becomes `rc(cell(...))`, and `y := x` (or `var y = x`)
clones the handle, so `y` is shared too. Each statement that uses a
handle borrows it once at run time: a guard is declared before it
(`_a := a.BorrowMut()`, or `Borrow()` when the statement only reads),
the statement uses `(*_a)`, and the guard is released after it. A
`for ... range` holds its guard for the whole loop. Where no statement
can be inserted (a loop condition, a closure), the guard is a
temporary of the expression; a statement there that writes the handle
and uses it twice is an error.

A statement that writes the value while another statement borrows it
panics ("cell already borrowed"; for example, writing the map inside a
`range` over one of its copies), where Go reads and writes. This is a
class 2 difference, and `-explain` lists the directive.

The handles stay in their function. A shared variable is used by
index, slice, range or as a call argument (a borrow). Any other use is
an error: assigning, returning or storing it, or taking its address,
since a GBC copy would not share Go's value. Reassigning it
(`x = other`, `x = append(x, v)`) is an error too, because in Go that
rebinds only `x`. The directive applies to one variable with a value,
of map or slice type. A pointer is shared through its type, and the
error says so. It takes no `sync` argument.

Fixtures: `testdata/gosrc/shared_vars.go` (`TestSharedVars`: map and
slice, output equal to go run) and
`testdata/translate/fail/shared_vars_bad.go` (returned, reassigned,
stored, address taken, appended, misplaced).

### Several sources: //gbc:result borrows(x, y) (M53 T2, proposal P4, 2026-12-04)

`//gbc:result borrows(a, b)` lists several parameters (or the
receiver) that pointer and slice results may borrow. Each return must
be data of one of them; one that is not is an error naming the list
(`&c[0] is not data of a or b`). A function names one lifetime on all
the sources, so the result keeps each of them borrowed:

```go
//gbc:result borrows(a, b)
func fuller(a, b *Shelf) *Shelf { ... }
// func fuller[c lifetime](a mut[Shelf, c], b mut[Shelf, c]) mut[Shelf, c]
```

A method's result stays elided (it borrows the receiver and every
other reference argument), as with one source. Without the directive
inference moves pointer arguments into such a function, since Go's
pointers alias. A name listed twice, or an empty list, is an error.

Fixtures: `testdata/gosrc/result_borrows_multi.go`
(`TestResultBorrowsMulti`: pointer and slice sources, the lowered
signatures, output equal to go run, rejected without the directives)
and `testdata/translate/fail/result_borrows_bad.go` (a return of an
unlisted parameter).

### //gbc:drop (M53 T2, proposal P3, 2026-12-04)

A method named `Drop` is GBC's destructor (0001): it runs when the
value is destroyed, at the end of its scope, on an early return, or
while a panic unwinds. Go never calls it. Until M53 a Go method named
`Drop` silently became the destructor, a class 2 difference with no
directive. Now a Go file must say so:

```go
//gbc:drop
func (c *Conn) Drop() { c.release() }
```

Without the directive the method is an error that suggests the
directive or a rename (`gbc translate -w` inserts it). The method
needs a pointer receiver, no arguments and no results; its receiver
is `mut`, whatever the body does. `-explain` lists the directive as a
divergence. A `!gbc` Go twin of a gbc-tagged file is not checked,
since GBC compiles the twin. As before, a `Drop` method cannot be
called explicitly or used as a value, and a type with one cannot be
`//gbc:closer`.

Fixtures: `testdata/gosrc/drop_sites.go` (`TestDropSites`: the drops
at scope end, early return and panic, `drop_sites.out`; go run prints
the same without them) and `testdata/translate/fail/drop_bad.go` (no
directive, a value receiver, an argument);
`directives_bad.go` has the directive on another method.

### Fixtures in Go (M53 T6)

**Harness.** The fixture harness (`internal/driver/fixture_test.go`,
with `sched_test.go`) is an external test package (`driver_test`), so
that it can compile through `gosrc`, which imports the driver. Every
run, release, fail, sched and pkgs fixture is compiled as `gbc
run`/`gbc check` compile it, with one difference: the language is
`gosrc.Detect`'s (the `-lang=auto` detection) without the fallback to
GBC for Go syntax that fails Go's type check, which M53 ends. A fixture
in Go syntax is a Go program: it is lowered, built with debug
information (as `gbc build` builds Go input), and its diagnostics are
at Go lines. A fixture in GBC syntax is compiled as GBC (until T7).
The fixture directives (`// exit:`, `// stderr:`, `// sched:`,
`// tsan:`, `// panic: abort`, `// stack:`, `// args:`, `// stdin:`,
`// env:`, `// ERROR`, goldens, `// gocompat`) are unchanged. Run
and fail fixtures in Go with `//gbc:` directive lines are also built
with `go vet`/`go build` (`TestGoStillBuilds`).

**Go type errors at their positions.** With `-lang=go` (and in the
harness) a package that go/types rejects reports each error at its Go
position with category `type`, in go/types' words, a continuation
line ("other declaration of f") as a note; a syntax error is reported
at its position (`translate.GoTypeError`, `TestGoTypeErrorPositions`).
Before, it was one error without a position. `-lang=auto` still falls
back to GBC.

**GBC-syntax tree (P7).** `testdata/gbcsyntax/{run,fail,pkgs/fail}`
holds the checker's tests of the GBC syntax, the escape-hatch dialect
that M53 keeps. Every file starts with `//go:build gbc` and is compiled
with `-lang=gbc` (`TestGBCSyntaxRunFixtures`,
`TestGBCSyntaxFailFixtures`, `TestGBCSyntaxPkgFailFixtures`; the
harness checks the tag). Moved there in the first wave, from the
fixtures that `Detect` reads as Go:

* fail fixtures that test GBC's own type checker on a rule Go enforces
  itself, so that go/types would report it first for Go input:
  `labels_types`, `named_results_types`, `swap_idiom_types`,
  `recursive_type`, `append_spread_types`, `embed_basic`;
* fail fixtures of GBC library signatures and GBC-only restrictions,
  which have no Go form (Go accepts the programs): `errors_types`
  (`ref[error]` arguments, `errors.As` with a type argument),
  `std_io_types` (borrowed writers, mutating `Write`), `fmt_values`
  (`errors.New`, `fmt.Sscan` and `len` only called directly);
* `run/panic_mapkey`: assigning to a field of a map element, which GBC
  allows (a mutable borrow of the element, panicking on a missing key)
  and Go rejects;
* `pkgs/fail/cycle` and `pkgs/fail/resolve`: the GBC loader's
  import-resolution errors. For Go input the translator's loader
  resolves imports and stops at the first error, without a position;
  Go-input versions of these fixtures need positioned loader errors
  (a later wave).

**Re-baselined fail fixtures (P8).** The 12 fail fixtures in Go
(`append_spread`, `context_moved`, `embed_basic_move`,
`embed_noimport`, `embed_rejected`, `fmt_verbs`, `invalidation`,
`keyed_literals_move`, `labels`, `move_paths`, `use_after_move`,
`wg_func_values`) keep all 48 annotations on the same statements and
with the same message substrings and the same categories. The checker's
errors in Go input are shown as `error[translate]` (as decided above);
the diagnostic keeps the checker's category as its cause
(`diag.Diagnostic.Cause`, from `translate.Diag.Cause`, not printed), and
the fail-fixture harness matches an annotation against the cause when
there is one, so `// ERROR move "use of moved value: s"` still asserts
a move error, as docs/requirements.md asks. Where Go copies a
string, struct, slice header or pointer that GBC moved, the statement
is marked `//gbc:move` (15 sites), and one callee whose argument moves
is marked `//gbc:param r=own`; the errors are then GBC's own ("use of
moved value: s (moved at line 13, //gbc:move)"). No error moved to a
directive line; the annotations' line numbers shift only by the
inserted directive lines.

**Run fixtures.** The 46 run fixtures, 1 sched program and 4 pkgs run
modules that `Detect` reads as Go (the 39 `// gocompat` run fixtures
among them) now compile through the translator, with goldens
unchanged. `pkgs/run/privmutex` was converted: its library used
`mutex[state]` and `ref` receivers; it is now `sync.Mutex
//gbc:guards s`, which lowers to `mutex[counterMuGuarded]` over the
unexported state, so it still tests the header placement it was
written for, and it is `// gocompat`.

**Counts** (unchanged in total): 149 run fixtures (148 in `run`, 1 in
`gbcsyntax/run`), 100 fail fixtures with 756 annotations (91 with 713
in `fail`, 9 with 43 in `gbcsyntax/fail`), 5 sched programs, 18 pkgs
modules (10 run, 4 fail plus 2 in `gbcsyntax/pkgs/fail`, 1 lib, 1
libfail) with 56 annotations. Still in GBC syntax after the first
wave: 102 run, 79 fail, 4 sched, 6 pkgs run, 4 pkgs fail, the lib and
the libfail module.

**Fail fixtures, wave 2b.** None of the 79 fail fixtures still in GBC
syntax stays in `testdata/fail` in GBC syntax. 23 are converted whole
and 17 are split, with the Go part in `testdata/fail` and the rest in
`testdata/gbcsyntax/fail/NAME_gbc.go`. `errors` is also split in two Go
files: `errors_global` holds the translator's own error, which stops
the translation before GBC's checks. 39 move whole to
`gbcsyntax/fail`. Of the 4 pkgs fail modules, `access`, `globaltypes`
and `initcycle` move to `gbcsyntax/pkgs/fail`, and `globalborrow` is
split. The `libfail` module is converted.

Every annotation keeps its statement, the checker's category (its
cause) and its message substring, with four exceptions:
* three become `translate` because the translator rejects the program
  itself: `borrow_box_lit` (2, "cannot be stored in a box") and
  `errors_global` (1, "package-level variable ErrA is modified after
  initialization");
* two `send` messages in `shared_closures` name the Go form's type,
  `map[string]rc[cell[Count]]` instead of `map[string]rc[int]`.

None is in go/types' wording: an error go/types reports first moves to
`gbcsyntax` with its fixture part, since a go/types error stops the
translation. No error moves to a directive line. Lines shift only by
inserted directive lines. Where an error sat on a one-line function or
literal, it is now on the `return` line inside it.

Directives added: 65 `//gbc:move`, 42 `//gbc:param`, 13 `//gbc:drop`,
10 `//gbc:result`, 5 `//gbc:borrows`, 4 `//gbc:shared`, 3
`//gbc:take` and 2 `//gbc:mut`. Five translator bugs were found and
fixed, each with a regression fixture:
* `//gbc:move` is now honoured on a move out of a reference, element
  or global (494ad0f);
* `//gbc:move` is now honoured on a move of a captured variable in a
  closure (82658b1);
* `//gbc:move` now keeps a type parameter `any` (34818bd);
* `f(g())` with borrowed parameters no longer hoists the whole call
  into one temporary (df1688c);
* `*p` passed to an inferred view parameter is now written `(*p)[:]`
  (3b20305).

A sixth fix (9fa49b4) turns a crash on a `//gbc:borrows` struct
embedded in another into the translator's error.

What stays in GBC syntax, and why:
* GBC's type checker on GBC syntax: the `*_types` fixtures,
  `unsupported`, `types` and `multi_value_args`.
* Rules Go enforces itself: `keyed_literals_gbc`, `rangefunc_gbc`,
  `generics_constraints`, `generic_func_infer` and pkgs
  `access`/`initcycle`.
* GBC-only constructs with no directive: `rwmutex` (`lockchecked`,
  `sync`, `sync_types`); `mutex` values and `LockChecked`; `cell`
  without `rc` and explicit guards; `cloneable`; `errors.As[T]`;
  `&"lit"`.
* Constructs Go input cannot state:
  * reference or view variables declared without a value and never
    assigned a borrow (one assigned borrows has a Go form since M60,
    0047: its cases moved to `fail/declrefs`, `adversarial`,
    `lifetimes`, `views`);
  * (consuming value receivers: Go form since M57, `//gbc:recv own`);
  * owning method values and owning closures (`&func`) that do not
    escape (escaping ones are inferred, M57);
  * a result borrowing variadic arguments;
  * references returned by closures, interface methods or `func`
    types;
  * `//gbc:borrows` and `//gbc:result` on generic types and functions
    (since M59, 0045: lifetimes after the type parameters);
  * a borrowing struct inside another struct, or declared without a
    value;
  * a `*T` result borrowing nothing, which is an owning pointer in Go
    input;
  * borrows of struct-valued map entries and `range mut(m)` (pointer
    and slice entries: `//gbc:result borrows(m)` since M59, 0045);
  * a mutable type-switch binding;
  * a type parameter that must stay `any` without a move;
  * `fmt` function values;
  * (two independent lifetimes: Go form since M55, `//gbc:borrows k v`).
* Writes to package-level variables, which Go input lowers (an atomic)
  or the translator rejects itself: `globalborrow`'s read-only rules.

Counts: 118 fail files with 756 annotations. `testdata/fail` has 53
files: the 12 of wave 1, the 40 converted or split here, and
`errors_global`. `gbcsyntax/fail` has 65: 9 from wave 1, 39 moved here
and 17 `_gbc` parts. 258 annotations are in Go, 498 in GBC syntax. The
pkgs annotations are 56 as before: 4 in Go (`globalborrow` 2, `libfail`
2), 52 in GBC syntax.

**Run fixtures, wave 2a.** Of the 102 run fixtures in GBC syntax, 72
are Go now, with the 4 sched programs, 4 of the 6 pkgs run modules
(`embedpromote`, `exitlive`, `initpanic`, `sentinels`) and the library
`pkgs/lib/shapes` (its exported modes pinned with `//gbc:recv` and
`//gbc:param`). Goldens are unchanged; 40 of them are `// gocompat`
(79 run fixtures and 7 pkgs run programs in all). The ownership events
each tests (drops and their order, moves into callees, borrows ending,
clones, takes, leaks, unwinding) were compared with the original in the
lowered GBC. Directives used: `//gbc:drop` (every destructor),
`//gbc:param x=own` where a callee consumed a value its body only reads
(`drop`, `moves`, `panic_unrecovered`), `//gbc:take`, `//gbc:clone`,
`//gbc:result borrows`, `//gbc:borrows`, `//gbc:shared`, `//gbc:weak`,
a `//gbc:shared` map, and `sync.Mutex`/`sync.RWMutex` with
`//gbc:guards` for the `mutex[T]` globals and fields (`sync_rwstress`
included: guards on an `RWMutex` lower to `rwmutex[...]`). Small
restructurings keep the tested behaviour (owning closures returned from
a helper, borrowing structs built by a constructor, goroutines
capturing their channels, helpers for a relock or a narrowed slice);
each is listed in its commit.

Moved unchanged to `testdata/gbcsyntax/run` (29), because no directive
or inference expresses what they test: the `*_gbc` twins of the dialect
(`fmt_gosyntax_gbc`, `fmt_types_gbc`, `generics_constraints_gbc`,
`local_types_gbc`); function types with borrowed parameters or results
(`closure_param_refs`, `closures`, `recursive_closures`, `generics_own`,
`rangefunc_owned`, `shared_closures`, `fmt_values`); GBC rules and
library APIs with no Go form (`const_borrow`, `interfaces`,
`method_values`, `lifetimes`, `maps_own`, `generic_func_infer_own`,
`clone_iface`, `embed_own`, `error_as`, `std_bufio`); borrows on
generics (`generics_borrow`, `generic_method_values`); guards held
across statements (`shared_panic`, `mutex_lockchecked`, `sync_mutex`,
`shared_arc`); a value receiver consumed by its method, which no
directive pinned `own` before M57 (`cleanup_paths`, now Go with
`//gbc:recv own`; `conc_scoped`, now Go with `go c.Report(done)` and
`go f(done)` inferred owning). Still in GBC
syntax where they were: `run/multi_value_args_drop` and
`pkgs/run/globals` (translator gaps: `f(g())` with two borrowed
results, a pointer into a package-level variable returned), and
`pkgs/run/ownership` (a method result borrowing the struct's lifetime,
not the receiver; no harness for GBC-syntax package programs yet).

Translator fixes made for the wave, each with a regression fixture:
`//gbc:result borrows` through a pointer to a slice (`&(*xs)[i]`); a Go
`*os.File`, `*exec.Cmd`, `*time.Timer` stays a box; `embed`,
`os/exec`, `os/signal` and `syscall` calls get GBC's parameter modes;
sub-slices written by `copy` and `clear`; `//gbc:clone` of a sub-slice
appended to later; `//gbc:take` of a field into a local. Gaps left are
in docs/limitations.md. Counts are unchanged: 149 run fixtures (119 in
`run`, 30 in `gbcsyntax/run`), 5 sched programs, 10 pkgs run modules, 1
lib.

### Untagged GBC syntax is deprecated (M53 T7, step 1, 2026-12-04)

A file of the root package that uses GBC syntax outside a `//go:build
gbc` file still compiles (as GBC), with one warning per file at its
first GBC-only construct (`translate.GBCSyntaxUses`: a name GBC
predeclares and Go does not, or `&` of a function or basic literal, as
detection reads them):

```
$ gbc run prog.go
prog.go:5:13: warning[gbc-syntax]: GBC syntax (ref) outside a //go:build gbc file is deprecated: write the file in Go with //gbc: directives (docs/directives.md), or tag it //go:build gbc beside a //go:build !gbc Go twin; -gbc-syntax silences this warning
```

It applies to `gbc check`, `build`, `run`, `emit-c` and `ir`, with
`-lang=auto` and `-lang=gbc` alike; `-gbc-syntax` silences it (the
benchmark scripts pass it, their programs are hand-written GBC). A file
whose build constraint needs the `gbc` tag gets no warning, nor does a
package detected as Go (its gbc-tagged twins included), nor GBC input
written in plain Go syntax. Only the root package's files are checked:
a GBC-syntax package it imports is compiled without a warning (it gets
one when it is itself built or checked). The standard library is GBC
compiled by the driver and is not affected. Test: `TestGBCSyntaxWarning`
(internal/gosrc): the warning at the first construct of each file, with
and without `-lang=gbc`, silenced, and none for a gbc-tagged file or Go
input with a gbc-tagged twin.

Step 2, the error. With `-strict` (which already makes stale
directives errors) the warning is an error instead, category
`gbc-syntax`, and the build fails:

```
$ gbc check -strict prog.go
prog.go:5:13: error[gbc-syntax]: GBC syntax (ref) outside a //go:build gbc file is rejected by -strict: write the file in Go with //gbc: directives (docs/directives.md), or tag it //go:build gbc beside a //go:build !gbc Go twin; -gbc-syntax allows it
```

`-gbc-syntax` still allows it. Making the error the default (without
`-strict`) is the human's call (T7's description: a later task or
milestone); until then it is opt-in. Test: `TestGBCSyntaxStrict`.

### //gbc:shared (T8, 2026-12-03)

`//gbc:shared` on a type makes every `*T` an `rc[cell[T]]` handle, as
the `-rc` flag does, but for the marked type only, from the start, and
without the `-rc` warning. `&T{...}` and `new(T)` make a handle, copies
clone it, and each statement borrows the value at run time:
`p.Borrow()` to read, `p.BorrowMut()` to write (rc.go). A method with a
`*T` receiver gets an inferred `ref[T]` or `mut[T]` receiver like any
other pointer receiver, and is called through the matching guard
(`cfg.BorrowMut().Hit()`); this also fixes methods under `-rc`, which
were rejected before ("invalid receiver type rc[cell[T]]").

Behaviour difference (class 2): a statement that holds an exclusive
borrow while code it calls reads the same value through another handle
panics with `cell already mutably borrowed`, where Go just reads. Go
input is built with `-g` and `#line`, so the panic's first program
frame is the Go line of the conflicting access.

Not supported (errors): `//gbc:shared` on an interface, and comparing handles with `==` (GBC has no pointer
identity). A method that keeps its receiver as a handle became possible
with T10 (below).

Fixtures: `testdata/gosrc/shared_config.go` (0040's example with a
mutating and a reading method; `TestSharedConfig`: same output as `go
run`, rejected without the directive), `testdata/gosrc/lines/shared`
(`TestSharedBorrowPanic`: the panic and its Go line in gdb),
`testdata/translate/fail/shared_bad.go`.
### //gbc:weak and methods that keep their receiver (T10, 2026-12-03)

`//gbc:weak` on a field of type `*T` makes it `weak[cell[T]]`, and makes
`T` shared (`rc[cell[T]]`, as `//gbc:shared` does) if it is not marked
already: a weak pointer needs strong `rc` owners. A read upgrades the
field (`_weak_T(&n.parent)`: a new strong handle, or nil once no strong
handle is left); a write stores `weak(p)`, and `nil` stores the zero
weak handle; a loop step `p = p.parent` upgrades too. Its address cannot
be taken.

```go
type Node struct {
	name     string
	children []*Node // rc[cell[Node]]: the strong edges
	//gbc:weak
	parent *Node // weak[cell[Node]]: no cycle, nothing leaks
}
```

Behaviour difference (class 2): an object referenced only through weak
fields is destroyed, and reading the field then gives nil where Go's
pointer kept the object alive. Back pointers of trees and lists always
have a strong owner elsewhere, so the usual programs print the same.

**Amendment (2026-12-06, the human's decision): weak targets held by a
local live to the end of its scope.** Before it, a local was a strong
owner only until its last use: a call there received its handle
(`docs := root.Add("docs")` with no later use of `root` was
`Node_Add(root, ...)`, a move) and destroyed the object when it
returned, so a tree built from a root the function never used again lost
its root (`path(post)` printed `post.md`, where Go prints
`home/docs/post.md`). Now, for a type that is the target of a
`//gbc:weak` field, a local or parameter keeps its strong handle until
the end of its scope: a call that takes the handle (a handle method's
receiver, an owned `*T` parameter of a function of the program) gets
`clone(x)` instead of the moved handle; calls that only borrow the value
are unchanged. The object then lives as long as the local's scope, as an
`Rc` local does in Rust, and the tree prints what Go prints. Drop order
changes for these types only: the object is destroyed at the end of the
scope (or later, if other strong pointers hold it), no longer when the
call at the last use returns. Assignments and stores (`x.f = root`,
`append(s, root)`) still move at the last use: the new owner keeps the
object alive. The remaining difference: once the scope has ended, an
object reachable only through weak fields is destroyed (a function that
builds a tree and returns only a leaf: the leaf's `parent` reads nil).
Fixtures: `testdata/run/weak_tree_local_root.go` (gocompat, the blog
tree), `testdata/run/weak_tree_scope_end.go` (Drop order: freed at the
end of the scope, and the returned leaf's parent then nil); the `last
handle` part of `testdata/run/shared.go` changed accordingly (r1 is
destroyed when the function returns, after `alive true`).

Building such structures needs methods that store their receiver
(`kid.parent = n` in `func (n *Node) Add`). A method of a shared type
whose receiver is used as a handle (stored, returned, passed as `*T`,
compared with nil) becomes a function taking the handle, `Node_Add(n
rc[cell[Node]], ...)`, and its calls `x.Add(...)` become `Node_Add(x,
...)`; other methods keep the borrowed `ref[T]`/`mut[T]` receiver (T8).
Such a method cannot be a method value or satisfy an interface. Also
for shared types: a non-Copy field read through `Borrow()` and moved
(appended, assigned, returned) is cloned exactly at the read.

Fixtures: `testdata/gosrc/weak_links.go` (a tree with parent pointers
and a doubly linked list; `TestWeakLinks`: same output as `go run` with
`-leakcheck`, and the strong-pointer version leaks),
`testdata/translate/fail/weak_bad.go`.

### //gbc:shared sync (T9, 2026-12-03)

`//gbc:shared sync` on a type makes `*T` an `arc[mutex[T]]` handle (atomic
counts; Send and Sync when `T` is Send), for values that reach
goroutines. Every statement that accesses the value takes one guard per
handle for the whole statement, `_r := p.LockChecked(); stmt;
_r.Unlock()` (or inline `p.LockChecked().f` where it cannot be
hoisted; a statement with two inline accesses to one handle is an error
asking to split it). Methods are called through the guard
(`cfg.LockChecked().Run()`), and the T10 rule for methods that keep
their receiver applies too.

Decided in the 2026-12-03 reviews: re-entrant locking, a statement
holding the lock that reaches a value of the same type again on the
same goroutine, is a compile error at the Go line (`c is locked for this
statement (Counter is //gbc:shared sync) and this code may lock a
Counter again (deadlock)`), with `LockChecked`'s run-time panic
(`mutex already locked by this goroutine`, option B) as the backstop
for what the check cannot see. The check goes by type, not by value
(`c.Merge(other)` is rejected although `other` may be a different
Counter): a call made in the statement is followed through direct
calls and methods, closures written in the statement, function values
(every function and closure of that signature), interface methods
(every method of that name and signature) and calls into other packages
that receive a value with a locking method or a function value; `go`
and `defer` statements are not checked. Read what is needed from the
value in an earlier statement. `LockChecked` is a GBC `mutex[T]` method
(0012; its design proposal is a pending plan change request); the plain
`Lock` is unchanged apart from clearing the owner on unlock (mutexcount
benchmark: no measurable change, 0.23 s vs 0.27 s median of seven).

Go programs this fits share a value without their own lock: they read
it from goroutines and write it before they start or after they finish
(race-free in Go); GBC additionally makes each statement's access
atomic. A value that is both `//gbc:shared sync` and guarded by a
`sync.Mutex` is an error (it would be locked twice). No weak handles
(GBC has no `weak` for `arc`). Reads take the mutex too (no `rwmutex`:
a read-then-write upgrade would deadlock the same way).

Fixtures: `testdata/gosrc/shared_sync.go` (`TestSharedSync`: `go run`'s
output on both goroutine runtimes, with the leak check and under
ThreadSanitizer), `testdata/translate/fail/shared_sync_relock.go` (the
compile-time check), `testdata/gbcsyntax/run/mutex_lockchecked.go` (the backstop), `testdata/gbcsyntax/fail/lockchecked.go`,
`testdata/gbcsyntax/fail/lockchecked_borrow.go`,
`testdata/translate/fail/shared_sync_mutex.go`, `shared_bad.go`.

### //gbc:guards (T11, 2026-12-03)

`mu sync.Mutex //gbc:guards f g` names the fields `mu` protects instead
of inferring them from what its lock regions write. They move into
`mu mutex[SMuGuarded]` (`S` the struct, `Mu` the mutex: one struct per
mutex, so a struct can have several mutexes guarding different
fields), struct literals setting them become
`mu: mutex(SMuGuarded{f: ...})`, and accesses inside a `Lock` region of
`mu` on the same value go through its guard. A field named by one
`//gbc:guards` is not inferred for another mutex of the struct.

Decided in the 2026-12-03 review: an access to a guarded field outside
a lock region of its mutex on the same value is an error (`s.hits is
guarded by mu (//gbc:guards); lock s.mu first`), where an inferred
mutex locks implicitly for that statement. This included Go's
"fooLocked" helpers that rely on the caller holding the lock (since
M60 marked `//gbc:locked mu`, 0047 decision 5), and reads
that Go makes race-free some other way (after `wg.Wait()`, before the
goroutines start): lock around them, or set the fields in the struct
literal. Locking is the plain `Lock`: a re-lock deadlocks, as in Go.
Errors: a field named by two mutexes, a mutex named as guarded data.
A `//gbc:guards` mutex that no code locks still owns its fields: a
program that never touches them (or sets them only in struct literals)
compiles, and any other access is the unlocked-access error.

Fixtures: `testdata/gosrc/guards.go` (`TestGuards`: two mutexes,
`go run`'s output on both runtimes, with the leak check and under
ThreadSanitizer), `testdata/translate/guards_unlocked.go` (mutexes never
locked), `testdata/translate/fail/guards_bad.go`.

### //gbc:result borrows(x) (T13, 2026-12-03)

`//gbc:result borrows(x)` on a function or method declares that its
pointer and slice results borrow parameter or receiver `x` (a pointer or
slice). It is planned like 0025 decision 3 with `x` as the one source,
and also applies to methods, which 0025 never infers: an accessor
`func (inv *Inventory) At(i int) *Item { return &inv.items[i] }` becomes
`func (inv mut[Inventory]) At(i int) mut[Item]` (`ref[Item]` when no
caller writes through it, `view[T]` for a sub-slice). Returns may also
reach into a field of `x` (`inv.items[i]`), or through a pointer to a
slice (`&(*xs)[i]`, also kept in a local first; M53 T6), which inference
does not follow. A function gets a named lifetime on `x` at once
(`func nth[a lifetime](xs mutview[Item, a], label ref[string]) mut[Item, a]`:
`label` is not borrowed); where the body already shows the source, as in
`nth`, inference gives the same signature and the directive is stale
(T3), so the fixture's `nth` has none. A method's result stays elided, since GBC
methods cannot name lifetimes (0008), so it borrows the receiver and
every other reference argument.

Errors, at the Go line: a return that is `nil` (GBC references are
never nil; return an index and a bool), a return that is not data of
`x`, `x` not a pointer or slice (a value receiver), `x` also stored or
reassigned in the function, a bare return of named results, a generic
function. Not followed: a function returning another accessor's result
(`return a.At(0)`), which is still rejected.

Fixtures: `testdata/gosrc/result_borrows.go` (`TestResultBorrows`:
`go run`'s output, the four signatures, and the rejection without the
directives), `testdata/translate/fail/result_borrows_bad.go`.

### //gbc:borrows (T14, 2026-12-03)

`//gbc:borrows` on a struct type fixes what 0025 infers: the struct is a
borrowing struct `S[a lifetime]`, and it is an error (at the directive)
if no slice or pointer field ever stores borrowed data. Since M70 T5 an
interface field of a `//gbc:borrows` struct is a borrowing field too:
a constructor storing its interface parameter (`csv.NewReader(r
io.Reader)`) makes the field `ref[io.Reader, a]` and the parameter
`ref[io.Reader, a]`, as GBC's `bufio` writes by hand (without the
directive, interface fields stay owned). Every rejection
of 0025 decision 5 still applies, with one exception the directive
adds: constructors. A function returning `S` or `*S` whose every
return is an `S` literal (`return &Tokenizer{src: src}`) becomes
`func NewTokenizer[a lifetime](src view[byte, a]) Tokenizer[a]`,
returning the struct by value; the parameters it stores into borrowing
fields take the lifetime. In Go the caller holds a pointer and in GBC a
value, so the result must be kept in one variable, `v := New(...)`,
used only as `v.f` and `v.M(...)` (or used directly, `New(...).M()`):
a copy or passing it on is an error, since GBC would copy the state Go
shares. A slice result of a method cannot be `nil` (0025 decision 5):
return an empty sub-slice. On generic types since M59 (0045): the
lifetimes follow the type parameters, and a generic constructor
returns the declared instance (`func NewIter[T any, a lifetime](s
view[T, a]) Iter[T, a]`).

Fixtures: `testdata/gosrc/borrows_struct.go` (`TestBorrowsStruct`: a
tokenizer over a sub-slice of its input with a constructor, `go run`'s
output and the signatures), `testdata/translate/fail/borrows_bad.go`.

### //gbc:closer (T15, 2026-12-03)

`//gbc:closer` on a `Close` method (Q3) makes `Close` the type's
destructor. The struct gets a hidden `closed_ bool` field, `Close`
starts with `if r.closed_ { return nil }; r.closed_ = true` (so a second
call does nothing and returns nil), and a generated
`func (r mut[T]) Drop() { if !r.closed_ { r.Close() } }` closes a value
the program did not close: at the end of its scope, on an early
return, and while a panic unwinds (Drop runs exactly once, 0001). A
program that forgets `Close` prints what the correct Go program prints.

`defer x.Close()` holds `x` mutably borrowed until the function returns
(Close writes the flag), so later uses of `x` would be rejected. When
`x` is a local of the function body (not a parameter, never
reassigned) and the defer is the function's first, the translator
replaces it with a comment: Drop closes `x` at the function's end, where
Go's deferred call would, panics included. Other deferred closes are
left as they are.

Rules (errors at the directive): `Close` has a named pointer receiver,
takes no arguments and returns nothing or an `error`; the type is a
non-generic struct of the package with no method or field named `Drop`.
Literals of the type must use field names (the hidden field).

Fixtures: `testdata/gosrc/closer` with its correct twin
`closer_correct.go` (`TestCloser`: called explicitly, via `defer`, not
at all, twice, early return and panic; GBC's output equals the twin's
under `go run`, and ASan/UBSan is clean), `testdata/translate/fail/closer_bad.go`.

### Twin pairs (T17, 2026-12-03)

M47 T5 checks `gbc`-tagged GBC files together with the lowered Go files
of their package, in any package of a module (imported packages
included). A pair is written as follows: the `!gbc` file holds the Go
version, the `gbc` file the GBC version of the same functions; types and
everything else stay in shared files. The GBC twin must declare exactly
the signature the Go twin lowers to (decision 2026-12-02: the translator
does not read GBC signatures), so where the GBC version needs other
types, a directive on the Go twin sets them: `//gbc:result borrows(r)`
on `func (r *Ring) Window() ([]int, []int)` lowers it to
`(r ref[Ring]) Window() (view[int], view[int])`, which the GBC twin then
declares. Typical uses: Go code built on what GBC rejects (`reflect`,
`unsafe`), and code needing GBC types the directives do not produce.
`gbc vet` (T18) checks the exported API of each pair.

### gbc vet (T18, 2026-12-03)

`gbc vet dir` (or `dir/...` for every package below it, skipping
`testdata`, `vendor` and hidden directories) compares, per package
directory, the files only gbc selects (`//go:build gbc`) with the files
only the go command selects (`//go:build !gbc`). They must declare the
same exported functions, methods (of exported types), types, variables
and constants, with equal signatures once modes are erased: `ref[T]`,
`mut[T]` and `*T` are `T`, `view[T]` and `mutview[T]` are `[]T`, and
lifetime arguments and parameters are dropped. Each difference is an
`error[vet]` at the declaration (`func Max has no gbc twin`, `func
Spread has no Go twin`, `func Mean differs from its Go twin at
stats_go.go:13 with modes erased: func([]float64) (float64) here,
func([]float64) (float64, bool) there`), and the exit status is 1.
Unexported declarations are not compared (the twin check at lowering,
M47 T5, already compares every function both declare).

Fixtures: `internal/gbcvet` `TestVetPairs` (the `mixed` and `twinlib`
pairs match; `testdata/gbcvet/missing` reports a function missing on
each side and a different signature).

Fixtures: `testdata/gosrc/twinlib` (`TestTwinLibrary`: a module whose
`ring` package has two pairs, `Window` with the directive and `Same`
whose Go twin uses `reflect`; `gbc run` prints what `go run` prints),
`testdata/gosrc/mixed`, `testdata/gosrc/fail/twinmodes` (M47 T5).

### //gbc:mut on interface methods (T12, 2026-12-03)

An interface method is mutating (`Add(mut, ...)` in GBC, so every
implementation may take `mut[T]`) when it is marked `//gbc:mut`, or
when an implementation in the interface's own package mutates its
receiver: inside one package the inference stays, since that package
is where the mark would go. An implementation in another package
cannot make it mutating; a mutating one is an error at the
implementation's Go line naming the interface method, so a package's
interfaces never change with its importers:

```go
// store/store.go
type Store interface {
	//gbc:mut
	Add(name string, n int)   // lowers to Add(mut, name ref[string], n int)
	Total() int
}

// counter/counter.go: without the mark,
func (c *Counter) Add(name string, n int) { c.total += n }
// (*Counter).Add mutates its receiver, but Store.Add (store/store.go:7)
// is read-only; add //gbc:mut above it
```

The interface position is relative to the module root. Methods
declared outside the program's packages (an embedded `io.Writer`) keep
the previous inference. Implementations are matched structurally, as
in the unification of parameter modes: a type of another package
whose methods match an unmarked interface is reported even if it is
never converted to it (docs/limitations.md). The 0031 module fixture
`testdata/translate/mod/ifacemut` now carries the mark (its lowered
output is unchanged). Run fixture: `testdata/gosrc/ifacemut`
(`TestIfaceMutDirective` also removes the mark and checks the error).
### //gbc:unsupported (T16, 2026-12-03)

`//gbc:unsupported "why"` on a function or method: GBC does not compile
its body. After Go's type check the body is dropped, so no translator
pass sees it and it produces no translator or checker error; the
lowered function keeps its signature with the body
`panic("F is //gbc:unsupported: why")`, and imports only that body used
are dropped from the lowered file (`reflect`). An unused unsupported
function does not block the build.

```go
// Dump prints any value's fields.
//
//gbc:unsupported "uses reflect"
func Dump(v any) string { ... reflect.ValueOf(v) ... }
// lowers to func Dump(v ref[any]) string { panic("config.Dump is //gbc:unsupported: uses reflect") }
```

Every **use in reachable code** is an error at the use's Go position,
naming the reason and the call chain:

* reachable: from `main`, every `init` function and every package-level
  variable initializer (all packages); for a library build (no package
  `main`), the root package's exported functions and exported methods of
  exported types take `main`'s place. A function is reached by a call or
  any other reference to it (function value, method value, method
  expression); converting a value to an interface reaches every method
  of its method set (Go's linker does the same). An unsupported
  function's own body reaches nothing;
* a use is a call, a function or method value, or the conversion to an
  interface of a value whose method set contains an unsupported method.
  Any interface counts, not only those naming the method: a type
  assertion, or `fmt` calling `String`, can reach any method of the
  dynamic type. This is the safe rule; a narrower one would need the
  program's dynamic calls.

| use | message |
|---|---|
| call | `call of config.Dump, which is //gbc:unsupported: "uses reflect" (main → load → config.Dump)` |
| value | `kind is used as a function value, but it is //gbc:unsupported: "uses reflect" (main → kind)` |
| conversion | `*Doc is converted to an interface, but its method Dump is //gbc:unsupported: "uses reflect" (main)` |
| on `main` or `init` | `//gbc:unsupported "why": init always runs, so it cannot be unsupported` (at the directive) |

The chain starts at the root (`main`, `init`, `var k`, or the exported
library function) and follows the first path found breadth-first;
functions outside the root package are qualified with their package
name, methods as `T.M`. Each reachable use is reported once. Uses are
found where the translator already finds interface conversions
(assignments, declarations, returns, sends, composite literals,
arguments, explicit conversions); a conversion in another context is
not reported and calls the stub, which panics with the reason.

Fixtures: `testdata/gosrc/unsupported` (a dependency-shaped package
whose `reflect` and pointer-identity functions and a `reflect` method
are unsupported and unreached, plus an unreachable caller of them;
`TestUnsupportedUnused` checks it prints what `go run .` prints, that
the module is rejected without the directives, and the error for a call
from `main`); `testdata/translate/fail/unsupported_reachable.go` (a
call through a chain, from a variable initializer, a function value, an
interface conversion, the directive on `init`).

### gbc build -explain lists divergences (T25, 2026-12-04)

With `-explain`, `gbc build`, `run` and `check` print a note for every
directive that makes the program behave differently from Go (class 2),
at the directive, in file and source order, after the translator's
warnings:

```
shared_config.go:11:1: note[divergence]: //gbc:shared: pointers are counted with run-time borrow checks (rc[cell[T]]): a conflicting borrow panics, where Go reads or writes
```

The class-2 directives are `//gbc:clone` (a copy where Go shares; on a
field or a type, one note per marked field: `Line.Token owns a copy of
each slice stored into it (3 stores), where Go shares the array`, M97),
`//gbc:take` (the place is left zero), `//gbc:shared` (`cell` borrow
panics), `//gbc:shared sync` (relocking panics) and `//gbc:weak` (the
field reads nil once the other owners are gone). Other directives
(pins, `result`, `borrows`, `guards`, `mut`, `closer`, `unsupported`)
only choose among forms GBC's checker verifies, so they change no
behaviour and are not listed. A program without class-2 directives
lists nothing. The list (`translate.Result.Divergences`,
`gosrc.Result.Divergences`) is kept by the lowering cache.
Test: `TestExplainDivergences` (`testdata/gosrc/divergences.golden`,
fresh and cached lowering).

### gbc translate -pin (T21, 2026-12-04)

`gbc translate -pin PATH` does what `-w` does, and also pins the
inferred modes of exported API: every exported function, and every
exported method of an exported type, outside package `main`. Receivers
get `//gbc:recv ref|mut` (pointer receivers). Parameters whose type
takes a pin (T5's rules: not passed by value, `view`/`mutview`/`own` for
slices, `own`/`ref`/`mut` otherwise) get one `//gbc:param a=M b=M` line
per function. Parameters and receivers already pinned are left alone. A
function used as a function value gets no parameter pins, since its
parameters keep Go's modes. Pins of exported API are never stale (T3).

```go
// Push takes ownership of s.
//
//gbc:recv mut
//gbc:param s=ref
func (st *Stack) Push(s string) { st.items = append(st.items, s) }
```

Fixture: `testdata/translate/write/pinlib` (`TestTranslatePin`). Six
exported declarations are pinned; the unexported `helper` and the
by-value `n` are not. The result is gofmt-stable and translates with no
stale warning, and a second run changes nothing.

### gbc translate -w (T20, 2026-12-04)

`gbc translate -w PATH` inserts the directives the report lists into the
Go files, then prints the report for the edited package. Every
suggestion carries its directive as data (`Diag.Fix`: file, line,
directive), so `-w` does not parse message text. It loops in memory:
translate, put each suggested directive above its line, translate again
with the edited files, until nothing new is suggested (at most 9
rounds). One fix can expose the next, such as an accessor's
`//gbc:result` after its type's `//gbc:shared`. Only then are the files
written.

Guarantees:
* **Only directive lines change.** Each directive goes on its own line
  above the target, indented like it. One already in the directive
  block directly above is not added again. Above a top-level
  declaration whose doc comment ends on the line before, a `//` line
  separates them, as gofmt formats it, so a gofmt-formatted file stays
  formatted.
* **Idempotent.** A second run finds nothing to add.
* **Still Go.** Directives are comments, so `go build` accepts the
  files unchanged in meaning.

A placeholder suggestion (`//gbc:guards FIELD...`) is never inserted:
the fields are the programmer's to name. Stale directives are reported,
not removed.

Test: `TestTranslateWriteIdempotent` runs `-w` on copies of the
suggestion fixtures and of `testdata/translate/write/docs`, a module
with doc comments where `main.go`'s errors need directives in
`node.go`. It checks that only `//gbc:` and `//` lines are added, that
the files are gofmt-stable, that the package then translates, that a
second run changes nothing, and that `go build` passes.

### gbc translate reports (T19, 2026-12-04)

`gbc translate PATH` now prints a report instead of GBC source. It exits
with status 0 when the package translates and 1 otherwise. The report
has these sections, each omitted when empty:

```
directives needed (1):
  shared.go:9: //gbc:shared
	for shared.go:17: n is used after it was moved (at line 15); Go pointers alias, ...

stale directives (N):       the T3 warnings
cannot translate (N):       errors no directive fixes
warnings (N):               -clone and -rc reports

GBC decisions:
  shared.go:9: type Node struct { val int }
  basics.go:13: func (s mut[Stack]) Push(v int)

1 directive(s) needed, 0 other error(s)
```

"directives needed" lists each diagnostic that carries a T4 suggestion,
at the line the directive goes above, followed by the diagnostic it
resolves. "GBC decisions" gives the GBC form of every top-level function
and type of the translation, at the Go line it came from: inferred
parameter and receiver modes, lifetimes, `rc[cell[T]]` fields. File
names are relative to the working directory. `-emit-gbc` (or `-o DIR`)
keeps the old output (T22): `TestEmitGBCGoldens` (`cmd/gbc`) runs the
built command on every translate input, with the flags its `// flags:`
line names, and compares the output with its `.gbc.golden`.

Goldens: `testdata/translate/*.report.golden` and
`testdata/translate/suggest/*.report.golden` (`TestTranslateReport`).
All 36 translate inputs report "ok", and the six suggestion fixtures
list their directives. The `.gbc.golden` translations stay as the
`-emit-gbc` goldens.

### Directive suggestions in diagnostics (T4, 2026-12-03)

A "cannot translate" diagnostic that a directive resolves ends with the
directive and the line to put it above: `add //gbc:NAME args above line
N`, or `above FILE:N` when the line is in another file. These replace
the `-clone` and `-rc` advice, since the flags are whole-program and the
directives work per site.

| Diagnostic class | Suggestion |
|---|---|
| a slice, map or value used after Go shared it | `//gbc:clone` above the statement that moved it |
| a pointer used after Go aliased it | `//gbc:shared` above its type (`above type Node (line 5)`), or `//gbc:clone` above the copy |
| a struct that borrows only through slice fields (rejected as a borrowing struct: returned, stored in a slice, an interface, both owns and borrows, ...) | `//gbc:clone` above each such field whose elements copy exactly (`above field Line.Token (line 274)`; for another module's package the `gbc.hints` line `field Line.Token //gbc:clone`), else above each statement storing a borrowed slice into it (M97, 0073 decision 3) |
| a method returning a pointer or sub-slice into its receiver or a parameter | `//gbc:result borrows(x)` above the method |
| a library feature GBC lacks, in a function other than `main`/`init` | `if the program never calls F, add //gbc:unsupported "uses pkg.F" above line N` |
| a mutex whose lock region writes nothing visibly | `//gbc:guards FIELD...` above the mutex field, naming the fields |
| an interface method another package's type mutates through | `//gbc:mut` above the method (T12) |

A diagnostic with no directive fix keeps its advice and gets no
suggestion. Such diagnostics include a view or borrow still used later
("reorder so the borrow ends first, or copy the data explicitly in Go"; neither `//gbc:clone` nor
`-clone` resolves it), pointer identity, and results that become indexes
(they may be `nil`, which `//gbc:result` forbids).

The checker's own advice is written for GBC syntax (`use take(...)`,
`clone(...)`, `write &c.Inc`). For a diagnostic in a translated Go file
the translator rewrites it into the Go-side fix (`goAdvice`, 2026-12-04
maintenance fix): `//gbc:take` or `//gbc:clone` on the statement, or,
at a `//gbc:move` site, `write //gbc:take instead of //gbc:move` or
`remove //gbc:move to copy it`; `//gbc:param err=own` for an argument
of `%w`; a `//go:build gbc` file for owning method values and closures
that Go input cannot write (since M57 escaping method values are
inferred owning, 0044). GBC-syntax input keeps the checker's
words. Fixtures: `testdata/translate/fail/go_advice_moves.go`,
`go_advice_types.go`.

To make the stored-slice suggestion true, `//gbc:clone` now also covers
a borrowed slice stored into a struct: a struct whose borrowed stores
all go into slice fields, each in a `//gbc:clone` statement, is an
ordinary owning struct and those stores are copied, as `-clone` does
for the whole program. Since M97 T2 (0073 decision 3) the statements
are the stores, not the rejection sites: a `//gbc:clone` above a use of
the struct is an error naming the field directive ("stale directive
//gbc:clone: it is above a use of Node, not a store into its slice
fields"), and every rejection of such a struct names the same
directive, so `gbc translate -w` converges (x/mod/modfile: 52 directives
at use sites, asked for again on every run, became 4, then none).
`gbc translate`'s report lists a directive once with every rejection it
fixes. Clone sites are planned before borrowing structs for this.

Fixtures: `testdata/translate/suggest/` (`clone`, `shared`, `stored`,
`accessors`, `unsupported`, `guards`), checked for their text by
`TestTranslateFail`. `TestSuggestionsResolve` inserts each suggested
directive above its line and requires the program to translate with no
stale directive; `guards.go` is exempt, since the fields are the
programmer's to name.

### Stale directives (T3, 2026-12-03)

A directive is stale when the translation is the same without it. The
translator checks each directive of a successful translation by
translating the package again with that directive blanked out (replaced
by spaces, so every position stays). If the output files, errors and
warnings are unchanged, the directive is stale. The output keeps the
input's comments, so `//gbc:` comments and blank lines are ignored in
the comparison. A stale directive is a warning at its line:

```
main.go:12:2: warning[translate]: stale directive //gbc:clone: the translation is the same without it (remove it)
```

With `-strict` (`gbc translate`, `build`, `run`, `check`) it is an error.
Every kind of directive is checked the same way, with one exception:
`//gbc:param`, `//gbc:recv` and `//gbc:result` on an exported function
or method pin its signature against later body changes (T5; written by
`gbc translate -pin`, T21), so they are contracts and are never stale.
A directive whose removal makes the translation fail is needed. The
check is skipped when the translation has errors.

The cost is one extra translation per checked directive, paid once per
lowering, since the Go-source lowering cache keeps the result.

Fixtures: `testdata/gosrc/stale_clone.go` (`TestStaleDirectives`: a
needed `//gbc:clone`; removing the later read that needs it makes the
warning appear, and an error with `-strict`; `gbc build` reports it and
still compiles), `testdata/gosrc/stale_pins.go` (two unexported pins
that repeat inference, and an exported one that is not reported). The
check found one stale directive among the existing fixtures:
`result_borrows.go`'s `nth`, whose body already shows that its result
borrows only `xs`. It was removed.

## Implementation notes (M50)

### Module resolution (T1, 2026-12-04)

When `go.mod` has a `require`, gbc resolves the packages of required
modules as the go command does, by running the host
`go list -e -deps -json ./...` in the main module (`internal/gomod`,
cached per process by the contents of `go.mod`, `go.sum` and
`vendor/modules.txt`). `require`, `replace` (local directories and
module versions), `exclude` and the build list are go's own. Without a
`require` nothing runs, so modules without dependencies behave as
before.

* **Offline.** `go list` runs with `GOPROXY=off`, and `-mod=mod` is
  dropped from `GOFLAGS`, so resolution never downloads and never edits
  `go.mod` or `go.sum`. A module missing from the module cache, or not
  verified by `go.sum`, is an error at the import:
  `cannot resolve the module: missing go.sum entry ... (gbc resolves
  modules offline: run go mod download)`.
* **Translation.** A dependency package is translated with the main
  module's packages (0031: one analysis, dependency order), from the
  directory go list names (the module cache or a `replace` directory),
  with the files `go build` would compile. Its output is named
  `_deps/IMPORT/PATH/file.go`. The GBC frontend resolves the same
  import paths through the same graph, reading the lowered files
  through the Go-source overlay.
* **Errors.** `import "x": cannot resolve the module: ...` (translator)
  and `cannot find package "x": ...` (GBC frontend) carry go's reason on
  one line.

Fixture: `testdata/gosrc/deps/app` requires `example.com/greet`,
replaced by `../greet` (two packages). `TestModuleDeps` builds and runs
it against `go run`, and checks that the translated package set equals
`go list -deps` without the standard packages. `internal/gomod` tests
the graph, the offline error and the requires check.

### Read-only dependencies (T3, 2026-12-04)

gbc never writes a dependency's files: lowering is in memory (the
overlay of M47), and no command edits them, including `gbc translate
-w`, which leaves fixes in dependencies to `gbc.hints` (T7). The
lowering cache (M47 T12) entry of a program lists every input file with
its hash, the dependency files included, so a different module version
(other files, other contents) misses the entry: an entry is in effect
keyed by the module@version of each dependency, whose files the module
cache never changes. Test: `TestGoSourceUnchangedModCache` serves
`example.com/greet v1.2.0` from a file proxy, fills a fresh
`GOMODCACHE` with `go mod tidy`, and checks that `gbc check`, `build`
and `run` leave the cached module's files as they were (mode, size,
mtime, hash) and print `go run`'s output.

### Vendor directories (T2, 2026-12-04)

A module with `vendor/modules.txt` is resolved as the go command
resolves it: go list uses `-mod=vendor` by default (go 1.14 and later
in `go.mod`), so each required package's directory is under `vendor/`,
and no module cache or `go.sum` is needed. An explicit `-mod=` in the
user's `GOFLAGS` is kept, except `-mod=mod` (T1). The resolution cache
key includes `vendor/modules.txt`. Fixture: `testdata/gosrc/vendored/app`
(`example.com/greet` only under `vendor/`; `TestVendoredDeps` compares
with `go run` and checks that the two lowered dependency files come
from `vendor/`). `TestGoStillBuilds` builds a module with a vendor
directory with `-mod=vendor`.

### Dependency diagnostics (T4, 2026-12-04)

A diagnostic in a package of a required module is reported at the
module's path, version and the file's path in the module
(`example.com/lib@v0.2.0/pair/pair.go:10:2`), not at the module cache
or `replace` directory. Diagnostics are sorted by file name, so a
dependency's are together, per package. Its suggestion is rewritten,
because the file is read-only:

* a fix a hint can give names the entry: `add "type Counter
  //gbc:shared" to gbc.hints under example.com/lib/pair@v0.2.0 (gbc
  translate -hints)`. The target's kind must match the directive's
  catalog placement, so a fix on a one-line function's statement is not
  mistaken for the function;
* a fix on a statement says so: `//gbc:clone at line 6 would fix it,
  but gbc.hints cannot address a statement: replace the function with a
  gbc-tagged twin in a fork of the module`. A statement alternative
  offered next to a hint (`or //gbc:clone above line N`) is dropped.

Fixture: `testdata/gosrc/depdiag` (errors in two packages of
`example.com/lib` and in `main`; `TestDepDiagnostics`).

### Reachability pruning (T8, 2026-12-04)

A function or method of a package of a required module that the program
cannot reach is not translated (`translate/prune.go`): it is removed
from the syntax before inference, from the output, and with it the
imports only it used. So a dependency's unused `reflect` or `unsafe`
code does not block the build, as Go's linker leaves it out of the
binary. Reachability is the one of `//gbc:unsupported` (M48 T16): from
`main`, the `init` functions and every package-level variable
initializer (a library root: its exported API), through calls and
references, and through conversions to an interface, which reach the
whole method set of the converted type. Types, variables and constants
are kept.

The main module is not pruned: an unused function there is still
translated, and its errors are reported, because they are the
programmer's to fix (decided here; review Q7 named the program's
reachable code, and a dependency's code is what it was about).

Fixture: `testdata/gosrc/prune` (`lib.Kind` and `Box.Type` use
`reflect` and are unreachable; `Count.String` is reached through
`fmt.Println`). `TestPruneUnreachable` builds it against `go run`,
checks that the lowered file has no `Kind`, `Type` or `reflect`, and
that calling `lib.Kind` or adding a broken unused function to `main`
is reported.

### Unsupported code reached from main (T9, 2026-12-04)

A reachable function (T8's reachability) that uses `unsafe`, `reflect`
or cgo is one error at its first such use, naming the call chain and
the remedy (`translate/uses.go`), instead of the checker's errors at
the import and at every use:

```
example.com/ulib@v0.4.0/lib.go:9:38: error[translate]: lib.Equal uses package reflect (reflect.DeepEqual), which GBC's reflect does not provide (main → same → lib.Equal); replace it with a gbc-tagged twin in a fork of its module (a replace directive)
```

A function GBC's standard library does not provide is still reported
by the checker on the lowered code (only it knows which calls the
translator rewrites, such as `sort.SliceStable`); its error gains
`; reached (main → shout)`. A `//go:build !gbc` file is skipped: its
gbc-tagged twin is what GBC compiles.

Remedies: a `//gbc:unsupported` directive (in source, or a hint for a
dependency) replaces the function: its body is not compiled, and the
error moves to the program's own use, with the stated reason
(`call of lib.Equal, which is //gbc:unsupported: "uses reflect" (main
→ same → lib.Equal)`), where the programmer can remove the call. A
reachable unsupported function is still an error (M48 T16); only
unreachable ones build (this reading of "a hint replaces the function"
confirmed by the human at the M50 close-out, 2026-12-04). A gbc-tagged twin replaces it with GBC code: for
a dependency, in a fork of the module used through `replace`.

Fixture: `testdata/gosrc/unsup` (`lib` with `reflect.DeepEqual`;
`twin`, the fork with `equal_gbc.go`; `app`); `TestUnsupportedReached`
(rejected, hint, twin builds and prints what `go run` prints) and
`TestMissingStdlibChain`.

### Hints file format (T5, 2026-12-04)

Decision 6 made concrete. `gbc.hints` sits next to the main module's
`go.mod`; it holds directives for packages of other modules, which live
read-only in the module cache.

```
# gbc.hints: directives for packages of other modules
example.com/lib/tree@v1.4.0
	func (*Tree).Insert   //gbc:param n=own
	type Node             //gbc:shared
	field Node.parent     //gbc:weak
	method Store.Put      //gbc:mut
	func Dump             //gbc:unsupported "uses reflect"
```

* **Lines.** Blank lines and lines starting with `#` are ignored. A
  section header starts in column 1: `IMPORT/PATH@VERSION`, the package
  and the version of its module in the build list (go list's
  `Module.Version`, which a `replace` keeps). Entries are indented:
  a target, then one directive, written exactly as in source (a `//`
  comment after its arguments is ignored, as in source). Several
  directives on one target take several lines.
* **Targets.** `func F`, `func (T).M`, `func (*T).M` (functions and
  methods: `param`, `recv`, `result`, `closer`, `unsupported`),
  `type T` (`shared`, `borrows`, `clone`), `field T.f` (`weak`,
  `guards`, `clone`: 0073 decision 2, M97) and `method I.M` (interface
  methods: `mut`). Statements cannot be addressed, so `//gbc:take` is an
  error in a hints file ("applies to a statement, which a hint cannot
  address") and `//gbc:clone` on a `func` target is one ("applies to a
  field or a type, not a function").
* **Checked when read** (`directive.ParseHints`, sharing the directive
  parser and catalog): the syntax, a version of the form `vX...`, an
  entry before any header, a package listed twice, unknown directives
  (with the same did-you-mean), and a directive whose catalog placement
  does not match the target kind. Errors are `gbc.hints:LINE: msg`.
* **Checked when applied** (T6): the target exists in the package at
  that version, and the directive's arguments (parameter and field
  names, types) through the same `directive.Validate` as in-source
  directives, against the resolved declaration. A section whose version
  is not the one in the build list is reported stale.

Fail fixtures: `testdata/hints/fail/NAME.hints` with the expected
errors in `NAME.errors` (`TestHintsFail`); `testdata/hints/ok.hints`
uses every target form (`TestParseHints`).

### Applying hints (T6, 2026-12-04)

When a package of a required module is translated (T1), the hints of
its section in the main module's `gbc.hints` are added to its
directives as if they were comments on their targets
(`translate/hints.go`). Each target is found in the package's files and
checked by `directive.Validate`, as an in-source directive is. Errors
and warnings are reported at the `gbc.hints` line:

* a section whose version is not the build list's version of the
  module: `warning: stale hints for example.com/counter@v0.0.9: the
  build uses v0.1.0 (update the version after checking the hints)`. The
  section is not applied, so the errors it fixed come back;
* a target that does not exist: `//gbc:shared: no type Nope in
  example.com/counter@v0.1.0`;
* an argument the declaration rejects (`//gbc:param: Inc has no
  parameter x`), and the parse errors of T5;
* a section for a package the program does not use: a warning.

`gbc.hints` is an input of the lowering cache (recorded even when it
does not exist, so creating it invalidates the entry). A hint is never
reported stale in T3's sense (the translation is the same without it):
only the version check applies.

Fixture: `testdata/gosrc/hints` (`counter` needs `//gbc:shared` on
`Counter`; `app`'s `gbc.hints` gives it). `TestHintsApplied` checks
`go run`'s output, and the cases without the file, with a stale
version, a missing target, a bad argument, a parse error and an unused
section.

### gbc translate -hints (T7, 2026-12-04)

A suggested directive whose target is in a package of a required
module carries its hint form (`Fix.Section` `example.com/counter@v0.1.0`,
`Fix.Hint` `type Counter`; `translate/hints.go`). The report shows it as
`gbc.hints: example.com/counter@v0.1.0: type Counter: //gbc:shared`,
and `gbc translate -w` never inserts it, since dependency files are
read-only. `gbc translate -hints PATH` adds these entries to the main
module's `gbc.hints` (creating it with a header comment), translating
again with the new hints in memory until nothing new is suggested, like
`-w`, then prints the report. An entry goes at the end of its section,
and a new section at the end of the file. An entry already there is not
added again, and the rest of the file is kept as written. A suggestion
on a statement (`//gbc:clone`, `//gbc:take`) has no hint form and stays
in the report. `-hints -w` also inserts the main module's directives.

Tests: `TestTranslateHints` (a copy of `testdata/gosrc/hints` without
its `gbc.hints`: `-w` edits nothing, `-hints` writes `type Counter
//gbc:shared`, the package then translates, and a second run adds
nothing) and `TestAddHint` (merging).

### Ecosystem corpus (T10-T14, 2026-12-04)

`docs/ecosystem.md` covers the corpus, the harness and the results:

* the corpus, 28 modules chosen by fixed criteria
  (`ecosystem/corpus.txt`, pinned);
* `make ecosystem`, which sets `GBC_ECOSYSTEM` and is not part of
  `make check`;
* the per-package statuses in `ecosystem/manifest.txt`;
* the blocker report;
* directives per KLOC;
* the differential runs.

The harness compiles each corpus module as the main module, from a
tidied copy outside the module cache, so its own code is compiled
whole. On 2026-12-04, 1 of its 57 packages compiles. The rest stop on:

* a missing standard-library package (`bytes` first);
* `reflect`;
* the translator rejections that `docs/ecosystem.md` names
  (`not-addressable`, `fmt-interface`, `borrowing-struct`, ...).

Before those blockers the `-w` loop inserts 2.0 directives per KLOC.

The runs found three bugs, fixed as maintenance (`fix:` commits,
progress/maintenance.md):
* a translator crash in mutex planning;
* `//gbc:clone` suggested on a declaration line;
* `//gbc:result borrows(x)` suggested where the directive check rejects
  it.

## Implementation notes (M52)

### gbc test scope (T1, 2026-12-04)

The API `gbc test` supports, as decided in the 2026-12-02 review (Q9).
Anything else in `testing` is a translation error naming the function,
like any standard-library function GBC does not provide.

| Area | Supported | Task |
|---|---|---|
| test functions | `func TestXxx(t *testing.T)` in `_test.go` files, internal (`package x`) and external (`package x_test`) tests, with build constraints | T2, T4 |
| `*testing.T` | `Error`, `Errorf`, `Fatal`, `Fatalf`, `Fail`, `FailNow`, `Failed`, `Log`, `Logf`, `Skip`, `Skipf`, `SkipNow`, `Skipped`, `Name`, `Helper`, `Run`, `Cleanup`, `TempDir`, `Setenv`, `Parallel` (a `t.Run` literal that calls it becomes GBC's `RunOwned` with an owning closure: "Parallel tests") | T3, T6 |
| `testing.TB` | the interface of the methods above common to `T` and `B` | T3 |
| examples | `func ExampleXxx()` with `// Output:` and `// Unordered output:` comments; examples without an output comment are compiled, not run | T5 |
| `TestMain` | `func TestMain(m *testing.M)` with `m.Run()`; the exit status is `m.Run`'s result, or `os.Exit`'s | T4 |
| flags | `-run REGEXP` (with `/` for subtests), `-v`, `-bench REGEXP`, `-benchmem`, `-short` (`testing.Short`), `-parallel N`, `-leakcheck` (gbc's own) | T4, T6, T7, T10 |
| benchmarks | `func BenchmarkXxx(b *testing.B)`: `b.N`, `b.Loop`, `b.ResetTimer`, `b.StartTimer`, `b.StopTimer`, `b.ReportAllocs`, `b.Run`, the `T` reporting methods; `-benchmem` from GBC's allocation counters | T7 |
| fuzz targets | `func FuzzXxx(f *testing.F)`: `f.Add`, `f.Fuzz` run over the `f.Add` seeds and `testdata/fuzz/FuzzXxx/*` corpus files, as `go test` without `-fuzz`; no fuzzing engine; `F` has `T`'s reporting methods, `Helper`, `Cleanup`, `Skip*`, `Failed`, `Name`, `TempDir`, `Setenv` (T8: "Fuzz targets as seed tests") | T8 |
| packages | `testing/fstest` (`MapFS`, `TestFS`) and `testing/iotest` (`ErrReader`, `HalfReader`, `OneByteReader`, `DataErrReader`, `TimeoutReader`, `TruncateWriter`, `TestReader`) | T9 |
| output | `go test`'s format: `--- FAIL: TestX (0.00s)`, `ok  pkg 0.012s`, `FAIL`, `PASS`, `=== RUN` with `-v`; exit status 1 on failure | T4 |

Not supported: the fuzzing engine (`-fuzz`), `-cover`, `-race` (gbc has
`-tsan`), `-cpu`, `-shuffle`, `-json` output, `testing/quick`,
`testing/slogtest`, `httptest` (with M34), `t.Deadline`, `t.Chdir`,
`t.Context`, `-count`,
`b.SetParallelism`/`b.RunParallel`.

### Test file selection (T2, 2026-12-04)

`gofiles.Tests(dir, pkg, withTag)` returns a package's `_test.go` files
as go test selects them, split into internal tests (`package x`) and
external tests (`package x_test`). The rules are the same as for the
package's other files (decision 5):

* `//go:build` constraints and `_GOOS`/`_GOARCH` suffixes apply;
* files starting with `_` or `.` are skipped;
* the `gbc` tag selects gbc-tagged test files;
* a test file in any other package is an error:
  `expected package x or x_test`.

Without the tag the lists equal `go list`'s `TestGoFiles` and
`XTestGoFiles`.

Fixture: `testdata/gotest/files`, which passes under `go test`. It has
an internal and an external test file, a `_windows_test.go`, an
`ignore` file, an `_` file, and `gbc`/`!gbc` test twins. Checked by
`TestTests` in `internal/gofiles`. The test runner (T4) compiles the
internal files with the package and the external files as a package
importing it.

### The testing package and call sites (T3, 2026-12-04)

`testing` is a GBC standard-library package
(`stdlib/_src/testing/testing.go`). A test function receives
`mut[testing.T]`, so `*testing.T` parameters translate to it. `T`
is an owned value the runner keeps and lends to the test.

* `t.Run(name, f)` takes `f func(mut[T])`: a borrowing closure, which
  may use the test's locals. A Go literal passed to it gets the
  parameter's mode, like the other library callbacks (M37). The
  callback repair now also matches callbacks with no result. A
  literal that calls `t.Parallel()` goes to `RunOwned` instead, with
  an owning closure (T6, "Parallel tests").
* `t.Cleanup(f)` takes an owning closure `*func()`, run last first
  when the test and its subtests are done.
* `FailNow` and `SkipNow` (and `Fatal`, `Skip`) panic with a sentinel
  error. The runner recovers it, so the test function unwinds and its
  deferred calls run, as with Go's `runtime.Goexit`.
* `TempDir` (removed at the end) and `Setenv` (restored at the end)
  register cleanups.
* `testing.TB` declares the methods above. A helper taking `testing.TB`
  is passed `mut[testing.TB]` (the methods are `mut` or `ref`; the std
  summaries now include interface methods, so `io.Closer.Close` is
  known to be `mut` as well).
* `testing.Main(tests []InternalTest)` runs a table of `{Name,
  F *func(mut[T])}` and prints go test's report: "--- FAIL" with the
  messages, or with `-test.v` the "=== RUN"/"=== NAME" stream. It
  prints PASS or FAIL and exits 1 on failure. T4 generates the table.

**Call sites.** Go prints the file:line of each `t.Log`/`t.Error`
call, or of a helper's caller after `t.Helper()`. GBC has no stack to
read, so the compiler supplies the position (decided 2026-12-04, like
Rust's `#[track_caller]`):

* `//gbc:callsite` on a standard-library function or interface method
  makes it a *call-site function*. It gets a hidden last parameter, a
  `ref[string]` holding "file.go:line" of each call (static storage).
  The body names it `callsite`.
* `//gbc:helper` marks `T.Helper` and `TB.Helper`. A declared function
  that calls one becomes a call-site function too. It passes its own
  call site on to the call-site functions it calls, so their messages
  name its caller's line.
* Calls through `testing.TB` pass the site through a separate
  trampoline. A call-site function used as a function value, or
  through an interface that does not mark the method, receives the
  position of its own declaration.
* The markers are honoured only in the standard library; elsewhere
  they are ordinary comments.

Test: `TestTestingReports` (internal/gosrc) runs the test functions
of `testdata/gotest/report` under GBC's and Go's `testing.Main`, with
and without `-test.v`. Output is identical apart from durations, and
both exit 1. That fixture calls each test from a literal, because a
test function used as a function value keeps Go's modes
(`*testing.T` owned). The generated runner (T4) does the same.

Limits: a `t.Cleanup` closure cannot capture `t` (the owning closure
would need it); `var tb testing.TB = t` cannot own the test's `T`
(pass `t` to a `testing.TB` parameter instead); a test's own `recover()`
also stops a `FailNow` (Go's Goexit cannot be recovered); a function
literal that calls `t.Helper()` is not a helper (its calls go through
a function value).

### gbc test: discovery and the runner (T4, 2026-12-04)

`gbc test [-v] [-run REGEXP] [-short] [dir | dir/...]` runs each
package's tests and reports as `go test` does: `ok  path 0.001s`,
`?   path [no test files]`, or the failing binary's output followed by
`FAIL path 0.001s`, with a final `FAIL` and exit status 1 when any
package failed. `-v` streams the output. Packages are listed as
`go test ./...` lists them: `testdata`, `vendor`, `_` and `.`
directories and nested modules are skipped (internal/gotest).

**Discovery** (`gotest.Discover`) applies go test's rules to the test
files `gofiles.Tests` selects:

* `TestXxx(t *testing.T)` (any import name; `Xxx` not starting with a
  lower-case letter) are tests; `BenchmarkXxx`, `FuzzXxx` and
  `ExampleXxx` are found for T5, T7 and T8; `TestMain(m *testing.M)`
  is recorded;
* a test with another signature is an error with go test's message;
* order: internal test files first, then external, each in file and
  declaration order;
* the gbc build's tests are discovered from the gbc-tagged files'
  view as well, so a `gbc`/`!gbc` pair of test files runs the gbc
  twin.

**The build.** Loaders find packages by directory, so the test build
mirrors the module with symbolic links, in `$GBC_CACHE/test/<hash>`
(a temporary directory with the cache off). The path down to the
package is made of real directories; everything beside it is linked.

* The package's directory links its files and internal test files,
  and holds `gofiles.TestMarker`. `gofiles.List` then includes its
  `_test.go` files, so every loader (translator, frontend) builds the
  package with its tests. An external test package therefore sees
  `export_test.go`.
* External test files go to a subdirectory, `zz_gbc_xtest`.
* The runner is a generated main package, `zz_gbc_testmain`:
  * a `!gbc` Go file calls each test from a literal (so the
    translator infers `mut[testing.T]`, as in T3's fixture);
  * its `gbc` twin builds the `testing.InternalTest` table of owning
    closures and calls `testing.MainStart` and then `m.Run()`, or the
    package's `TestMain(mut(m))` followed by
    `os.Exit(m.ExitCode())`.
* For a package main, the runner is added to the package itself.
  The files declaring `func main` are copied with it renamed (lines
  unchanged).
* File names are the package's, so tests print the same positions.
  Compiler messages are mapped back to the module's paths.
* The binary runs in the package's directory, as with `go test`.

`testing` gained `M` (`Run`, `ExitCode`), `MainStart`, `Short` and
`Verbose`; the binary reads `-test.v` and `-test.short`.

Tests: `TestGbcTestDiscovery` (`testdata/gotest/discover`; the
acceptance test), and `TestGbcTest`. The latter runs gbc test on
`testdata/gotest/module` (a library with internal and external tests,
`export_test.go`, `TestMain` and a failing test; a package main with
tests; a package without tests), plain, with `-v -short` and with
`-run`. It compares the output with `go test -count=1` (times aside)
and checks that both fail alike.

Limits: `-run` patterns with `/` (subtests) are rejected, since
matching them needs regular expressions at run time and GBC's
standard library has no `regexp` yet. Top-level names are matched
when the runner is generated. Fuzz targets are run over their seed
corpus since T8 ("Fuzz targets as seed tests").

### Examples (T5, 2026-12-04)

Discovery reads each example's output comment with `go/doc`'s
`Examples`, which is what go test uses. An example with an
`// Output:` or `// Unordered output:` comment (an empty one
included) is run. One without is compiled only. The runner passes
them to `testing.MainStart` as
`testing.InternalExample{Name, F *func(), Output, Unordered}`.
`M.Run` runs the tests, then the examples (`RunExamples`); `-run`
selects examples too.

Each example's standard output is captured: the runtime flushes stdio
and redirects fd 1 to a temporary file (`captureStart`/`captureEnd`
in `runtime/gbc_std.h`, testing's only externs). The result is
compared as go test does:

* spaces around the output are trimmed;
* for unordered output the lines are sorted;
* a mismatch prints `got:`/`want:` (`want (unordered):` with the
  output as written);
* a panic restores standard output, reports the failure and
  continues.

With no test and no example to run the binary warns
`testing: warning: no tests to run`, as go test does.

Test: `TestGbcTestExamples` compares gbc test with go test on
`testdata/gotest/examples` (plain, `-v`, `-run`).

### Benchmarks (T7, 2026-12-04)

`testing.B` and `testing.T` share their reporting methods through an
unexported embedded `common`, as in Go (the maintenance fix 277e01b
made GBC promote exported methods through an unexported embedded
field of another package, as Go does). The translator reads a method
of `T`, `B` or `F` that the GBC library does not declare as
`common`'s (`stdSigFor`), since Go declares some of them, such as
`Setenv` and `Run`, on `T` itself.

`gbc test -bench REGEXP` matches top-level benchmark names when the
runner is generated, as `-run` does. The runner passes the selected
benchmarks to `testing.MainStart(importPath, tests, benchmarks,
examples)` as `testing.InternalBenchmark{Name, F *func(mut[B])}`.
`M.Run` runs the tests, the examples, then the benchmarks
(`RunBenchmarks`). `-benchtime` (`1s` or `100x`) and `-benchmem` are
passed to the binary as `-test.benchtime` and `-test.benchmem`.

`B` follows Go's `testing/benchmark.go`:

* each benchmark runs once with `N=1`, then with `N` from Go's
  `predictN` until it has run for the benchmark time (or exactly
  `Nx` times);
* `b.Loop` ramps up inside the loop, so the function runs once;
* `StartTimer`, `StopTimer`, `ResetTimer`, `Elapsed`, `SetBytes`
  (MB/s) and `ReportAllocs`;
* `b.Run` sub-benchmarks, renamed as subtests are; a benchmark with
  sub-benchmarks is not measured itself;
* result lines are Go's: `goos`/`goarch`/`pkg`/`cpu` labels first,
  names padded with the `-procs` suffix (`runtime.GOMAXPROCS(0)`),
  Go's `prettyPrint` widths;
* messages are printed after the result (`--- BENCH:`), or as they are
  written with `-v`; output is trimmed to ten lines as in Go;
* a failure prints `--- FAIL:`, a skip with `-v` prints `--- SKIP:`.

Allocations per operation are GBC's allocation counters: the running
goroutine's and those of goroutines that have exited. They are
`testing`'s externs `allocCount` and `allocBytes` in
`runtime/gbc_std.h`, read by `StartTimer`/`StopTimer`. GBC allocates
differently from Go, so `B/op` and `allocs/op` are not Go's numbers.
`goos` and `goarch` are externs too (the C target's), and `cpu` is
`/proc/cpuinfo`'s model name.

As go test does, gbc test copies the binary's output as it runs with
`-bench`, or when no package is named. A failure then prints `exit
status 1`, as go test does.

Test: `TestGbcTestBench` compares gbc test with `go test -bench` on
`testdata/gotest/bench` with measurements normalized. It covers
`-benchtime 100x` (iteration counts compared), `-v -benchmem` and a
20ms run (counts normalized).

Not provided: `-bench` patterns with `/` (rejected, as for `-run`),
`b.RunParallel`, `b.ReportMetric`, `-count` and `-cpu`, and the
`testing.Benchmark` function.

### Fuzz targets as seed tests (M52 T8, 2026-12-04)

`gbc test` runs each `FuzzXxx(f *testing.F)` as `go test` does without
`-fuzz`: the fuzz function runs once per seed, `f.Add`'s seeds first,
then the files of `testdata/fuzz/FuzzXxx` in name order, each as a
subtest named `FuzzXxx/seed#N` or `FuzzXxx/<file name>`. Targets run
after the tests and before the examples, as in Go. There is no
fuzzing engine: `gbc test -fuzz` is rejected ("-fuzz is not
supported: fuzz targets run over their seed corpus only").

**API** (decided by the human 2026-12-04, option (a)). Go's
`f.Fuzz(ff any)` calls `ff` by reflection; GBC has none, and an
assertion from `any` only borrows. GBC's `testing.F` therefore takes an
adapter, followed by Go's (reflect's) names of the argument types:

```go
func (f mut[F]) Add(args ...any)
func (f mut[F]) Fuzz(ff func(mut[T], ref[[]any]), types ...string) // //gbc:callsite
```

The type names are the closest form GBC accepts of the decided
`Fuzz(ff func(mut[T], ref[[]any]))`: they let `Fuzz` check every seed
before running any, with go test's messages, which the adapter alone
could not. `Add` clones each argument (a type switch over the types
fuzzing supports; any other panics with Go's `testing: unsupported type
to Add T`). A `[]byte` is held in an `any` as a box (`*[]byte`), as GBC
requires; `Fuzz` reports it as `[]uint8`, as Go does. `F` embeds
`common`, so it has `T`'s reporting methods, `Helper`, `Cleanup`,
`Skip*`, `Fail*`, `Failed`, `Name`, `TempDir` and `Setenv`; it
satisfies `testing.TB`.

**Lowering.** The translator (`internal/translate/fuzz.go`) writes the
adapter around a literal passed to `f.Fuzz`; the user's literal is kept,
its `*testing.T` parameter becoming `mut[testing.T]` as for a `t.Run`
callback, and each value is asserted out of the slice and cloned, so
the function owns its arguments as in Go:

```go
f.Fuzz(func(t *testing.T, s string, b []byte, n int) { body })
// becomes
f.Fuzz(func(gbcFuzzT mut[testing.T], gbcFuzzArgs ref[[]any]) { (func(t mut[testing.T], s string, b []byte, n int) { body })(gbcFuzzT, clone(*gbcFuzzArgs[0].(string)), clone(*gbcFuzzArgs[1].(*[]byte)), *gbcFuzzArgs[2].(int)) }, "string", "[]uint8", "int")
```

`f.Add`'s `[]byte` arguments become boxed clones (Add only reads them).
GBC-syntax tests write the adapter themselves (testdata/gotest/fuzz/pass,
`adapter_gbc_test.go`). The translator rejects, at Go positions:

* a fuzz function that is not a literal in the call
  (`f.Fuzz takes a function literal in GBC`);
* an argument type other than `[]byte`, `string`, `bool`, `float64` and
  the integer types (`byte` and `rune` included): `float32` (GBC has
  none) and named types (Go panics at run time for those);
* a fuzz function without a leading `*testing.T`, with results, or
  variadic;
* a use of the `F` inside the fuzz function (`f.Log is called inside the
  fuzz function, which cannot borrow the F while F.Fuzz runs`): Go's
  documentation forbids `*F` methods there (`f.Fail`, `f.Helper` and
  `f.Skipped` panic), and GBC cannot lend `f` while `Fuzz` holds it;
  `f.Name` and `f.Failed`, which Go allows, are rejected too.

**Corpus files.** gbc test parses `testdata/fuzz/FuzzXxx/*` when it
generates the runner (`internal/gotest/corpus.go`, a port of
`internal/fuzz`'s "go test fuzz v1" decoder with its messages). The
runner passes each file to `testing.InternalFuzzTarget{Name, F,
Corpus}` as a `testing.CorpusEntry{Path, Values}` of literals
(`&[]byte{...}` for bytes, `math.Float64frombits` for NaN, infinities
and -0), or `{Path, Err}` with the unmarshal message. As in go test,
`Fuzz` fails the target before running any seed when an `f.Add` seed has
other types (`mismatched types in corpus entry: [int], want [string]`)
or another number of values (`wrong number of values in corpus entry:
2, want 1`), reported at the `f.Fuzz` line, or when corpus files are
malformed (all of them listed, `"testdata/fuzz/FuzzX/bad": unmarshal:
...`). A target that failed before `f.Fuzz` runs no seed; a second
`f.Fuzz` panics as in Go.

`-run` selects fuzz targets by their top-level name, and so all their
seeds (patterns with `/` stay rejected). `-leakcheck` checks each
target like a test.

Test: `TestGbcTestFuzz` compares gbc test with go test (plain, `-v`,
`-run`) on testdata/gotest/fuzz: seeds of every supported type, corpus
files (one passing, one failing, a malformed one, one of the wrong
type, one of every type), seeds failing with `t.Errorf` and `t.Fatalf`,
a skipped seed, wrong types and counts in `f.Add`, a target failing
before `f.Fuzz`, a target without seeds, subtests in a seed, a fuzz
function that reads and changes the target's locals, `-leakcheck`
clean, and the GBC twin written in the adapter form. go test runs with `-vet=off` there:
vet rejects the mismatched `f.Add` calls at build time, and gbc test
does not vet. Translator fail fixtures: `testdata/translate/fail/fuzz.go`
and `fuzz_f_inside.go`.

Not supported: `-fuzz` and the fuzzing engine (`-fuzztime`,
`-fuzzminimizetime`, the cache in `$GOCACHE/fuzz`), `float32` arguments
(and `float32`/`math.Float32frombits` values in corpus files, which
fail the target with `gbc test: a float32 value is not supported`), a
fuzz function passed as a variable or named function, and `-run`
patterns selecting single seeds (`-run FuzzX/seed#1`: patterns with `/`
are rejected).

### Parallel tests (M52 T6, 2026-12-04)

`t.Parallel()` works as in `go test`. A parallel test pauses until its
parent's test function has returned (for top-level tests: until the
sequential top-level tests have run). Then all paused siblings continue
at once, at most `-parallel N` at a time (default `GOMAXPROCS`, i.e.
`GBC_MAXPROCS`). The parent's cleanups run, and its report is made,
after they finish.

**API.** GBC's `T.Run` takes a borrowing closure, whose captures live in
the parent's frame, so it cannot outlive the parent's function. A
parallel subtest needs an owning closure, so `testing` adds a second
form (decided by the human 2026-12-04, option (a)):

```go
func (t mut[T]) Run(name ref[string], f func(mut[T])) bool  // runs f here; Parallel panics
func (t mut[T]) RunOwned(name string, f *func(mut[T])) bool // Go's Run
func (t mut[T]) Parallel()
```

`RunOwned` runs `f` on a goroutine of its own and waits until `f`
returns or calls `Parallel`, as Go's `Run` does. It takes the name by
value, because the name may come from a value the closure captures
(`tc.name`). An owning closure is Send: GBC's checker rejects a capture
that is not (`owning closure cannot capture ...`). Calling `Parallel`
in `Run`'s borrowing closure panics: "t.Parallel called in a subtest
whose function borrows its parent's variables (Run): run a parallel
subtest with RunOwned". A GBC-syntax test calls `RunOwned` itself
(testdata/gotest/parallel, `owned_gbc_test.go`).

**Lowering.** The translator (`internal/translate/parallel.go`) looks at
each `t.Run` call whose function literal calls `Parallel` on its own
`*testing.T`. Such a call becomes `RunOwned` with an owning closure:

```go
for _, tc := range tests {
	t.Run(tc.name, func(t *testing.T) { t.Parallel(); check(t, tc) })
}
// becomes (tc's struct has only strings and numbers, so its clone is exact)
for _i := range tests {
	tc := clone(tests[_i])
	t.RunOwned(clone(tc.name), &func(t mut[testing.T]) { t.Parallel(); check(t, tc) })
}
```

**The Send rule and captures.** Uses inside the literal count as
escaping, like a goroutine's. So a captured variable is owned, and the
closure moves it in. Go's subtest shares the variable with the parent
instead, so the copy must not be observable. Per captured variable:

* a use by the parent after the call (later in the function, in a later
  iteration of a loop around the call that the variable is declared
  outside of, or in another function literal) is allowed only when
  neither side changes the variable: a Copy value is copied, and a
  value whose clone is exact (strings, channels, structs of these) is
  cloned into the subtest (`{ x := clone(x); t.RunOwned(...) }`);
* otherwise the translator rejects it at the Go position:
  * `the parallel subtest captures xs, which is used after t.Run (line
    N)` (or `captured again by the next iteration of the loop at line
    N`) for a slice, map or pointer;
  * `... which is changed after t.Run` when the parent assigns it later;
  * `the parallel subtest changes s, which is used after t.Run` when the
    subtest assigns it;
* a range variable whose element shares memory (a struct with a
  slice): `a copy of an element of tests that shares its memory`. With
  `-clone` the element is copied, with the usual warning;
* the parent's `*testing.T` (or a `B`, `F`, `TB`) captured under another
  name: `the parallel subtest uses t, its parent test's *testing.T`;
* a `//gbc:shared` pointer (`rc[cell[T]]`, not Send): `rc handles are not
  thread-safe (mark node //gbc:shared sync ...)`;
* a function that calls `t.Parallel` passed to `t.Run` as a variable:
  `pass the function literal to t.Run directly`.

Go 1.22's per-iteration loop variables and the older `tc := tc` both
give each subtest a variable of its own, so table-driven tests fit.
(A range body that redeclares its variable, `v := v`, did not translate
before T6 either. It is fixed: the body becomes a block of its own.)

**Running.** `RunTests` runs each top-level test through a root `T`'s
`RunOwned`, so every test runs on a goroutine of its own. The state the
goroutines share is an `arc[mutex[runState]]`:

* the name of the test that printed last (`=== NAME`);
* Go's `-parallel` slots: running, limit, waiting, and a start channel.

The protocol is Go's `tRunner`:

* `Parallel` prints `=== PAUSE`, signals the parent and waits for the
  parent's barrier channel. It then takes a slot and prints `=== CONT`.
  The test's duration leaves out the pause.
* When the function returns, `runT` releases the parent's slot and
  closes the barrier. It collects the paused subtests' reports in the
  order they finish, runs the cleanups, and takes the slot back. A
  parallel test without paused subtests releases its slot after its
  cleanups.

The output is go test's:

* top-level reports go to stdout as each test finishes;
* subtest reports join the parent's report;
* with `-v`, status lines and messages are printed as they happen, under
  the shared lock.

Also as in Go:

* a second `Parallel` panics: `testing: t.Parallel called multiple
  times`;
* `Parallel` after `Setenv`, and `Setenv` in a parallel test or its
  subtests, panic with Go's `parallelConflict` message;
* `Run` (`RunOwned`) returns `false` when the subtest failed before
  `Parallel`;
* `gbc test -parallel N` passes `-test.parallel=N`, and `N < 1` fails
  with Go's message.

With `-leakcheck`, tests run one at a time on the main goroutine, so
each test's allocations can be counted. `Parallel` then does not pause,
but the test is parallel: a second call and `Setenv` panic. The same
holds in a fuzz target's seeds; Go ignores `Parallel` there.

Test: `TestGbcTestParallel` (internal/gotest) compares gbc test with go
test on testdata/gotest/parallel. Cases: plain; `-parallel 1`; `-v`
over the tests whose order go test fixes; `-parallel 1 -run
Limit|Table`, where `TestLimit` fails if two subtests run at once. The
fixture has:

* top-level parallel tests that run after the sequential ones;
* table-driven subtests: the range variable, `tc := tc`, and a
  three-clause loop variable;
* a failing parallel subtest (`Errorf`, `Fatalf`, logs) beside a
  sequential one;
* `Fatal` before `Parallel`;
* cleanup order with a parallel subtest;
* `Run` inside a parallel subtest;
* both panics, recovered;
* a GBC-syntax test using `RunOwned`.

When siblings run in parallel, Go's order of their output is not fixed.
So the fixture makes at most one of them print, and the `-v` case
selects tests with one parallel subtest each. Under
`GBC_SANITIZE=thread` (`make tsan`) the test binaries are built with
ThreadSanitizer. Translator fail fixture:
`testdata/translate/fail/parallel.go`.

Not supported:

* a parallel subtest whose literal reaches `t.Parallel` only through a
  helper or a nested literal: it stays a borrowing `Run` and panics at
  run time;
* `Run` called from goroutines the test starts;
* a parallel subtest that captures a variable the parent keeps using
  and whose copy is observable (above);
* `-cpu` and `-count`.

### testing/fstest and testing/iotest (T9, 2026-12-04)

Both packages are GBC (`stdlib/_src/testing/fstest`, `.../iotest`;
they stay GBC under M53 T5 while M52 changes them). `fstest.MapFS`
implements `Open`, `ReadFile`, `Stat` and `ReadDir`; `TestFS` walks the
whole tree, opens and checks every file and the expected names, and
returns every problem found with Go's messages. iotest provides
`OneByteReader`, `HalfReader`, `DataErrReader`, `TimeoutReader`,
`ErrReader`, `TruncateWriter` and `TestReader`; the wrapping readers
borrow the reader they wrap. Tests: `TestStdDifferentialFSTest` and
`TestStdDifferentialIOTest` (output equal to Go's).

### Reporting arguments (T13, 2026-12-04)

A slice, map, array or struct passed to one of testing's reporting
methods (`Log`, `Logf`, `Error`, `Errorf`, `Fatal`, `Fatalf`, `Skip`,
`Skipf`) would have to be boxed into an `any`, and GBC's `fmt` prints
a box as a pointer (`&[1 2]`). The translator formats such a call at
the call site instead, where `fmt` knows the static types:
`t.Log(xs, p)` becomes `t.Logf(&"%s", fmt.Sprintln(xs, p))` and
`t.Errorf(f, xs)` becomes `t.Errorf(&"%s", fmt.Sprintf(f, xs))` (the
other methods likewise; `fmt` is imported if needed). `fmt` borrows
the arguments, so they stay usable after the call, and the output is
go test's (the package drops one trailing newline, as Go does). Calls
whose arguments are all basic values, pointers or interfaces are left
as they are. This replaces the plan's "boxed clone": a clone would
still print as a pointer. Fixture: `testdata/gotest/reportargs`
(`TestGbcTestReportArgs`).

### Leak check per test (T10, 2026-12-04)

`gbc test -leakcheck` passes `-test.leakcheck` to the binary. Then
`RunTests` fails a top-level test that leaves allocations behind:

    --- FAIL: TestCycle (0.00s)
        leak check: 2 allocations not freed by the test

`runTest` runs the test, its cleanups and its report in a function of
its own, so the test's `T` (messages, subtests, cleanups) is dropped
when it returns. The runner compares the live allocation count
before and after. The report string and the name of the test that
printed last are the runner's: they are subtracted (`heapString`).
The count is `testing`'s extern `liveAllocs` in `runtime/gbc_std.h`:
allocations minus frees of the running goroutine and of goroutines
that have exited.

Safe GBC code leaks through `rc` cycles, goroutines that never exit
while holding allocations, and values kept in package variables. The
last two are also reported: a test that starts a goroutine still
running when it ends, or fills a cache in a package variable, fails
the check. Subtests are counted with their top-level test.

Test: `TestGbcTestLeakCheck` on `testdata/gotest/leak` (an rc cycle
in a gbc twin; logs, subtests, TempDir, Setenv, cleanups, FailNow
and SkipNow are not leaks).

### go test parity (M52 T11)

`gotest.Parity(dir)` runs `go test -json -count=1 ./...` in a module
and `gbc test -v` on each package `gbc test ./...` lists, and compares
the outcomes by name: each test, subtest, example and fuzz seed run
(PASS, FAIL or SKIP; a test one side did not run is "did not run it"),
and each package's result (ok, FAIL, no test files, build failed).
Benchmarks are not run. A package is `same`, `differ`, `none` (no test
files), `build-failed` or `setup-failed` (gbc test could not build the
tests, with its messages), `go-build-failed` or `crash`.

* `TestGoTestParity` (make check) runs it over every Go-source fixture
  module with tests. One package differs on purpose and is listed with
  the exact differences: testdata/gotest/files (a `gbc`-tagged test
  file replaces its Go twin). testdata/gotest/discover, listed until
  T8 because its fuzz target needed `testing.F`, is equal since. The
  other 18 packages of the 14 fixture modules are equal: 3 have no
  test files, and both commands reject discover/badsig's test with the
  wrong signature.
* The ecosystem harness (`make ecosystem`) records each corpus
  package's parity as the manifest's second column (`tests:same`,
  `tests:differ`, `tests:none`, `tests:blocked:REASON` classified as
  the first column, `tests:crash`); docs/ecosystem.md has the counts.

`go test` runs with `-vet=off`, since gbc test does not vet. The
harness found three bugs, each fixed separately with a regression
test: a directory of test files only was rejected (gobyexample's
testing example); the runner of a package main imported `os`
unaliased, which clashed with a package-level `os`
(testdata/gosrc/constraints); and the translator crashed on a method
with an unnamed `[]byte` parameter and two results
(testdata/gotest/unnamed, from `x/mod/sumdb/note`). The gap it left,
a module required only by tests (`tests:blocked:resolve`: the graph
came from `go list -deps` without `-test`), is fixed for `gbc test`
only (c004b96, the human's decision): `gomod.WithTests` adds `-test`
for the test mirror's module; `gbc build`, `run` and `check` keep the
graph of the non-test packages (testdata/gotest/testdep).

## Summary contents (M49 T1, 2026-12-04, for review)

Inventory of what the module analysis (0031: one fixed point over every
local package, `t.funcList` and `t.files` module-wide) lets cross a
package boundary. A **summary** (M49) must carry every *downward* fact:
something package A decides that its importers read. An *upward* fact
(an importer B changes what A's translation is) cannot be in A's
summary when A is analysed first; each needs a rule: freeze A's answer
from A alone (possibly more conservative), require a directive, or
report the conflict at B. Only exported names can carry an upward fact,
since B cannot name A's unexported objects.

Downward (into the summary):

| Fact | Where today | Summary content |
|---|---|---|
| parameter and receiver modes | `t.modes`, `t.pins` (modes.go, pins.go) | mode per parameter of every exported function and method (and unexported methods reachable through exported interfaces) |
| functions used as values keep Go's modes | `t.valueFuncs` (translate.go) | a flag per function |
| interface method mutability | `t.ifaceMut`, `//gbc:mut` (ifacemut.go; M48 T12 made it package-local) | `mut` per interface method |
| result borrows | `t.lifeResults`, `t.refFuncs`, `t.idxFuncs`, `t.resultDirs` (lifetimes.go, refresults.go, indexres.go, resultborrows.go) | which parameter each result borrows, `ref`/`mut`/`view` form |
| lifetime structs | `t.borrowStructs`, `t.borrowsDir`, `t.borrowCtors` (lifetimes.go, borrowsdir.go) | the struct's lifetime parameter, borrowing fields, constructor signatures |
| shared, shared sync and weak types | `t.rcTypes`, `t.syncTypes`, `t.weakFields` (rc.go, shared.go, weak.go) | per type: `rc[cell]`, `arc[mutex]`; weak fields |
| guarded fields and mutex grouping | `t.mutexes`, `t.guardedBy`, `t.guardsDir` (mutex.go, guards.go) | per struct: mutex field, guarded fields, generated guard type name |
| globals (atomic, init-once, read-only) | `t.atomics`, `t.inits` (globals.go) | per exported package variable: its plan |
| closers | `t.closers` (closer.go) | per type: destructor and hidden flag |
| relock graph of sync types | `t.relock` (relock.go) | per function: the sync types it may lock |
| unsupported functions | `t.unsupportedFns` (unsupported.go) | per function: the reason |
| generated type names | `t.typeNames`, `t.freshNames` | names exported types' guard structs got |

Upward (an importer changes the imported package). Interface modes,
function values, index-result writes, `-rc` and globals were traced in
the code (the planner reads every package's uses); the
result form is from the T13 notes above; mutex grouping and borrowing
structs follow from the planners scanning `t.files` module-wide and
are to be confirmed by a fixture in T3:

| Fact | Mechanism | Example |
|---|---|---|
| interface parameter modes | `unifyMethods` joins the parameter modes of every implementation of an interface method, in any package | `B.Impl.Put(xs)` writes `xs`, so `A.Impl.Put`'s `xs` widens to `mutview` |
| functions used as values | `valueFuncs` is set wherever `A.F` is used unapplied | B passes `A.F` as a callback: `A.F` keeps Go's owned modes |
| writes through index results | `idxWrites` (indexres.go): a caller that writes through a result making the callee's slice parameter `mut` | B writes `*A.At(xs, i)`: `A.At`'s `xs` becomes `mutview` |
| `ref` or `mut` result form | result borrows lower to `ref` when no caller writes through the result | B writes through `inv.At(i)`: the result becomes `mut[Item]` |
| `-rc` repairs | `markRC` marks the declaring package's type from any aliasing site | B aliases `*A.Item`: `Item` becomes `rc[cell[Item]]` in A |
| exported globals | `planGlobals` counts writes from every package (`t.uses`) | B increments `A.Counter`: A's plan becomes atomic |
| mutex grouping of exported fields | `planMutexes` scans lock regions in every file | B locks `a.Mu` and writes `a.Hits`: `Hits` becomes guarded |
| borrowing struct inference | `planBorrowStructs` takes stores from every file | B stores a borrowed slice in exported `A.Doc.Src` |

Already package-local: interface mutability (M48 T12), pins (`//gbc:param`
fixes the mode against all callers), `//gbc:shared`/`weak`/`guards`/
`borrows`/`result` directives (decided at the declaration).

Proposed rules for M49 (decision needed, T1 review):
1. Interface parameter modes: unify only implementations in the
   interface's package; another package's implementation must fit the
   interface's modes (an error naming the method otherwise), like
   `//gbc:mut` for receivers.
2. Function values, index-result writes, `ref`/`mut` result form,
   globals, mutex grouping, borrowing structs: decided from A alone
   (conservatively where needed: `mut` results when an exported
   accessor's result is a pointer, atomic only for A's own writes, and a
   B write to an A global that A's plan made read-only is an error at
   B). A `//gbc:` directive in A overrides.
3. `-rc`: an aliasing site in B that needs `A.T` shared is an error at
   B suggesting `//gbc:shared` on `A.T` (the M48 T4 suggestion), not a
   change to A.
Each is a weakening of today's results; the fixtures that change are
listed by T3 ("translate identically to the whole-program analysis").

## Implementation notes (M49)

The human accepted the inventory above and its three rules on
2026-12-04.

### Summary format (T2, 2026-12-04)

`translate.Summary` (`internal/translate/summary.go`) is one package's
summary: what its importers read. `Result.Summaries` holds one per
translated package.

* **Contents.** Each summary holds:
  * the exported functions and methods (of exported types), keyed `F`
    or `T.M`, with their lowered GBC signature, and two flags: used as
    a function value, and the `//gbc:unsupported` reason;
  * the exported types, with their GBC declaration, sharing
    (`rc`/`sync`) and closer flag;
  * the exported variables, with their type and atomic plan;
  * the mutating interface methods.

  Signatures are taken from the lowered GBC, since that is what an
  importer's lowered code must agree with. Unexported names are left
  out (rule 2: nothing unexported crosses a package).
* **Encoding.** Indented JSON, every list sorted, with `version`
  (`SummaryVersion`) and `hash`: the hex SHA-256 of the encoding with
  the hash empty. `DecodeSummary` rejects another version and a hash
  mismatch.

Tests:
* `TestSummaryRoundTrip` translates every module fixture twice and
  requires:
  * identical bytes from the two translations;
  * a decode and re-encode that gives the same bytes;
  * a changed signature to fail the hash check;
  * version 0 to be refused.
* `TestSummaryContents` checks the entries of a small library.

### Bottom-up driver and the rules (T3, 2026-12-04)

`translate.BottomUp` (`internal/translate/bottomup.go`) analyses a
program's packages one at a time, in dependency order. Each analysis
covers the package and its local imports:
* the imports' Go sources are still type-checked and lowered, since the
  GBC check needs their code;
* the imports' modes are pinned from their summaries (`FuncSummary.Modes`,
  `NAME=MODE` as in `//gbc:param`; summary version 2);
* if the analysis would change an import's summary, that is reported as
  an internal error naming the entry ("the analysis of this package
  changes package P's summary").

Diagnostics are reported once each. Skipping the imports' analysis
altogether is left to the cache and scale tasks.

The rules, as implemented:
* **Function values** (rule 2, `valuefuncs.go`). A function keeps Go's
  owned modes only when its own package uses it as a value. Another
  package's value use of a function that borrows a parameter is an
  error at the use, suggesting `//gbc:param NAME=own` on the function:
  "text.Shout is used as a function value, but package text borrows its
  parameter s (ref); add //gbc:param s=own above text.go:8 so it takes
  Go's owned parameters".
* **`-rc`** (rule 3, `rc.go`). Only aliasing in a type's own package
  makes it `rc[cell[T]]`. An importer's aliasing keeps the move error,
  whose suggestion is `//gbc:shared` on the type.
* **Borrowing structs** (rule 2, `lifetimes.go`). Only stores in the
  struct's package count, unless the struct is marked `//gbc:borrows`.
  A `//gbc:borrows` struct whose exported field importers may set
  borrows even if its own package stores nothing.
* **Pointer results** (rule 2, `resultWritten`). Only writes in the
  function's package count. A pointer result of exported API (an
  exported function, or a method of an exported type, outside package
  `main`) is conservatively `mut`, so its slice parameter becomes
  `mutview`.
* **Globals and mutex grouping.** Already package-local:
  * a write from another package to a read-only global is an error at
    the write;
  * mutex grouping of exported fields gives the same lowering either
    way.
* **Interface parameter modes** (rule 1). Implemented in T4, below.

Fixtures that changed, each now carrying the directive the rule asks
for:
* `funcvals` (`//gbc:param s=own` on Shout and Whisper);
* `rcshare` (`//gbc:shared` on Account);
* `borrowstruct` (`//gbc:borrows` on Lexer).

New fixtures:
* `ptrresult`;
* the fail fixtures `fail/funcvalue` and `fail/rcforeign`.

`TestBottomUp` translates every module fixture, run and fail, both
ways. It requires the same lowered bytes, summaries and errors.
`TestBottomUpReadsSummaries` checks two things:
* a changed mode in an import's summary changes the importer's lowered
  call;
* a summary the import's analysis does not reproduce is reported.

### Cross-package interfaces (T4, 2026-12-04)

Receiver mutability has been package-local since M48 T12: another
package's mutating implementation is an error suggesting `//gbc:mut`.
T4 makes the parameter modes of a module interface's methods
package-local too (rule 1, `unifyMethods`):
* **Mode source.** A method's parameter modes are joined only from the
  implementations in the interface's package. With no such
  implementation, the parameters keep Go's owned modes. The standard
  library's interfaces are unchanged: all implementations are joined,
  and io.Reader and io.Writer keep their fixed shapes.
* **Other packages.** An implementation in another package is pinned to
  the interface's modes. If its body needs more (it writes a `view`
  parameter, say), that is an error at the implementation: "(*Zero).Put
  needs its parameter xs as mutview, but Sink.Put (sink/sink.go:6)
  takes it as view; add //gbc:param xs=mutview above sink.go:6".
* **Override.** `//gbc:param NAME=MODE` now applies to interface
  methods, which accepts the rule's "a directive in A overrides". Every
  implementation takes the pinned mode, and so do the interface's
  callers. The method's parameters must be named. In `gbc.hints` it is
  written `method I.M //gbc:param x=MODE`.

Fixtures:
* `ifaceparams` (run): a pinned `mutview` that a read-only implementation
  in the interface's package and a writing one in main share; a
  `//gbc:mut` + `//gbc:param` method with no implementation in its
  package.
* `fail/ifaceparam`: a writing implementation of a `view` parameter.
* `fail/ifaceowned`: no implementation in the interface's package, so
  the caller's buffer moves.
* `ifacemut`: receiver mutability (M48 T12).
* `testdata/gosrc/ifacemut`: an interface whose `string` parameter is
  now owned. Its test expects that, and the program prints what Go
  prints.

### Exported API stability (T5, 2026-12-04)

With `Options.Cache` (`pkgcache.go`), `BottomUp` keys each package's
analysis by what it reads:
* its Go files and the gbc-tagged files beside them;
* the module's `go.mod` and `gbc.hints`;
* its direct imports' summary hashes;
* the tool (`Options.ToolID`) and the flags.

The two kinds of change behave differently:
* **Body-only change.** A change that leaves the package's summary as it
  was re-analyses that package alone. Its importers' keys are
  unchanged, so they come from the cache.
* **Exported mode change.** A body change that changes an exported mode
  changes the summary, and so every importer's key. It is reported
  through `Options.Trace`, which `gbc build -x` prints (T6): "exported
  API of example.com/api/lib changed (Sum: Sum(xs mutview[int]) int,
  was Sum(xs view[int]) int): its importers are analysed again". The
  comparison is with the package's last summary, kept under its own
  key.

`//gbc:param` pins (`gbc translate -pin`) keep a signature from
following its body.

`TestAPIStability` runs cold, warm, body-only change and API change.
It checks which packages were analysed and the report, and compares
each result with a whole-program translation.

### Summary cache (T6, 2026-12-04)

`gbc build` and `gbc run` of Go sources lower through
`translate.BottomUp` whenever a cache directory exists. It runs behind
the lowering cache, which still answers an unchanged build. The
per-package entries live in `summaries/` under the gbc cache directory
(`internal/gosrc/summarycache.go`, each file checksummed, a damaged one
a miss). The key is the one T5 describes, plus the program's
reachability of the package's code (below).

* **Cold.** No summary of the root package yet. One whole-program
  analysis runs and stores every package's entry under the key a
  package-by-package analysis computes. That costs no more than before
  (`docs/performance.md`).
* **Warm.** Every unchanged package is a cache hit. `-x` prints
  `summary cache hit P`, `analysed P` and the exported API changes.

Program-level facts (`reach.go`). Reachability pruning of dependencies
(M50 T8) and the call chains that diagnostics name (M48 T16, M50 T9)
come from the whole program, not from one package. `BottomUp` first
type-checks the whole program once, without inference, and records
every reached body's chain. Each package's analysis seeds its
reachability walks with that record: a body the program does not reach
is not walked, a reached body's chain is the program's, and names are
qualified relative to the program's root package.

Implementations that cannot see their interface. Go's interfaces are
structural: `counter.Counter` may implement `store.Store` without
importing `store`. Its package's analysis cannot know the interface,
so its methods keep the modes its own package infers (rule 2). Only an
implementation whose package imports the interface's package is pinned
to the interface's modes (T4). Otherwise a mismatch is an error at the
first conversion of the type to the interface, suggesting a pin on the
implementation: "c is used as store.Store, but (*Counter).Add takes its
parameter name as ref and Store.Add (store/store.go:7) takes it as own;
add //gbc:param name=own above counter.go:8" (`fail/ifaceunseen`). The
gosrc `ifacemut` fixture pins `Store.Add`'s `name` instead.

Tests:
* `TestSummaryCache` (internal/gosrc): cold and warm builds lower the
  same bytes as each other and as the whole-program translation, and
  print what Go prints. The warm build analyses nothing, and damaged
  entries are misses.
* `TestBottomUp` now also covers the `testdata/gosrc` fixtures: twins,
  gbc-tagged files, pruning and unsupported code.

### Standard library summaries (T7, 2026-12-04)

GBC's standard library is written in GBC, so its summaries are read
from its sources, not inferred. `translate.StdSummaries`
(`stdsummary.go`) builds one per package the translator lowers calls
into:
* `Funcs`: every exported function and method, including methods of
  unexported types, whose values functions return. Each has its GBC
  signature and its positional modes.
* `Types`: the exported types.

`FuncSummary` gained `Params` and `Recv` (summary version 3).
`Params` holds every parameter's mode in order, with `ownfunc` for an
owning closure `*func(...)`; `Recv` holds the receiver's. A module's
summaries carry them too.

`stdsig.go`'s call-mode table is built from these summaries; the ad hoc
reader is gone. `TestStdSummaries` checks three things:
* the summaries are deterministic and round-trip;
* the table equals, entry for entry, what the previous reader gave (kept
  in the test as the oracle);
* the translate goldens are unchanged.

`io/fs`, `path` and `path/filepath` joined the summarized packages in
M53 T4.
Before, a Go call such as `path.Clean(p)` or `filepath.Base(p)` was
lowered as though the parameter were owned, so `p` was cloned into a
`ref[string]` parameter and the lowering was rejected.

### Parallel analysis (T8, 2026-12-04)

`BottomUp` analyses packages concurrently. A package starts once its
imports' summaries are ready, and at most `Options.Jobs` packages run
at once (0: `$GBC_JOBS`, or the number of CPUs, as for C compilation).
Each analysis is an independent translator; the cache is locked.
Lowered files, summaries, diagnostics, `Analysed` and the `-x` lines
are put together in dependency order afterwards, so the result does
not depend on the schedule.

`TestBottomUpJobs` translates every bottom-up fixture with 1 and 8
jobs, without a cache and package by package with one. It requires
identical output, and passes under `-race`. A cold build with a cache
is one whole-program analysis (T6), so parallelism applies to
uncached runs and to warm builds that re-analyse several packages.

### Scale benchmark (T9, 2026-12-04)

`make scale` times `gbc check` on a generated 201-package module
(docs/performance.md). A warm check costs about a third of a
whole-program translation and an edit re-analyses one package (three
for an API change at the bottom). The remaining cost is that a package
analysed alone still type-checks and lowers its import closure: the
top layer costs most, and an uncached package-by-package run is about
30× the whole program. Lowering a package against its imports'
summaries and lowered files alone would remove that; it is not needed
while the cold build seeds the cache.

### Limits of the per-package analysis

* Pruning of unreachable code and "unsupported code reached from main"
  are program-level facts. A reach-only pre-pass computes them once and
  each package's cache key includes its part (T6).
* An implementation in a package that does not import the interface's
  package keeps its own modes; a mismatch is an error at the first
  conversion, fixed with `//gbc:param` on the interface method (T6).
* Exported pointer results outside main are conservatively mutable,
  and borrowing structs need their stores in their own package or
  `//gbc:borrows` (T3).

## Unresolved questions

Q1-Q7, Q9 and Q10 were answered in the 2026-12-02 review (table at the
top). Closed at the M49 and M50 close-outs (2026-12-04):

8. Module dependencies need packages' inferred signatures before their
   importers: per-package mode summaries, cached (M49). Answered: yes,
   under rules 1-3, with the limits listed in "Implementation notes
   (M49)"; all module fixtures translate identically bottom-up.
11. Hints file syntax details: settled by M50 T5 (`gbc.hints`, see
   docs/directives.md "Dependencies: `gbc.hints`").

Still open: untagged GBC syntax as an error by default (M53 T7 step 2;
opt-in with `-strict`), and the directive gaps queued as M55-M60.

Answered in the second review (2026-12-02): the checker's own fixtures are
converted to Go + directives, with new directives for anything not yet
expressible (M53); untagged GBC syntax warns first, then errors; the 39
`// gocompat` fixtures stay on the GBC path until M53; lowering errors
show the inferred GBC form only with `-explain`; Go by Example copies get
directives in place; `gbc test` covers benchmarks, `t.Parallel`, fuzz
seeds, `fstest` and `iotest` (M52).
