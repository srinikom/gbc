# Agent instructions: GBC

## Project purpose

Build an experimental compiler for Go language with Rust-style
ownership and borrow checking, deterministic resource cleanup, and no tracing
garbage collector. Use Go as the default compiler implementation language unless
the repository establishes another choice.

This is a sample policy for a new project. The architecture and directory names
below are suggested conventions, not claims about existing implementation.

## Language and compatibility goals

- Preserve familiar Go syntax, packages, interfaces, and tooling where practical.
- Prioritize sound memory safety over compatibility with ordinary Go programs.
  Do not claim drop-in Go compatibility: aliases, escapes, closures, goroutines,
  and standard-library dependencies can require different semantics.
- Treat ownership syntax, lifetime annotations, and supported Go features as
  language-design decisions. Record a proposal and examples before introducing
  or changing user-visible semantics.
- Keep the implementation host separate from the target runtime. A compiler
  written in Go may use the host GC; compiled programs must not depend on it.

## Ownership and borrowing requirements

- Every owned resource has one owner. Assignment and argument passing move
  non-copyable values unless an explicit borrow or clone is requested.
- Define which types are implicitly copyable. Do not copy an owning pointer,
  slice, map, closure, or aggregate merely because its representation is small.
- Allow multiple shared borrows or one exclusive mutable borrow. Enforce this
  rule for overlapping memory locations, including projections and reborrows.
- Shared borrows do not permit mutation unless a specifically designed, sound
  interior-mutability abstraction provides it.
- Reject use after move, use after free, dangling references, double cleanup,
  and conflicting borrows at compile time in safe code.
- Prefer non-lexical borrow lifetimes determined by control-flow liveness.
  Model branches, loops, early returns, and joins explicitly.
- Check references returned from functions and stored in aggregates against
  the lifetimes of their referents. A reference cannot outlive its owner.
- Track initialization, partial moves, and reassignment so cleanup applies only
  to initialized, still-owned values. Specify aggregate move restrictions when
  user-defined destructors are introduced.
- Treat escape analysis as an allocation-placement optimization, not a
  substitute for ownership or lifetime checking.
- Keep unsafe operations explicit and narrowly scoped. Document their safety
  obligations; unsafe code must not silently weaken checks for safe callers.

## Memory management and runtime

- Use deterministic destruction and explicit allocation/deallocation; no hidden
  tracing GC or fallback to the Go runtime in generated programs.
- Specify cleanup order and insert cleanup on every supported exit path,
  including early returns and error paths. Define panic behavior explicitly:
  unwinding needs cleanup; aborting does not promise destructors run.
- Prefer stack allocation where lifetimes permit it. Heap allocation remains
  valid when ownership and deallocation are well defined.
- Do not silently introduce reference counting. If shared ownership is added,
  make its cost, cycle behavior, and thread-safety contract explicit.
- Design strings, slices, maps, interfaces, closures, and channel storage around
  clear ownership rules. Document backing-store lifetimes and invalidation on
  growth, mutation, or relocation.
- Audit target libraries, allocator dependencies, and linking for accidental
  dependence on a GC-managed runtime.
- Never bypass a borrow-checker rejection by leaking memory, disabling cleanup,
  or emitting unchecked pointer operations in safe code.

## Go-specific design constraints

- Specify how address-taking, slice aliases, interface boxing, method receivers,
  closure capture, and deferred calls interact with moves and borrows.
- Do not enable goroutines or channels until ownership transfer and shared
  access rules are defined. Borrowed data must outlive every concurrent user.
- Model cross-thread transfer and sharing permissions explicitly, similar in
  purpose to Rust's `Send` and `Sync`; avoid assuming all Go values qualify.
- Define how `defer`, panic, and destruction interact so resources are released
  in a predictable order without duplicate cleanup.
- Reject unsupported reflection, `unsafe`, cgo, finalizers, and GC-dependent
  library features with actionable diagnostics rather than incorrect codegen.

## Suggested compiler architecture

Keep distinct phases with documented input/output invariants:

1. Lex and parse source into an AST with source spans.
2. Resolve names and types, including ownership-relevant type properties.
3. Lower to a typed intermediate representation with explicit control flow,
   places, moves, borrows, and initialization state.
4. Perform move analysis, lifetime inference, and borrow checking.
5. Elaborate destruction and cleanup according to the checked ownership model.
6. Optimize and generate code without invalidating lifetime or cleanup rules.
7. Link only the target runtime facilities required by the program.

Possible layout:

```text
cmd/gbc/                 Compiler CLI
internal/frontend/       Lexer, parser, source spans
internal/types/          Type checking and ownership properties
internal/ir/             Typed IR and control-flow representation
internal/borrow/         Move, lifetime, and alias checking
internal/codegen/        Lowering and backend integration
runtime/                 Target allocator and runtime support
testdata/                Accepted/rejected source fixtures
docs/design/             Semantics, proposals, and implementation decisions
```

Use stable IDs for IR entities and deterministic traversal where diagnostics or
output depend on order. Keep analysis state scoped to a compilation. Avoid
premature backend coupling in the borrow checker.

## Diagnostics

- Explain which operation failed and why, with source spans for the move,
  conflicting borrow, or owner whose lifetime is too short.
- Prefer user-facing language such as "cannot use value after it was moved"
  over internal IR terminology.
- Offer fixes only when they preserve semantics; do not recommend cloning or
  extending a lifetime when that operation is unavailable or unsound.
- Keep diagnostic output stable enough for regression tests.

## Development workflow

- Inspect existing code, tests, and nested `AGENTS.md` files before editing.
- Make focused changes. Separate semantic changes from unrelated refactors.
- For language changes, document accepted and rejected examples, ownership
  invariants, compatibility impact, and unresolved questions.
- When semantics are undecided, state the decision needed. Do not silently
  choose a permissive rule that risks memory unsafety.
- Prefer standard Go packages for compiler implementation. Justify dependencies
  that add runtime, build, or portability requirements.
- Format changed Go files with `gofmt`. Once a Go module exists, run relevant
  tests, `go test ./...`, and `go vet ./...`; use repository-specific commands
  when documented. Do not claim commands passed if they could not run.
- Report what changed, how it was verified, and any remaining limitations.
- Git commit often
- Come up with PLAN.md and PROGRESS.md to track milestones.

## Verification requirements

- Pair ownership features with compile-pass and compile-fail fixtures. Assert
  the expected diagnostic category and relevant source locations for failures.
- Cover moves, shared/exclusive borrows, reborrows, returned references, partial
  initialization, aggregate fields, slice aliases, closures, branches, and loops.
- Test cleanup with observable allocation/destruction counters across normal
  returns, early exits, and the supported panic strategy.
- Use runtime memory instrumentation or sanitizers when supported by the target
  backend to detect invalid accesses, double frees, and unintended leaks.
- Test concurrency transfer and sharing rules before enabling concurrency.
- Verify generated artifacts and dependencies do not require a tracing GC.
- Fuzz parsers and analysis passes when useful; malformed input must produce
  diagnostics instead of compiler crashes or invalid generated code.
- Treat benchmarks as performance evidence, never as proof of memory safety.

## Tests
- Make sure to generate good set of Golang examples for testing both unit tests
  and intergration tests.
- Keep track of performance.

## Completion criteria

A feature is complete when its semantics are documented, accepted programs run
correctly, unsafe programs are rejected with useful diagnostics, cleanup behavior
is verified, and relevant checks pass. Document unsupported cases explicitly.
