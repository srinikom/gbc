# Progress: M39-time-and-timers

## Current State  (rewritten each session)
- **Closed 2026-11-22** (planning session, close-out): all tasks done (T1-T7); milestone acceptance met except the recorded deviation (Go by Example time and time-formatting-parsing are `shape`, not `ok`: both print the clock; a plan change row is proposed below for the human); retrospective in the plan; plan moved to `plans/done/`.
- T5 findings: (1) comma-ok `&m[k]` in a closure in a return statement fixed as maintenance (bee9864); (3) borrowed-interface Sync gap fixed as maintenance (92ec7bc, option A; option B queued as M44); (2) not fixed: a named type is not assignable to an unnamed type with the same underlying type (Go's general assignability rule, e.g. `context.CancelFunc` to `*func()`); needs a planning decision.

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
- 2026-11-22 T7: the clone function of a cloneable interface is an extra method-table slot, not a gbc_type field (0039 implementation notes): only types that meet a cloneable interface get one.
- 2026-11-22 T5: Value returns ref[any] (values stay in the shared node); Cause/AfterFunc borrow the context, With* take the parent; program-given causes are shared as arc[error] and returned wrapped (errors cannot be copied); keys compare through gbc_type.eq (basic types, empty structs). Recorded in 0035 implementation notes.
- 2026-11-22: owned interfaces now require Sync dynamic values (fix bd23145), which context values rely on.
- 2026-11-22 (close-out): closed at the human's request (approved 2026-11-22).

## Proposed AGENTS.md changes  (human reviews, then edits)
- Plan acceptance for Go by Example entries that print `time.Now()` (or other clock/random output) should ask for `shape`, not `ok`; check an example's output for clock values when writing acceptance.

## Plan change requests
- 2026-11-22 (close-out, for the human): add a "Plan changes" row accepting Go by Example time and time-formatting-parsing as `shape` instead of `ok` (milestone acceptance and T6): both print `time.Now()`. Approved by the human 2026-12-03 (row added).

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Sessions: 2026-11-21 to 2026-11-22, implementation (compacted)
- T1 zones (e7cb443), T2 calendar/String/Format (6cb7427), T3 Parse (3030ec9), T4 timers in the scheduler (c5971a0). T5 stopped on a decision (interface values cannot be cloned); planning (human) chose cloneable interfaces, T7 added (b1257e8). T7 cloneable interfaces (1951392); T5 context (178bdcd), with maintenance fix bd23145; T6 translator mappings, Go by Example, docs, checks and FuzzTranslate 120 s (d41bad8).
- Maintenance from T5 findings: 92ec7bc (borrowed interfaces, option A), bee9864 (comma-ok in a returned closure).

### Session: 2026-11-22, planning (close-out)
- Retrospective written into the plan; status done, shipped 2026-11-22; plan and tasks moved to plans/done/. Deviation (time, time-formatting-parsing `shape`) recorded; plan change row proposed for the human. Follow-up needing planning: Go assignability between named and unnamed types with identical underlying types.
