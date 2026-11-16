# stdlib — module rules

Applies to the embedded standard library (`stdlib/_src/`). The root
AGENTS.md still applies.

- Packages are written in GBC. Extern declarations (functions without a body) are allowed only here and must stay narrow (0014, 0015); document each one's ownership contract.
- Behaviour matches Go's: add cases to the differential tests (`internal/driver/stdlib_diff_test.go`) for every new function, and list it in 0014/0015.
- Signatures say what is borrowed: read-only strings are `ref[string]`, results are owned.
- `unicode` tables are generated: `go run ./stdlib/unicode/gen`. Do not edit them by hand.
- New libc dependencies go through the GC audit (`TestNoGCDependencies`).
