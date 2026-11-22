# Progress: M39-time-and-timers

## Current State  (rewritten each session)
- T1 done (e7cb443: zones, Go's Time representation). Next: T2 (Time.String, calendar differential tests; Go by Example time is `wrong` until then).

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 T1: decision 2 settled as interned locations: Location is a Copy handle (struct{id int32}) into a never-shrunk rwmutex table; Time stays Copy; GBC spells *time.Location as time.Location (translator maps it in T6). Measurements in 0035.
- 2026-11-21 T1: LoadLocation dedupes by name and FixedZone by (name, offset), so the table holds each zone once.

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
