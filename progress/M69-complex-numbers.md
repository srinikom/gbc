# Progress: M69-complex-numbers

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; design 0053 accepted (delegated).
- T1 done (language core: checker, codegen, runtime; GBC-syntax fixtures).
- T2 done (Go input fixtures, arithmetic differential test).
- T3 done (fmt differential test and fixture; the formatting itself landed in T1).
- T4 done (strconv FormatComplex/ParseComplex, differential test, fuzz target).
- Next: T5 (math functions, math/cmplx).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): complex64 left out: GBC has no float32 and real(complex64) is a float32 (0053 decision 2). This deviates from the human's review, which listed both types; reported for the human.
- 2026-12-05 (planning, delegated): multiplication by Go's formula in a runtime inline, not C's Annex G `*` (GCC's __muldc3 recovers infinities where Go yields NaN).
- 2026-12-05 (planning, delegated): the math functions math/cmplx needs are libm externs like the rest of GBC's math; finite results compared within a few ulps in the differential test.

- 2026-12-05 (T1, implementer): print/println of complex values use GBC's existing float print format (Go before 1.25: +1.500000e+000); Go 1.25+ prints shortest 'g' (strconv.AppendComplex). Floats already differ the same way; recorded as a limitation in T6.
- 2026-12-05 (T1, implementer): float32 and complex64 get a 'not supported by GBC' diagnostic (category unsupported) instead of 'undefined type', in GBC syntax and Go input.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Read the survey entry, the checker's numeric types, codegen, fmt runtime and strconv; GBC has no float32, so complex64 is deferred. Design 0053 written; plan approved and moved to plans/active; tasks T1-T6 written.

### Session: 2026-12-05, implementation
- T1: complex128 and untyped complex in internal/types, IR builtins, codegen (double _Complex, Go's * and /), runtime helpers, fmt/print hooks, reflect kind; gbcsyntax run/fail fixtures; sanitize ok.
- T2: gocompat run fixtures complex and complex_lib, Go-input fail fixture, translator complex64 fail fixture, arithmetic differential test; no translator change needed.
- T3: fmt differential test over 1428 directives x 8 values (constant and run-time formats), complex_fmt gocompat fixture; sanitize ok.
- T4: strconv FormatComplex/ParseComplex (Go's ctoa/atoc with a readFloat prefix scanner), differential test, FuzzComplexStrconv (126k execs clean); sanitize ok.
