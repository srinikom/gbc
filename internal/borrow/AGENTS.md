# internal/borrow — module rules

Applies to the move, initialization, loan and lifetime analyses. The root
AGENTS.md still applies.

- Soundness first: a change that accepts more programs needs a fail fixture showing the unsafe neighbour is still rejected (add it to `testdata/fail/adversarial.go` when it is a would-be use-after-free or aliasing bug).
- The checker reads only the IR and callee signatures; it does not depend on codegen. Lifetime names never reach the IR.
- Iterate blocks, locals and loans in ID order; diagnostics must be deterministic and point at the operation that failed plus the move, loan or owner that caused it (`note:` lines).
- After changing a diagnostic's wording, update every `// ERROR` annotation and the design doc that quotes it.
- Panic points come from `ir.MayPanic`; every call is a possible panic point for this package (0009).
