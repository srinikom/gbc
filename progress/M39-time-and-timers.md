# Progress: M39-time-and-timers

## Current State  (rewritten each session)
- T1 (e7cb443), T2 (6cb7427), T3 (3030ec9) done. Next: T4 (channel timers in the runtime): timer entries in the user-space scheduler's heap fired by workers, a timer thread under -sched=threads, armed timers counted live for deadlock detection and excluded from gbc_quiesce. The Time a timer sends is computed in C (startNano moves into the runtime).

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 T1: decision 2 settled as interned locations: Location is a Copy handle (struct{id int32}) into a never-shrunk rwmutex table; Time stays Copy; GBC spells *time.Location as time.Location (translator maps it in T6). Measurements in 0035.
- 2026-11-21 T1: LoadLocation dedupes by name and FixedZone by (name, offset), so the table holds each zone once.
- 2026-11-21 T2: fmt's %#v uses GoString() (Go's GoStringer) so Time prints as time.Date(...). fmt still calls String/Error/GoString on values in unexported struct fields, where Go prints their fields (a pre-existing deviation, now in limitations.md); the translator rejects printing a time.Time there.
- 2026-11-21 T2: make test and make sanitize get -timeout 30m: the driver suite takes about 10 minutes, past go test's default.
- 2026-11-21 T3: Parse with a zone abbreviation or offset that is not the location's interns a FixedZone, so the zone table grows with distinct (abbreviation, offset) pairs in parsed input (limitations.md); Go collects them. A collectible zone table would need counted handles (the design 0035 decision 2 rejected); revisit if a server parses untrusted times (M34).
- 2026-11-21 T4 design note: one goroutine per timer was considered and rejected: gbc_quiesce waits for every goroutine to block, so a sleeping ticker goroutine delays exit under -leakcheck, and Stop could not wake it. Decision 4's runtime timer entries are needed.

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
