# Progress: M39-time-and-timers

## Current State  (rewritten each session)
- T1 done (e7cb443), T2 done (6cb7427: String, GoString, Format, calendar differential test). Next: T3 (Parse, ParseDuration, Format differential over layouts, fuzz target). Format is already ported (T2 needed it for String).

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-11-21 T1: decision 2 settled as interned locations: Location is a Copy handle (struct{id int32}) into a never-shrunk rwmutex table; Time stays Copy; GBC spells *time.Location as time.Location (translator maps it in T6). Measurements in 0035.
- 2026-11-21 T1: LoadLocation dedupes by name and FixedZone by (name, offset), so the table holds each zone once.
- 2026-11-21 T2: fmt's %#v uses GoString() (Go's GoStringer) so Time prints as time.Date(...). fmt still calls String/Error/GoString on values in unexported struct fields, where Go prints their fields (a pre-existing deviation, now in limitations.md); the translator rejects printing a time.Time there.
- 2026-11-21 T2: make test and make sanitize get -timeout 30m: the driver suite takes about 10 minutes, past go test's default.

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
