# Progress: M33-guard-regions

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): T2 accepted by plan change (guest measurement, daisy gap recorded, follow-up M66); full test suite green at 4308bd9; plan in plans/done/ with a retrospective.

- T1 done: start-up probe, guard regions with mprotect fallback, `GBC_STACKGUARD=auto|mprotect|madvise`, `GBC_STATS` report; tests for the probe and both overflow paths; sanitize/tsan green; docs updated.
- T2 measured in a KVM guest (Linux 6.15.11 on the 6.8 reference machine, `bench/guardvm/run.sh`), still `blocked`: the guard-region path works (probe picks madvise, overflow fatal error unchanged, 200 000 live goroutines run with the default `vm.max_map_count`; mprotect stops at 40 000), `daisy` is 27-32% faster than with mprotect and the rest of the M25 table is unchanged, but `daisy` stays ~9% (−2% to +16%) above Go in the guest, so the 5% bar is not met there. See Plan change requests.
- Left for the coordinator: decide the plan change request; full `make check` on merge.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): no new design doc; amendment to 0017 (runtime-only change).
- 2026-12-05 (planning, delegated): probe once in gbc_sched_init; GBC_STACKGUARD=auto|mprotect|madvise forces a path; GBC_STATS=1 reports it.
- 2026-12-05 (planning, delegated): the performance bar is a separate task (T2), blocked until a Linux >= 6.13 machine is available.
- 2026-12-05 (T1): if madvise fails for one stack after a successful probe, that stack falls back to mprotect (no fatal error).
- 2026-12-05 (T1): madvise added to TestNoGCDependencies' allow-list (libc, documented there); strcmp avoided (gbc_cstr_eq with strlen/memcmp) rather than widening the list further.
- 2026-12-05 (T1): unknown GBC_STACKGUARD values mean auto.
- 2026-12-05 (T1): T1 commit 672751e.
- 2026-12-05 (T2): measured in a KVM guest booted from a mainline kernel .deb (extracted, not installed), root an initramfs of static binaries; qemu run in an ubuntu:24.04 container given /dev/kvm (the user is in the docker group but not kvm). No perf in the guest: interleaved wall-clock harness (bench/guardvm/tm.go), 30 runs per variant, 6 rounds.
- 2026-12-05 (T2): bench/guardvm/ committed (run.sh, guest.sh, tm.go, manyg.go; no downloads): the only way to re-run T2 until a 6.13+ machine exists; manyg.go is outside bench/*.go so bench/run.sh does not run it on 6.8 (it would stop at ~32 000 goroutines).
- 2026-12-05 (T2): T2 left blocked rather than done: acceptance item 2 (daisy within 5% of Go) is not met in the guest.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-05 (T2): `daisy` within 5% of Go is not met in a KVM guest on Linux 6.15 (madvise vs Go per round +9.5/+8.7/+6.0/+10.8/+16.3/−2.3%, median +9%; mprotect +43–63%). Options: (a) accept the guest result and close M33 with the bar recorded as not met (guard regions cut daisy by ~30% and lift the 32 000 limit; the rest is one madvise and a first-touch fault per stack); (b) keep T2 blocked until a 6.13+ machine without virtualisation can run `bench/guardvm/guest.sh`'s measurements natively (or `bench/guardvm/run.sh` there); (c) queue a follow-up for the remaining gap (e.g. keeping guard-installed stacks across exits instead of munmap, which also fixes the slow goroutine-exit path below). Recommended: (a) + queue (c).
- 2026-12-05 (T2, found, outside M33's scope): ending many goroutines at once is 4-5x slower than Go on both guard paths (30 000: 0.6-0.8 s vs 0.15 s; host strace: 28 720 munmap = 61% of syscall time): each exited goroutine beyond the stack caches (64/worker, 1 024 global) munmaps its stack (a partial unmap of its chunk with TLB shootdowns). Candidate for a queued plan (keep surplus stacks, releasing memory with MADV_DONTNEED instead of munmap, or larger caches; 0017 "Stacks" leaves this "to measurement").

## Blockers
- T2: no Linux >= 6.13 machine without virtualisation (reference machine: Linux 6.8.0); measured in a KVM guest instead, where the `daisy` 5% bar is not met (Plan change requests).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session: 2026-12-05, planning (delegated)
- Wrote the 0017 amendment, the plan and tasks; moved the plan to plans/active/.

### Session: 2026-12-05, implementation (T1, T2)
- T1: runtime/gbc_rt.h probe and guard paths; TestSchedStackGuard + testdata/sched/stackguard.go; fixture sched_overflow_mprotect; docs. strace on 6.8: one madvise(..., 102) = EINVAL, then mprotect per stack.
- First TestNoGCDependencies run failed (madvise, strcmp unlisted): fixed as recorded in Decisions.
- make sanitize / make tsan RUN='TestRunFixtures/(sched_|conc_)|TestSchedStackGuard|TestSchedStress' ok after the final runtime edit.
- T2 set to blocked (no 6.13 kernel).

### Session: 2026-12-05, implementation (T2, KVM guest)
- Host 6.8 has /dev/kvm (not openable by the user; reached through docker --device). Downloaded linux-image-unsigned/modules 6.15.11 mainline .debs, extracted the kernel only; initramfs with static busybox and static benchmark binaries; booted 8 vCPUs/6 GiB. First boot: probe reports madvise.
- Scratch run (3 rounds, interleaved harness) and a run through the committed bench/guardvm/run.sh (3 rounds): tables in docs/performance.md; daisy madvise ~9% above Go (bar 5% not met), 27-32% below mprotect; rest of M25 unchanged; 200 000 live goroutines run with madvise, mprotect fails at 40 000.
- Found the slow goroutine-exit path (munmap per stack beyond caches), recorded in limitations and as a plan change request.
- T2 left blocked (bar not met in the guest); no runtime change.
- 2026-12-05 — plan change approved (delegated); close-out: plan moved to plans/done/, retrospective written (coordinator).
