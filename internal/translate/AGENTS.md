# internal/translate — module rules

Applies to `gbc translate` (docs/design/0016-translator.md). The root
AGENTS.md still applies.

- Output must be deterministic: generate edits and temporaries in source order, never while ranging over a Go map. Translating twice must give identical output.
- Diagnostics are reported at Go source positions.
- The translator never weakens GBC's checks: a program it cannot express is rejected with a `CANNOT` diagnostic, and a `-clone` or `-rc` rewrite is always reported.
- Every new pattern gets a `testdata/translate/` program whose translation compiles, runs leak-free and prints what `go run` prints (`TestTranslateRun`). Regenerate goldens with `go test ./internal/translate -run TestTranslateRun -update` and review the diff.
- New GBC language features are passed through or mapped here in the same milestone (corpus: the gocompat fixtures and `bench/go/` twins, `TestTranslateCorpus`).
