# Progress: M91-translator-corpus-gaps-3

## Current State  (rewritten each session)
**Closed 2026-12-06** (close-out under the human's delegation): all tasks done except T7 (moved to M93); full check and sanitize green on 0371f4db; plan in plans/done/ with a retrospective.

- Plan approved 2026-12-06 under the human's delegation (0066, tasks T1-T11).
- **T1 committed** (re-slicing up to capacity, `M91-translator-corpus-gaps-3/T1`): the coordinator can merge it early for M73. `nat.make`'s `return z[:n]` and `z = z[:n]` translate for plain element types; stdlib re-lowered (20 files).
- T2 (exact-clone appends), T3 (deferred method at exit), T5 (nil views), T6 (guards in literals, nested //gbc:take) committed.
- Corpus measured after T6 (not written to the manifest): distinct error lines 588 -> 580; dirhash still blocked (DefaultHash function-typed global: decision needed; *os.File as io.ReadCloser; closures capturing borrowed dir/prefix; filepath.Walk (T4); map of *zip.File); go-diff now blocked only by view-vs-slice aliasing (sub-slices passed or returned as owned []T), out of scope.
- Rebased onto main b69b2c78 (T1-T6 new SHAs sent to the coordinator).
- T4 committed (Walk, slices.Clone, WriteString, Reader.WriteTo, ReadAll as Go 1.26); three members moved out by a plan change request.
- T8 committed (blank imports; owning method values of non-variable receivers of basic type).
- T10 committed (map closure calls, goroutine-captured function parameters, //gbc:clone of two moves).
- T9 committed (methods on defined function types).
- T12 committed (function-pointer package-level variables, 0013 amendment).
- T11 committed (corpus re-run, docs/ecosystem.md 'M91 re-run', stdcov, 0066 implemented). All tasks done except T7 (moved to a follow-up plan).
- Next: close-out (planning session, the coordinator): full make check, retrospective, follow-up plans (T7's library borrowing-struct fields; registries of function values via //gbc:registry; T4's remaining members; semver's pointer-parameter functions against a defined function type).

## Decisions  (append-only, one line each)
- 2026-12-06 (planning, delegated): bug list collected from progress M64/M65/M70/M71/M72/M86/M87/M88/M89/M90, the plans' retrospectives and maintenance.md, re-checked on main 8891e8c (plan "Bug list"); ordered corpus blockers first (T1 for M73, then T2-T4), workaround bugs next (T5-T8), larger design items last (T9, T10).
- 2026-12-06 (planning, the human's rule): re-slicing up to capacity is an in-place resize of an owned slice (`s = s[:hi]`, `return s[:hi]` of an owned variable) for element types that own nothing; new slots zeroed; views stay bounded by the length (zeroing through a shared view would be a write); owning element types keep their rejection (0066 decision 1).
- 2026-12-06 (planning, delegated): `append(dst, src...)` clones elements only where the clone is exact (strings and structs/arrays of strings and Copy values), as the repair loop already does for reflect arguments (0066 decision 2).
- 2026-12-06 (T1): only a receiver, or a parameter whose capacity is used, is made owned by a returned `v[:hi]` (a parameter only re-sliced, `tail(xs) = xs[1:]`, stays a borrowed view: translate/refs.go regression); a resize needs the same place on both sides and low bound absent or literal 0; the GBC-syntax error for owning elements is unchanged (the translator's clone repair keys on it).

- 2026-12-06 (T3): the range over z.File by value works when elements are only read; the deferred z.Close() borrowing z until exit was the blocker in that shape, fixed (deferMethodAtExit). dirhash still fails at hash.go:123 because it stores each *zip.File in a map (zfiles[file.Name] = file): a map of borrowed pointers, needs a design (not done).
- 2026-12-06 (T6): guarded fields moved into the mutex's struct in a literal move as copies of their source range (editor.insertCopy + moveOut), so the guard rewrites inside them move too.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-06: **T7 out of M91, to a follow-up plan; drop T7 from T11's deps** — approved under delegation by the coordinator 2026-12-06 (plan's Plan changes row). Analysis for the follow-up plan: Sizing on 069629c9: the shapes need a new borrowing-field kind in translate/lifetimes.go (a field of a *library* borrowing struct, by value or by pointer: `input bufio.Reader` becomes `bufio.Reader[a]` in `Tokenizer[a lifetime]`, its constructor `NewTokenizer[a](r ref[io.Reader, a]) *Tokenizer[a]`, and Go's `*bufio.NewReader(r)` one dereference of GBC's value result), plus analyzeBorrowing recognising a library constructor's result as borrowed data; 0052 has no such field kind today. Corpus payoff is one module: shlex (which has three other blockers: Tokenizer/Lexer pointer conversions at shlex.go:147/154 and a test copy); ulid's shape (bufio.NewReader stored in an io.Reader field) is rejected correctly (a borrowing value in a sendable interface); quotedprintable and csv are stdlib packages already hand-adapted (M70). Repro (shlex's Tokenizer reduced): /tmp/agent-1000/-home-srinik-Projects-Sandbox-gbc-agent/14ff828f-bbed-41e6-a3a3-958fd9cfe0e8/scratchpad/m91/r/shlex.go — `type Tokenizer struct { input bufio.Reader; count int }`, `NewTokenizer(r io.Reader) *Tokenizer { input := bufio.NewReader(r); return &Tokenizer{input: *input} }`, a method calling t.input.ReadString; errors today: 'reference types ... cannot be stored in a struct field unless the struct declares lifetime parameters' and 'invalid indirect of input (type bufio.Reader[a])'. Other 0066 decision 8 shapes for the follow-up: a borrowed interface field passed to an interface parameter as the borrow; a *bufio.Reader field of a //gbc:borrows struct (box of a library borrowing struct, 0052 decision 5 extended to library types).
- 2026-12-06: T12 (function-pointer package-level variables) added under the human's decision, before T11 (approved by the human; plan's Plan changes table).
- 2026-12-06 (T4): move errors.ErrUnsupported, io.MultiWriter and ioutil.Discard == io.Discard out of T4 into a follow-up. ErrUnsupported needs one sentinel identity per program in the compiler's errors prelude; MultiWriter keeps borrowed writers (a borrowing Writer type, design); Discard equality needs ioutil to share io's value. T4 is marked done with the other members.

## Blockers
- Follow-up after M91 (the coordinator's answer, 2026-12-06): registries of function values (crypto.RegisterHash) stay rejected under option (b); //gbc:registry for function values is the route.
- ~~Decision needed (soundness): function-typed package-level variables~~ decided by the human 2026-12-06: option (b), a function-pointer global (task T12, plan change).
- Reflect build-then-store: moved to M92 (queued by the coordinator, the human's decision 2026-12-06).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-06, planning (delegated)
- Corpus baseline on main 8891e8c with diagnostics (25 s, module cache warm): 1255 distinct error lines, 717 in package code. Bug list collected and re-checked with scratch programs. Design 0066 written; plan approved under delegation and moved to plans/active; tasks T1-T11 written.

### Session: 2026-12-06, implementation (T1)
- T1: in-place resize (types, ir, codegen, runtime panic message), translator modes for returned re-slices; run/fail fixtures; stdlib re-lowered (20 min under load); driver std differential + run + gocompat ok (29 min). The M71 flatecore workaround (deflateFast.prev refilled by append) can now be reverted; left as is.

### Session: 2026-12-06, implementation (T2, T3, T5, T6)
- T2, T3, T5, T6 implemented with run/fail fixtures; stdlib re-lowered (no change); translate, types, borrow tests ok; driver fail/gbcsyntax/run/gocompat/pkgs ok (455 s); sanitize on the four new run fixtures ok.

### Session: 2026-12-06, implementation (rebase, T4)
- Rebased onto main b69b2c78 (ROADMAP regenerated, docs/testing.md counts merged; full re-lowering unchanged); translate/types/borrow and driver fixture tests ok.
- T4: library members; T6 follow-up fix (a guarded literal element inside a hoisted literal). TestStdDifferentialSyslog failed once in the full driver run and passed alone (flaky).

### Session: 2026-12-06, implementation (T9, T12)
- Rebased onto main be741109 (only ROADMAP.md conflicts, regenerated). T9 committed (5b4a0ee9). Plan change T12 recorded under the human's decision (0e9f9c80; T11 now depends on T12). T12 committed (9b2a9972): function-pointer globals in the checker (Var.FnPtr), IR shared calls, translator mirror; nil function values rejected too (a missing initializer, nil, an omitted struct function field, a short array literal), found when GBC-syntax fixtures for `var f func()` turned green; translate/fail/func_global_call.go retired into run/fn_globals.go.
- Coordinator's answers: writes past the rule (through the address, from a goroutine) are caught by existing errors (fixture fn_globals_addr.go); registries of function values stay rejected, //gbc:registry for them is a follow-up.
- Flatecore workaround reverted (T1 follow-up). T7 sized and filed as a plan change request (above); not started.
- T12 follow-up (30353fa9): set-once init-filled function globals (semver's constraintOps) and empty containers accepted; found by T11's first corpus run. T11: corpus re-run, ecosystem.md section, stdcov, 0066 Status.
- 2026-12-06 — close-out: plan moved to plans/done/, retrospective written; follow-ups queued as M93 and M94 (coordinator).
