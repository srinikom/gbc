# Progress: M39-time-and-timers

## Current State  (rewritten each session)
- T1-T4 done (e7cb443, 6cb7427, 3030ec9, c5971a0). **T5 blocked: decision needed** (below, Blockers). T6 depends on T5.

## Blockers
- **T5 decision needed (context, 0035 decision 6).** The accepted design makes `context.Context` an interface and has programs pass contexts with `clone(ctx)`. GBC cannot clone interface values (`types.Cloneable` is false for `Iface`: the dynamic type is unknown statically), so `clone(ctx)` does not compile. Options:
  - **A. Cloneable interfaces** (new semantics, needs a proposal): a vtable clone entry; `clone(x)` on an interface type allowed when the interface embeds a marker (e.g. a `Clone()` method, or a `cloneable` constraint) that every implementation must provide; the translator's clone insertion works unchanged. Keeps user-defined Context implementations.
  - **B. Context as a concrete handle type** (`type Context struct{ n arc[node] }` with the four methods): `clone(ctx)` works today (arc); user code that implements its own Context type (rare) is rejected by the translator. Smaller; changes decision 6's wording only.
  - Recommendation: B for M39 (programs only consume contexts; the corpus has no custom Context), with A queued as a general feature if other interfaces need cloning.

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 T1: decision 2 settled as interned locations: Location is a Copy handle (struct{id int32}) into a never-shrunk rwmutex table; Time stays Copy; GBC spells *time.Location as time.Location (translator maps it in T6). Measurements in 0035.
- 2026-11-21 T1: LoadLocation dedupes by name and FixedZone by (name, offset), so the table holds each zone once.
- 2026-11-21 T2: fmt's %#v uses GoString() (Go's GoStringer) so Time prints as time.Date(...). fmt still calls String/Error/GoString on values in unexported struct fields, where Go prints their fields (a pre-existing deviation, now in limitations.md); the translator rejects printing a time.Time there.
- 2026-11-21 T2: make test and make sanitize get -timeout 30m: the driver suite takes about 10 minutes, past go test's default.
- 2026-11-21 T3: Parse with a zone abbreviation or offset that is not the location's interns a FixedZone, so the zone table grows with distinct (abbreviation, offset) pairs in parsed input (limitations.md); Go collects them. A collectible zone table would need counted handles (the design 0035 decision 2 rejected); revisit if a server parses untrusted times (M34).
- 2026-11-21 T4 design note: one goroutine per timer was considered and rejected: gbc_quiesce waits for every goroutine to block, so a sleeping ticker goroutine delays exit under -leakcheck, and Stop could not wake it. Decision 4's runtime timer entries are needed.
- 2026-11-21 T4: one-shot firing protocol: a firing pins the channel under gbc_tmu, sends under the channel lock only if the timer's sequence number is unchanged and marks itself done there; Stop reports an in-flight firing only if it has not sent yet (Go: Stop after the value was received returns false). Found by make check under load: Stop right after <-t.C returned true.
- 2026-11-21 T4: frees made by the timer thread or a worker's scheduler context are added to the global counters after each firing batch (those contexts never exit, so their counts were lost: a 2-allocation "leak" under ASan in threads mode).
- 2026-11-21 T4: externs may take an owning *func() (moved into the runtime) and return a channel handle: the smallest widening that lets the runtime own AfterFunc closures and timer channels (0014 "Extern ABI").

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-11-21, implementation (agent)
- T1: TZif reader, zones, Go's Time representation; TestStdDifferentialZones and time_zones fixture match Go; Go by Example switch flipped to ok, time to wrong (T2).
- T2: format.go (Format, layout constants), String with the monotonic suffix, GoString, %#v GoStringer in codegen; TestStdDifferentialCalendar; time_monotonic fixture; Go by Example time/epoch shape; Makefile test timeout 30m.
- T3: parse.go (Parse, ParseInLocation, ParseError, ParseDuration); TestStdDifferentialFormat; FuzzTimeParse 120 s clean; Go by Example time-formatting-parsing shape (3030ec9).
- T4: runtime timer heap entries for timers/tickers/After/Tick/AfterFunc, timer thread under -sched=threads, deadlock accounting, collection with the channel; time_timers, time_timer_deadlock, time_after_deadlock; Go by Example timeouts ok, rate-limiting shape (c5971a0).
- T5: stopped before starting: decision needed (Blockers): interface values cannot be cloned, which 0035 decision 6 assumes.
