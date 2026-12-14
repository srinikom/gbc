# Progress: M69-complex-numbers

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): full test suite green at d5468b9; plan in plans/done/ with a retrospective.

- Plan approved 2026-12-05 under the human's delegation; design 0053 accepted (delegated).
- T1 done (language core: checker, codegen, runtime; GBC-syntax fixtures).
- T2 done (Go input fixtures, arithmetic differential test).
- T3 done (fmt differential test and fixture; the formatting itself landed in T1).
- T4 done (strconv FormatComplex/ParseComplex, differential test, fuzz target).
- T5 done (math/cmplx and the math functions it needs, lowered from Go's source; differential test).
- T6 done (docs, stdcov). All tasks done; close-out (retrospective, move to done) is for a planning session. Full make check: coordinator, on merge.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): complex64 left out: GBC has no float32 and real(complex64) is a float32 (0053 decision 2). This deviates from the human's review, which listed both types; reported for the human.
- 2026-12-05 (planning, delegated): multiplication by Go's formula in a runtime inline, not C's Annex G `*` (GCC's __muldc3 recovers infinities where Go yields NaN).
- 2026-12-05 (planning, delegated): the math functions math/cmplx needs are libm externs like the rest of GBC's math; finite results compared within a few ulps in the differential test.

- 2026-12-05 (T1, implementer): print/println of complex values use GBC's existing float print format (Go before 1.25: +1.500000e+000); Go 1.25+ prints shortest 'g' (strconv.AppendComplex). Floats already differ the same way; recorded as a limitation in T6.
- 2026-12-05 (T1, implementer): float32 and complex64 get a 'not supported by GBC' diagnostic (category unsupported) instead of 'undefined type', in GBC syntax and Go input.
- 2026-12-05 (T5, implementer, plan change approved under delegation): Sinh, Cosh, Tanh, Asinh, Acosh, Atanh, Log1p, Expm1 lowered from Go's source instead of libm externs: libm's sinh(710) is finite where Go's is +Inf, and Go's Log1p/Expm1 are self-contained (bit-exact). Sincos is Sin(x), Cos(x).
- 2026-12-05 (T5, implementer): the cmplx differential test compares finite results within 1e-12 relative to the larger of the part and the result's (or arguments') magnitude; libm's last-bit differences are amplified by math/cmplx (Tan(pi/2): 11 ulps; a part of Asin(-745+0.5i): ~230 ulps). Special values compared exactly.
- 2026-12-05 (human): float32 and complex64 queued as M88-float32-complex64 (M69 shipped complex128 only).

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-05 (T5): hyperbolic functions, Log1p, Expm1 from Go's source instead of libm externs; approved under delegation, row in the plan's Plan changes table.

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
- T5: math/cmplx (Go's source, unchanged) and math's hyperbolic functions, Log1p, Expm1 (Go's source; expm1.go types one shifted constant) lowered; Sincos; TestComplexDifferentialCmplx (7442 lines, 76% bit-identical, rest within 1e-12); testdata/run/cmplx (gocompat); sanitize ok. Bug found, not fixed: GBC's checker gives an untyped constant in a non-constant shift type int instead of its context's type (Go: `0x3ff0000000000000 - (0x20000000000000 >> uint(k))` passed as uint64).
- T6: limitations, gbc_vs_go, README, testing counts, 0038 note, 0053 Status implemented; stdcov regenerated (in T5).
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
