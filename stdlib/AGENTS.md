# stdlib — module rules

Applies to the embedded standard library (`stdlib/_src/`). The root
AGENTS.md still applies.

- Packages listed in `stdlib/lower/lower.go` are written in Go under `stdlib/gosrc/<path>` (with //gbc: directives; GBC-only parts, externs included, in `//go:build gbc` files, with `!gbc` Go twins where Go code calls them) and lowered with `go run ./stdlib/lower`; never edit their `stdlib/_src` files, which are generated (`TestLoweredCurrent`). The other packages are written in GBC. Extern declarations (functions without a body) are allowed only in the standard library and must stay narrow (0014, 0015); document each one's ownership contract.
- Behaviour matches Go's: add cases to the differential tests (`internal/driver/stdlib_diff_test.go`) for every new function, and list it in 0014/0015.
- Signatures say what is borrowed: read-only strings are `ref[string]`, results are owned.
- `unicode` tables are generated: `go run ./stdlib/unicode/gen`, then `go run ./stdlib/lower`. Do not edit them by hand.
- New libc dependencies go through the GC audit (`TestNoGCDependencies`).
