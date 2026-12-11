# Progress: M81-html-template-expvar-suffixarray

## Current State  (rewritten each session)
T1-T4 done (T4: html/template importable, 2026-12-11, lane c). Next: T5 (expvar; M94 T7 and M80's //gbc:shared arc are done), then T6 (M82 T4 done), then T7 (wrap-up; the coordinator runs the full make check).

## Decisions  (append-only, one line each)
- 2026-12-09 (the human, soundness): 0080 decision 3 (a): expvar's `*Int`, `*Float`, `*String`, `*Map` are `arc` handles of Sync values through 0076's library-only `//gbc:shared arc` directive (the cross-plan decision); `Map.Get` returns another handle.
- 2026-12-09 (the human, soundness): 0080 decision 5 (B): one owned html/template set for now; the `New` method, `Lookup` and `Templates` are not provided; handles later. The draft's handle task is dropped.
- 2026-12-09 (the human, soundness): `expvar.Func` takes static function values (0081 decision 4 (a)): named functions and capture-free literals; task T6, after M82 T4.
- 2026-12-09 (planning, delegated): `suffixarray.New` copies its data; `ints` owned with a wide flag, views local (0080 d1, d2).
- 2026-12-09 (planning, delegated): expvar's registry is `sync.Map` plus an rwmutex-guarded key list; `cmdline`/`memstats` concrete Vars; `Var.String` with a shared receiver; `runtime.MemStats` from GBC's allocator counters, GC fields zero (d4).
- 2026-12-09 (planning, delegated): html/template escapes once under an rwmutex's write lock and executes under read locks (d6).
- 2026-12-09 (planning, delegated): the escaper is ported onto GBC's node store, moved to `internal/tmpltree`; escaper functions via an internal interface value (d7).
- 2026-12-09 (planning, delegated): `Funcs` stays unsupported in both template packages; a follow-up after M79 and M82 T4 (d8).
- 2026-12-09 (planning, delegated): the draft's split option (expvar in its own plan) not taken.
- 2026-12-10 (T1): ints.slice is replaced by offsets (lookupAll returns [i, j); Read/Write keep an offset into x.sa) rather than 0080 d2's local intsView: no borrowed value is needed at all. Recorded in 0080 as the implementation of d2.
- 2026-12-10 (T1): SA-IS without two mutable parts of one slice: the frequency cache is its own allocation (Go: half of tmp), bucket is tmp[:textMax] per scan, the recursion copies its subproblem text and uses oldTmp or Go's fallback allocation (Go: three parts of sa). Transient extra memory up to about the input size in int32s; results equal (docs/limitations.md). Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-10 (T1): suffixarray.Index joins stdBoxed (New returns a *Index that programs keep in struct fields and pass to functions, as regexp.Regexp); FindAllIndex's literal pairs are separate slices; Read always allocates.
- 2026-12-10 (T2): the node store moved to internal/tmpltree with Arena and Named (the set's store) besides Go's parse files, so html/template (T4) can edit a set by index; text/template.Template keeps []tmpltree.Arena, []tmpltree.Named and an esc tmpltree.Escaper (nil in text/template). Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-10 (T2): the Escaper protocol is one call per argument (Escapes(name), then Escape(name, arg ref[any], i, n, st mut[EscapeState]); result st.Out or error st.Err), an invalid argument passed as a nil any (Go's validateType for an any parameter). Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-10 (T2): ParseFiles/ParseGlob/ParseFS methods consume the template and return it, as Parse does; each file is parsed as the template of its base name (Go's t.New(name).Parse); DefinedTemplates lists in definition order (Go: map order); Clone deep-copies the store and drops the escaper; io/fs gains Go's Glob and GlobFS for ParseFS.

- 2026-12-10 (T3): html/template's escaping functions take (s string, t contentType); escapeArg formats the executor's arguments one at a time as Go's stringify/evalArgs/jsValEscaper do. Error.Node is an unexported location string; contexts are cloned where Go copies them and compare errors by fields (Go: pointer identity); transitionFunc is a switch. Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-10 (T3): the differential test compiles GOROOT's html/template as package main (go) against stdlib/gosrc's as package main (gbc) with per-side adapters, as the human suggested.
- 2026-12-11 (T4): html/template's escaper pass is Go's escape.go over the node store with the store lent to the escaper (text/template's GBC-only TakeStore/PutStore/SetEscaper/Root), derived templates as arena copies in a pool until commit, Go's second escaper of escapeListConditionally as a swap of the edit state; the set is an rwmutex[nameSpace] with a per-template escaping status; Parse and friends consume the template as in text/template. Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-11 (T4): the New method, Lookup, Templates, Funcs and AddParseTree are //gbc:unsupported library methods with the alternative in their message; the Tree field of html/ and text/template is a translator error (stdFieldUnsupported). Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-11 (T4): the executor passes the data Go gave as a pointer to an escaper as its value (asValue) unless the type has String, Error or MarshalJSON (Go's escapers dereference pointers); IsTrue of a complex value reports no truth value (GBC's reflect has no Complex). Default taken under the human's delegation of 2026-12-10 (pending review).

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0080 accepted, tasks written.
- 2026-12-10 (lane c) T1: index/suffixarray lowered from Go 1.26.2 (suffixarray.go, sais.go edited, sais2.go regenerated by Go's gen.go); stdPkgs, lower Packages, stdBoxed += Index; TestStdDifferentialSuffixarray, run fixture suffixarray_lookup (gocompat); docs: limitations, 0014 table, 0080 implementation note, testing.md, stdcov (index/suffixarray 6/6). Surprise: Go's sub-slice split (`lo, hi := s[:i], s[i:]`) is available but SA-IS's parts are not adjacent halves taken in one statement, so copies/allocations were simpler; a returned view cannot be compared with nil (`idx.Bytes() == nil` rejected by the translator).
- 2026-12-10 (lane c) T2: internal/tmpltree (M42's lexer/parser moved with gopls renames; exec_gbc.go's node-field references rewritten by a perl script, then checked by lowering), Arena/Named store, Escaper hook in the executor; text/template ParseFiles/ParseGlob/ParseFS (functions and methods), Clone, DefinedTemplates; io/fs Glob/GlobFS; TestStdDifferentialTemplate extended; docs (limitations, 0014, 0080 note, testing.md, stdcov). Surprise (pre-existing, also on main 5b2d558e): a Go function whose *template.Template parameter is only read is lent `&*t`, so passing a nil *Template (Parse's result on an error) to it panics with a nil dereference at the call even when the callee never uses it; the test avoids it.

- 2026-12-10 (lane c) T3: html/template contexts and escapers lowered (stdlib/gosrc/html/template, edits in doc.go); TestStdDifferentialHTMLEscapers (all escapers, TestJSValEscaper values, TestEscapeText contexts) equal to Go, also under GBC_SANITIZE=1; docs (limitations, 0080 note, testing.md, stdcov). Surprises: a Go pointer in an any reflects as its pointee (0005), so `any(&T{})` prints &{...} and jsValEscaper cannot see past pointer methods there; GBC's encoding/json names the pointee type in a pointer MarshalJSON's MarshalerError (Go: *T); the translator borrows reflect.Value.Interface()'s result again when passed to a ref[any] parameter ("references to references"), worked around with a gbc-tagged marshalValue; a copied file named html_js.go is GOOS js to go build.
- 2026-12-11 (lane c): maintenance fix 9186ab65 (a nil pointer passed to a parameter the callee never uses panicked at the call; the T2 surprise above), landed before T4.
- 2026-12-11 (lane c) T4: html/template's escaper pass and Template (escape.go, template_gbc.go, textfuncs.go); importable (stdPkgs, stdBoxed); TestStdDifferentialHTMLTemplate (all of Go's TestEscape and TestErrors inputs equal on the first run), run fixture html_template_shared, translate fail fixture html_template_unsupported, FuzzHTMLTemplate. Surprises: a strings.Builder cannot be the writer (known text/template limitation; the test uses bytes.Buffer); the fuzzer found `{{$}}` of pointer data printed as &{...} (fixed in the executor); the translator needs //gbc:clone on escapeText's `return c` although c is not used after it.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
