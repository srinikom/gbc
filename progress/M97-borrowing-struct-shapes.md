# Progress: M97-borrowing-struct-shapes

## Current State  (rewritten each session)
**Closed 2026-12-11** (close-out under the human's delegation, by the coordinator): T1-T8 done (lane a; commits in the plan's retrospective); full make check green at 7189c5cf, cited in T1-T8; plan in plans/done/ with a retrospective. Statuses after M97: blackfriday, go-md2man (2), modfile, zip needs-hints; yaml.v3 blocked:reflect-setter (M92); btree, shlex blocked:borrowing-struct; sumdb/storage blocked:translate. Their unowned next blockers are listed in M108. Open for the human: the defaults under the delegation of 2026-12-10 (Decisions) and the proposed AGENTS.md change below.

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0073 decision 1 (A): sub-slice fields own copies, only where the source or gbc.hints marks them; lifetimes (B) and shared arrays (C) not pursued.
- 2026-12-09 (planning, delegated): 0073 decision 2: `//gbc:clone` on a field or a struct type (hints `field T.f`, `type T`); qualifying fields are slices of exactly copyable, non-owning elements; one -explain note per field.
- 2026-12-09 (planning, delegated): 0073 decision 3: suggestions name the field (or hints line) once; per-statement `//gbc:clone` at stores; use-site clones stale; `-clone` covers B4.
- 2026-12-09 (planning, delegated): 0073 decision 4: library borrowing structs as fields by translator inference (B7, from M93); no new form.
- 2026-12-09 (planning, delegated): 0073 decision 5: handle identity `==`/`!=` on two shared handles of the same type accepted.
- 2026-12-09 (planning, delegated): 0073 decision 6: `&x` of a local of a shared type declares the local as a handle (B5).
- 2026-12-09 (planning, delegated): 0073 decision 7 (a): B6 by borrow inference (`I[_]` callback parameters); Go's "the caller holds the lock" stays rejected and goes to M98 (0074); the run-time held-lock check (c) not chosen.
- 2026-12-09 (planning, delegated): one plan; T4, T5, T7 not split out.

- 2026-12-10 (T1, default taken under the human's delegation of 2026-12-10, pending review): a field or type //gbc:clone that never receives borrowed data is reported by the existing stale check (a warning, an error with -strict) with the 0073 wording added; a type with no qualifying field and a non-qualifying marked field are errors.
- 2026-12-10 (T1): an in-place `x.f = x.f[i:]` of a marked field is repaired by an exact clone (GBC's owned-slice rule; the old array is replaced); only truncations `x.f[:hi]` stay in place. Documented in 0073 notes and limitations.

- 2026-12-10 (T2, default taken under the human's delegation of 2026-12-10, pending review): every rejection of a struct that borrows only through slice fields names the same suggestion and carries the same fix (so the ecosystem harness counts it needs-hints and no rejection is hidden); `gbc translate`'s report lists a directive once with all the rejections it fixes. One field directive per qualifying field (not the type form); statement directives at the stores into non-qualifying fields (`[]*T`).
- 2026-12-10 (T2): a `//gbc:clone` above a use (not a store) of such a struct is reported as an error ("stale directive //gbc:clone: it is above a use of ..."), not a warning: the translation fails there and a failing translation reports no warnings.
- 2026-12-11 (T4): handle identity needs no builtin: `==`/`!=` on two operands of one identical rc/arc type; rc vs arc, weak vs weak (compare after the upgrade) and a handle vs a borrowed reference stay rejected; fail/shared_arc_eq.go (0076's "rejected unless a later design allows identity") removed, its shape now runs in run/shared_identity.go.
- 2026-12-11 (T6, default taken under the human's delegation of 2026-12-10; accepted by the human 2026-12-11): library borrowing types are every standard-library struct with exactly one type parameter that is a lifetime (read from the embedded sources), not only bufio.Reader; only the simplest shape (non-generic struct, own field list, the field declared alone, nothing else borrowed, no //gbc:borrows); stores of *p other than in literals of the struct (t.f = *bufio.NewReader(r)) are left to the checker's rejection.
- 2026-12-11 (T7, default taken under the human's delegation of 2026-12-10, pending review): only a pointer receiver stored into a *T field borrows; a pointer parameter stored so stays an owning store (moved in), since a borrow there would change every constructor storing a pointer parameter.
- 2026-12-11 (T7, default taken under the human's delegation of 2026-12-10, pending review): an inferred callback spec lends *S as ref[S], mut[S] only when a literal passed for the parameter writes through it directly (a mutating method call needs //gbc:param f=func(mut)); a directive's spec wins; only parameters of plain function type (not defined function types), of functions not used as values. A function literal's *S parameter takes elided lifetimes except for structs borrowing only through slice fields (those keep the //gbc:clone suggestion, decisions 1/3).
- 2026-12-11 (T5, default taken under the human's delegation of 2026-12-10, pending review): the shared local is rewritten in the Go source into Go's own heap form (new(T), &x -> x) so the existing rc machinery makes it a handle; locals used inside any function literal, multi-name := with other names, op= and := redeclarations are not rewritten (they keep the previous diagnostics). Generic shared types are included.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0073 accepted, tasks written.
- 2026-12-10: T1 (lane a) — //gbc:clone on fields and types (source and gbc.hints); fixtures run/clone_fields, gosrc/clone_fields (TestCloneFields), translate/clone_fields, translate/fail/clone_fields_bad and _stale; per-package tests, sanitize on the run fixture; full make check batched (human 2026-12-10).

- 2026-12-10: T2 (lane a) — converging suggestions (field directive, gbc.hints line), store-site //gbc:clone, -clone for B4, views stored into marked fields repaired; modfile 52 -> 4 -> 0 suggestions. Scratch measurements (gbc built from the T2 tree, scratch copies of the module cache, test files removed):
  - blackfriday v2.1.0: `gbc translate -w` adds field directives on Node.Literal, Node.content, reference.link, reference.title and 15 statement clones (sub-slices passed to p.block/p.inline, `return out[a:b+1]`); 45 other errors remain: `*string` locals (block.go:654, 685), a named function also used as a value (block.go:725), pointer identity `p.oldTip != ...` (markdown.go:236, T4 + shared tree), inlineParser function values (markdown.go:286-306), `&p` returned (markdown.go:311), `mut[Node]` stored as `*Node` (node.go:177, the linked tree needs //gbc:shared + //gbc:weak), smartypants callbacks.
  - go-md2man v2.0.7 (md2man): `gbc translate -hints` writes the four blackfriday field hints plus `method Renderer.RenderNode //gbc:mut`; blackfriday's own errors then block it (16 statement clones hints cannot address, and the 45 above).
  - yaml.v3 v3.0.1: four field directives (yaml_event_t.anchor, yaml_event_t.tag, yaml_parser_t.stem_comment, yaml_comment_t.foot); all 32 remaining errors are reflect (M92).
  - x/mod v0.43.0 modfile: 4 directives, then `write prev, ok := need[r.Mod.Path] as a statement of its own to copy the entry` (rule.go:1226, work.go:270); zip: the same at zip.go:922 (a comma-ok map read of a non-Copy struct in an if header).

- 2026-12-10: T3 (lane a) — ecosystem re-run of the four modules: blackfriday, go-md2man/v2 and /md2man, x/mod/modfile and zip blocked:borrowing-struct -> needs-hints; yaml.v3 -> blocked:reflect-setter; manifest's six lines edited; docs/ecosystem.md "M97 re-runs"; hints per package in 0073 notes.

- 2026-12-11: T4 (lane a) — handle identity on rc/arc handles (checker, IR reads in place); fixtures run/shared_identity (gocompat), gbcsyntax run/fail shared_identity, gbcsyntax/fail/shared_identity_moved, fail/shared_identity, translate/fail/identity reworded; sanitize and tsan narrowed ok; full make check batched. Main was red (TestNilableStdTypesBoxed since f0eee98c, M81 T3): fixed first as a maintenance commit.

- 2026-12-11: T6 (lane a) — library borrowing structs as fields (libfields.go); fixtures run/lib_borrow_fields (gocompat), translate/lib_fields (+ goldens), translate/fail/lib_field_iface and lib_field_temp; shlex blocked:translate -> blocked:borrowing-struct (shlex.go:147); full make check batched. T7 started and backed out (resume notes in Current State).

- 2026-12-11: T7 (lane a) — receiver stored into a *T field borrows; inferred callback func specs (ref[S], I[_]) through interface methods, implementations and literals (callbackborrows.go); fixtures run/callback_borrow_tx (gocompat), translate/callback_tx (+ goldens), translate/fail/callback_tx_keep and _return; x/mod re-run (storage's next blocker is the loop move, not yet the lock); full make check batched.

- 2026-12-11: T5 (lane a) — &x of a local of a //gbc:shared type declares it as an rc handle (sharedlocals.go, Go-source rewrite); fixtures run/shared_local_addr (gocompat), translate/fail/shared_local_range and _unshared; btree re-run with the hint recorded; full make check batched.

- 2026-12-11: T8 (lane a, in progress) — full corpus re-run found a T7 regression (receiver rule on assignments), fixed as maintenance 49416a0d with translate/fail/recv_store_assign.go; manifest rewritten with -update-ecosystem, make ecosystem ok; docs/ecosystem.md T8 summary, limitations bullet, 0073 Status implemented. Waiting for the batched full make check.
- 2026-12-11: close-out (planning, delegated to the coordinator): full make check green at 7189c5cf (coordinator batch run, cited in every batched task's evidence); retrospective written; plan moved to plans/done/. T3's request resolved by maintenance d049cc32 (a "Plan changes" row); the proposed AGENTS.md change stays proposed.

## Proposed AGENTS.md changes  (human reviews, then edits)
- A translator rule that makes more structs borrowing should be checked against the corpus manifest (`GBC_ECOSYSTEM=1 ... -run 'TestEcosystem$'`, about a minute) in the same task: M97 T7's receiver rule regressed two needs-hints packages and was only found at the round's close.

## Plan change requests
- Resolved 2026-12-11 (maintenance d049cc32; plan's "Plan changes"): 2026-12-10 (T3): modfile's and zip's next blocker is not the expected shared *Line handles but `v, ok := m[k]` of a non-Copy struct in an `if` header (`write prev, ok := need[r.Mod.Path] as a statement of its own to copy the entry`, rule.go:1226, work.go:270, zip.go:922). Proposed: a maintenance fix (hoist the comma-ok read before the if, as the error asks) or an M94 follow-up task; not in M97's scope.
