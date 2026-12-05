# Progress: M41-utility-packages

## Current State  (rewritten each session)
- Reactivated 2026-12-05 under the human's delegation: 0037 amended, plan in `plans/active/`, tasks T1-T12 rewritten.
- T1 (bytes), T2 (math/bits), T3 (encoding/base64, hex), T5 (hash, crypto/sha256), T6 (math/rand, v2), T7 (missing functions), T8 (flag), T9 (log), T10 (log/slog), T11 (fmt %E %G %p) done. T4 (regexp) not done: blocked by size and by missing unicode tables (Blockers); T12 depends on it (Go by Example flips for the done packages are in; evidence partial).

## Decisions  (append-only, one line each)
- 2026-11-21 (planning, human): approved with its design doc(s); M37-M42 implemented one at a time in priority order. Planning answers are listed in the plan's Design section.
- 2026-12-05 (planning, delegated by the human): packages written in Go under stdlib/gosrc and lowered by stdlib/lower; 0037 decisions 1-2 superseded (amendment).
- 2026-12-05 (planning, delegated): flag values are Ptr[T] handles over arc[mutex[T]] shared by the set and the program; the translator lowers *p and XxxVar(&v, ...) and reports other uses (sound: no borrow of the value is handed out).
- 2026-12-05 (planning, delegated): maps dropped (done in M38); task order follows the corpus (bytes, math/bits, base64/hex, regexp, sha256, rand, missing functions, flag, log, slog, fmt verbs, flips).
- 2026-12-05 (T1): bytes.Buffer and bytes.Reader keep their state behind a mutex (//gbc:guards), so Read/Write take a shared receiver and &buf is an io.Reader/io.Writer as in Go (io's interfaces stay shared: os.Stdin and bufio wrappers need that).
- 2026-12-05 (T1): Go-source differential tests (stdlib_godiff_test.go) compile one Go program with gbc and go build and compare outputs; the oracle is the same source.
- 2026-12-05 (T3): std pointer types handed out as boxes are listed in the translator's stdBoxed (bytes.Buffer, bytes.Reader, base64.Encoding); fuzz targets compare through a GBC program built once that answers one query per line (startCoproc), built before f.Fuzz (the fuzzer calls a >10 s input a hang).
- 2026-12-05 (T3): T4 (regexp, ~5k lines of Go with a pointer-linked parse tree) is taken after T5-T11, which are independent of it and unblock more Go by Example programs.
- 2026-12-05 (T6): math/rand: Float32 and v2's generic N are not provided (GBC has no float32; GBC generics cannot convert a type parameter); the float32 ziggurat tables are float64s holding float32 values with float32 rounding emulated (f32), so NormFloat64/ExpFloat64 match Go. A Rand calls Source64.Uint64 only for NewSource's source (a type assertion only borrows; a mutating Uint64 cannot be called through it).

- 2026-12-05 (T8): flag's Ptr[T] is constrained to the flag kinds' type set (Get clones; T any cannot); Go's behaviour of storing the parsed value (0 or the range limit) when Set fails is kept; the command-line set is unexported (no CommandLine/Usage/SetOutput), with usage text on standard error.

- 2026-12-05 (T9): log.Logger is Logger[a] borrowing its io.Writer (as bufio.Writer), written in GBC in a gbc-tagged file; the standard logger writes to os.Stderr only (log.SetOutput/Writer/Default not provided: the global cannot own os.Stdout); Llongfile prints the call site's base name.

- 2026-12-05 (T10): slog Values are plain data formatted when made (no Value owns an interface; JSON writes other types as strings); no Handler interface: NewTextHandler/NewJSONHandler return a Handler[a] borrowing the writer; the default logger writes through log's standard logger; ReplaceAttr/AddSource/SetDefault/LogValuer not provided.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- T4 (regexp), 2026-12-05: not done; status todo. Tried lowering Go's regexp/syntax (1.26) as is: it lowers once (1) the inline storage Sub0/Rune0 is replaced by fresh slices (Sub = nil / []*Regexp{...}, Rune = []rune{r}), (2) the parser's free list becomes a count (nfree: numRegexp stays Go's), (3) `re.Rune = class; class = cleanClass(&re.Rune)` works on the local instead, (4) categoryAliases is computed in its initializer (no sync.Once global). It then needs unicode.RangeTable/Range16/Range32 and the Categories, Scripts, CategoryAliases, FoldCategory, FoldScript and Cn tables, which GBC's unicode does not have (its tables are encoded strings): a planning decision on adding Go's tables (about 8k lines of data) or a reduced \p{...}. After that, the regexp package itself (machine and backtracker caches, onepass) is unported. Not a soundness question; the remaining work is a session of its own.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-11-21, planning
- Planned from the Go by Example run; design doc(s), plan and tasks written; approved by the human.

### Session: 2026-12-05, planning (delegated)
- 0037 amendment, plan moved to active, tasks rewritten for the stdlib/gosrc pipeline.

### Session: 2026-12-05, implementation (T1)
- bytes written in Go (adapted from Go's bytes); translator gaps met and worked around in the package: `copy` from a string, overlapping `copy` within one slice, reslicing past len (GBC slices cannot), `[]byte(s)` nested in a composite literal; untyped nil passed to a slice parameter in user code is not translated (documented in limitations).
- T2: math/bits is Go's source unchanged except the runtime-linked errors; lowered and matched Go on the first try.
- T3: base64/hex from Go's source with small rewrites (no copy from a string, no &param results, no stream wrappers); FuzzBase64 120 s clean. Translator gap found: Go *T results of std packages other than those in stdBoxed are treated as values (fixed for the new packages by listing them).
- T5: sha256 from Go's generic code; one borrow conflict (block(d, d.x[:]) borrows d twice) fixed by passing &d.h. Throughput about half Go's (Go uses SHA-NI assembly).
- T6: math/rand and v2 from Go's source; translator gaps met: a mutex global inferred from writes does not see writes made by method calls on the guarded global (used a //gbc:guards struct instead); type assertions borrow shared only; generic conversions T(x)/uint64(n) over integer type sets unsupported.
- T7: math.Modf/Pow10, io.ReadFull/ReadAtLeast (the only io change: additions), runtime.GOOS/GOARCH (variables), strings.Reader and strings.Replacer; matched Go first time after ownership fixes (strings parameters are borrows: //gbc:param s=own where kept).
- T8: flag in Go (Go's parsing, errors and usage text) with a gbc-tagged Ptr[T] over arc[mutex[T]]; translator lowering in internal/translate/flagptr.go (*p -> Get/Set, XxxVar(&v) -> v.Share(), bound v -> handle) with reports for other uses; Go by Example command-line-flags and -subcommands match Go. Note: Go evaluates `*i` in `Println(f(), *i, g())` after the calls (unspecified order); the test avoids relying on it.
- T11 (taken before T9-T10: independent and small): %E/%G and %p; operand-role markers in fmtCall were letters ('E' marked the %w operand), now constants.
- T9: log matched Go first time once Sprint results were bound to variables (a call result cannot be borrowed in place in GBC syntax). Translator gap found: a slice literal passed to `...any` of a non-fmt function (log's Printf) is rejected ("interface values own a heap value"); documented in limitations.
- T10: log/slog matched Go byte for byte on the differential program after GBC-syntax fixes (type-switch bindings are references; strconv.Append* are not in GBC's strconv; a method of a struct cannot take its own field by value while borrowed: openGroups made a function). Translator gap (decision needed, not soundness-critical): a struct value converted to an interface outside fmt (slog.Int(...) among Info's ...any) is rejected; Go copies the struct, so boxing a clone would be faithful only for structs without owned pointers.
- T4 attempted (regexp/syntax lowering, see Blockers) and backed out; Go by Example flips for the done packages (T12 evidence, partial). stateful-goroutines still fails, on a translator limit outside M41 (loop goroutines capturing a variable used with atomic.AddUint64).
- Ecosystem corpus re-run 2026-12-05 (GBC_ECOSYSTEM=1, GBC_ECOSYSTEM_REPORT; manifest not rewritten, TestEcosystem fails on the 11 changed statuses as expected). Missing stdlib packages: bytes 9 pkgs/13 errors, math/bits 4/4, encoding/base64 3/4, crypto/sha256 3/3, math/rand 3/3, math/rand/v2 2/2 -> all 0; regexp 3/4 unchanged. Missing functions: math.Modf 2/2, math.Pow10 2/2, io.ReadFull 1/3, runtime.GOOS 1/3, strings.NewReader 1/1, strings.NewReplacer 1/1 -> all 0 (os.Getuid, filepath.Walk remain). missing-package-cascade 4/40 -> gone. Translator rejections now reachable: string-bytes 51 -> 58 errors, global-mutation 35 -> 36, append-copy 3/13 -> 4/14, undefined: N 2/6 -> 3/8; nil-value 3/12 -> 1/6. Status changes (11): ok: kballard/go-shellquote, samber/lo/internal/xrand; next blocker another package: oklog/ulid/v2 (database/sql/driver), sergi/go-diff (html), x/mod/sumdb/note (crypto/ed25519); next blocker the translator: cenkalti/backoff/v4, mitchellh/go-homedir, pmezard/go-difflib, samber/lo/mutable, x/mod/sumdb/storage, x/mod/sumdb/tlog. Tests: 4 packages' tests move from a missing package to translate (3) or crypto/ed25519 (1).
