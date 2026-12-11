# 0085 — Goroutine stack reuse

Status: implemented (M66, 2026-12-11; accepted under the human's delegation, 2026-12-09). No soundness question (overflow
detection is unchanged on every path). Decided under the delegation:
1, surplus stacks kept mapped with their guards, memory released with
`MADV_DONTNEED`; 2, per-worker batched release, no background thread;
3, (a) a vectored guard install per chunk behind a probe with (b) as a
measured variant, each kept only if `daisy` gains at least 3% in the
guest, else (c) by plan change; the measurement bars as ratios to Go;
LSan roots for live stacks only. Plan: M66-goroutine-stack-reuse. Builds on 0017
(scheduler; "Stacks", the M25/M31 notes, the amendment "Guard regions
(M33)"). Runtime only: no language semantics, no checker rule, no
diagnostic changes. Once accepted, 0017 "Stacks" gets a one-paragraph
pointer to this document (as M33's amendment did).

No item here is a soundness decision: overflow detection is unchanged on
every path (each stack keeps its own guard for as long as it exists), and
no program that GBC rejects today is accepted. The one property that
looks like safety, "a recycled stack shows no stale data", is argued in
§4 and tested.

## Motivation

M33 measured two remaining costs (docs/performance.md "Stack guard
regions"; progress/M33-guard-regions.md):

* **Exit.** Ending many goroutines is 4-5x slower than Go on both guard
  paths. Re-measured for this proposal on the reference machine (Linux
  6.8, mprotect path, 8 workers, host load ~18, `bench/guardvm/manyg.go
  30000`, `gbc build -release`): GBC 0.76-1.14 s (system 0.48-0.52 s),
  Go 0.27-0.37 s (system 0.05 s). `strace -f -c`: 28 722 `munmap` at
  82 µs each (41% of system-call time; futex 54% is idle workers
  waiting), 30 021 `mprotect` at 8 µs, 1 025 `mmap`. Each goroutine that
  exits while the caches are full (64 per worker, 1 024 global) unmaps
  its own 272 KiB (a partial unmap of its 8 MiB chunk: a mapping split,
  `mmap_lock` taken for writing, a TLB shootdown on every worker's CPU).
  The 82 µs per call against 7-10 µs measured alone (below) is
  `mmap_lock` write contention between workers unmapping at once.
* **Spawn.** On Linux 6.13+ (KVM guest, guard regions) `daisy` is ~9%
  slower than Go (median of 6 rounds, −2% to +16%); per new goroutine
  what remains is one `madvise(MADV_GUARD_INSTALL)` and the first touch
  of the stack. On 6.8 (mprotect) `daisy` is ~2x Go (the guard
  `mprotect`, a mapping split, ~7 µs); that path is not this plan's
  target (M62 and the kernel decide it), but reuse removes the
  `mprotect` for every recycled stack.

A scratch microbenchmark (C, 30 000 stacks carved as the runtime does,
two pages touched each, released by one thread while 0 or 7 other
threads spin; numbers per stack, 1 thread / 8 threads):

| release | 1 thread | 8 threads |
|---|---|---|
| `munmap` per stack (today) | 7.4 µs | 10.3 µs |
| `madvise(MADV_DONTNEED)` per stack body | 2.1 µs | 4.3 µs |
| `madvise(MADV_DONTNEED)` per 8 MiB chunk | 1.9 µs | 4.1 µs |
| `munmap` per whole chunk | 2.9 µs | 4.4 µs |
| keep (no system call) | 0 | 0 |

Releasing memory costs about the same per stack however it is batched
(zapping the touched pages dominates); what makes today's path slow is
the mapping change under the write lock, repeated for each goroutine by
every worker at once. `MADV_DONTNEED` takes `mmap_lock` for reading, so
workers no longer serialize; keeping a stack costs nothing.

## Decisions

### 1. Surplus stacks are kept, not unmapped (Decided, delegated)

Today (0017 "Stacks", `gbc_gcache` / `gbc_gdestroy`): an exited
goroutine's `gbc_g` and stack go to the worker's cache (64), half of a
full cache to the global cache (1 024), and what exceeds both is
`munmap`ped.

Proposed: three tiers, all keeping the stack mapped with its guard
installed.

* **Warm** (unchanged): the per-worker cache (64) and the global cache
  (1 024). Resident, reused first, no system call.
* **Cold** (new): what exceeds the warm caches goes on a global cold
  list (one lock, `gbc_qmu`, as the global cache). Its stack body's
  memory is released with `madvise(MADV_DONTNEED)`, so its pages read
  as zero when reused and resident memory falls back as today. The
  guard is not touched: on the guard-region path markers survive
  `MADV_DONTNEED` (kernel documentation for `MADV_GUARD_INSTALL`); on
  the mprotect path the guard is its own `PROT_NONE` mapping.
* **New**: carved from the worker's chunk as today, only when warm and
  cold are empty.

`gbc_galloc` takes warm, then cold, then carves. A recycled cold stack
needs no `mmap` and no guard system call on either path; its first touch
faults in a zero page as a new stack would.

Address space is never returned while the program runs (chunks are
unmapped only by the exit-time drain, which already exists for ASan's
leak check). The retained address space is bounded by the high-water
mark of live goroutines (plus one partly carved chunk per worker): the
same reservation the program already held at its peak, `MAP_NORESERVE`,
with its resident memory released. This is Go's choice too (Go never
frees a `g`; stack memory goes back to the heap, not the address space).
On the mprotect path a cold stack keeps its two mappings, so the mapping
count stays at the peak the program already reached, never above it.

Alternatives considered: (a) unmap a chunk once all its slots are free
(one `munmap` per ~30 stacks): needs per-chunk slot accounting and makes
a second burst of goroutines pay `mmap` + guard again; kept as the
fallback if T2's measurements show the retained mappings matter. (b) A
byte budget for retained address space (`GBC_STACKRETAIN`): a new knob
with no measured need. (c) Larger warm caches only: resident memory
grows with the burst size (8-16 KiB per goroutine, 100 000 goroutines ≈
1.6 GB kept resident); rejected.

**Strict overcommit.** With `vm.overcommit_memory=2` the kernel charges
private writable mappings even with `MAP_NORESERVE`; a retained stack
stays charged after its goroutine exits. Today a program near its peak
is charged the same; the difference is that the charge no longer drops
after a burst. Recorded in docs/limitations.md.

### 2. Release in batches, off the exiting goroutine's path (Decided, delegated)

`GBC_POST_FREE` runs on the next context of the exiting goroutine's
worker. Proposed: surplus stacks go on a per-worker release list; the
worker flushes it when it holds 64 stacks, when the worker is about to
go idle (before it spins or sleeps in `gbc_mloop`), and at exit. A flush
sorts the stacks by address, merges adjacent ones (consecutive slots of
a chunk: the guard between them is inside the merged range, which is
harmless on both paths, see §1), issues one `madvise(MADV_DONTNEED)` per
merged range, then moves the stacks to the cold list under one lock
acquisition. No background thread (no new thread, deterministic).

A stack on a release list is not reusable until flushed (its memory is
still resident but it is not on any free list): the release list is
private to the worker, so no other worker can see it.

`MADV_FREE` (lazy: pages are reclaimed only under memory pressure) is
cheaper but leaves RSS at the peak and stale bytes on recycled stacks;
T2 measures it as a variant and records the numbers, the default is
`MADV_DONTNEED`. Decided (delegated): deterministic RSS and zeroed cold
stacks (§4) are worth more than the difference unless T2 finds it large.

### 3. Spawn on Linux 6.13+: fewer guard system calls for new stacks (Decided, delegated)

`daisy` creates 20 000 goroutines that all stay alive: nothing is
recycled, so §1 does not help it. Per new stack it pays one
`madvise(MADV_GUARD_INSTALL)` and a first-touch fault. Candidates:

* **(a) One vectored call per chunk.** Linux 6.13 also lets
  `process_madvise` apply any advice to the calling process (as I
  understand the 6.13 change "unrestrict process_madvise() for current
  process"; verified by a probe, not assumed). When a worker maps a new
  chunk it installs the guards of all its ~30 slots with one
  `process_madvise(pidfd, iov[30], MADV_GUARD_INSTALL, 0)` (pidfd from
  `pidfd_open(getpid())` once at start; `PIDFD_SELF` needs 6.15). One
  system call per 30 stacks instead of 30. The probe joins M33's: if the
  vectored call fails the runtime keeps one `madvise` per stack.
* **(b) Prefault the top page of each slot** with
  `MADV_POPULATE_WRITE` in the same vectored call per chunk: trades a
  fault per stack for work in one call; costs 4 KiB resident per carved
  but unused slot (at most one partial chunk per worker).
* **(c) Nothing more:** record the guest floor.

**Decided (delegated, 2026-12-09):** implement (a) behind the probe, measure (b) as a
variant, keep each only if it improves `daisy` by at least 3% in the
guest (median of rounds) without moving the rest of the M25 table by
more than its noise; otherwise remove it and record the floor (c).
`process_madvise` and `pidfd_open` are libc/kernel calls: added to
`TestNoGCDependencies`' allow-list with the reason (or issued through
`syscall`, already allowed if it is; checked in T3).

### 4. Safety argument for recycled stacks

* **Overflow detection unchanged.** A stack's guard is installed once
  when its slot is first carved and stays until the exit-time drain
  unmaps the chunk; no path removes or moves a guard while its stack can
  run (`MADV_GUARD_REMOVE` is never used). `MADV_DONTNEED` on a range
  that covers guard regions keeps them; on the mprotect path the guard
  is a separate `PROT_NONE` mapping that `MADV_DONTNEED` does not
  change. The overflow handler's check (`g->stk .. g->stk + GBC_GUARD`)
  reads the recycled `gbc_g`, whose `stk` is its own slot. Tested by an
  overflow fixture on a recycled cold stack on both paths (T2).
* **No stale data visible to the program.** A recycled stack held
  another goroutine's frames. Generated C zero-initializes every local
  and temporary (checked for this proposal: `gbc emit-c` gives
  `int64_t t1 = {0}; ... v2_a = {0};` for every Go variable), so Go code
  never reads a slot it did not write; runtime C frames initialize what
  they read (as today, where the warm caches have recycled stacks since
  M15). Cold stacks are additionally zero after `MADV_DONTNEED`. There
  is no security boundary inside one process; the property matters for
  determinism and for the sanitizers below.
* **ASan.** Reuse already unpoisons the whole stack body
  (`__asan_unpoison_memory_region`); the cold path does the same.
  `MADV_DONTNEED` does not touch ASan's shadow, so the unpoison is still
  required and sufficient. The exiting goroutine's last switch passes
  `NULL` as the fake-stack save (ASan frees its fake frames), unchanged.
* **LSan.** Today every carved stack is registered as a LeakSanitizer
  root region and stays registered while cached, so pointers left on a
  dead goroutine's stack can hide a leak from LSan (not from GBC's own
  counting leak check, which is unaffected). Proposed: unregister the
  root region when a stack enters any cache and register it again on
  reuse (sanitizer builds only). This narrows LSan's roots to live
  goroutines; it cannot add false reports, since a dead stack owns
  nothing (its goroutine's values were destroyed before `gbc_goexit`).
* **TSan.** A recycled `gbc_g` keeps its fiber (`tsan_fiber`), as the
  warm caches do today; the handoff from the exiting goroutine to the
  next user goes through `gbc_qmu` or stays on one worker, which TSan
  sees as happens-before (atomics in `gbc_mu_lock`). `munmap` resets
  TSan's shadow and `MADV_DONTNEED` may not; with the happens-before
  edge a stale shadow cell cannot produce a report. If T2's `make tsan`
  reports a race on recycled stack memory the fix is an explicit edge
  (`__tsan_release`/`__tsan_acquire` on the stack's `gbc_g`), never a
  suppression. `sched_daisy` stays skipped under TSan (fiber count).

## Measurement

The machine is shared and noisy (load 5-20; run-to-run deviation 2-3%
on the host, 5-20% in the guest), so every bar is a **ratio to Go**
measured with the interleaved harness `bench/guardvm/tm.go` (30 runs
per variant, one warm-up, variants interleaved), in at least three
rounds; the bar applies to the median of the per-round ratios, and the
range is recorded. Host: Linux 6.8, mprotect path. Guest:
`bench/guardvm/run.sh` (Linux 6.15, guard regions). 8 workers,
`-release`.

Benchmarks:

* **`goexit`** (new, `bench/goexit.go`, valid Go and GBC syntax): 3
  rounds of 30 000 goroutines that block on one channel, are released,
  and exit (`wg.Wait`); the first round measures exit, rounds 2-3 reuse.
  30 000 stays under the mprotect path's ~32 000 cap, so `bench/run.sh`
  can run it on 6.8. Added to the guest's list too.
* **`manyg 100000`** (guest only, as M33).
* **`daisy`** (guest: the spawn bar; host: no regression).
* **The rest of the M25 table** (spawn, pingpong, workerpool,
  mutexcount, atomiccount, parsum, fanin): no regression.

Bars (the T1 baseline ratios are recorded first, then compared):

| benchmark | where | bar (median of per-round GBC/Go ratios) |
|---|---|---|
| goexit | host and guest | ≤ 1.25 (today ~2.5-3 on the host) |
| manyg 100000 | guest | ≤ 1.25 (today ~4.5) |
| daisy | guest | ≤ 1.05 (M33's bar); if not met after T3, a plan change records the floor |
| daisy | host | within 3% of the T1 baseline ratio |
| other M25 benchmarks | host and guest | within 5% of the T1 baseline ratio |
| goexit max RSS | host | ≤ 1.05 × T1 baseline |

`GBC_STATS=1` gains a stacks line (`gbc: stacks new=N warm=N cold=N
released=N`) so fixtures and measurements can see which tier served a
goroutine.

## Compatibility impact

No language or diagnostic change. Observable differences, all in
docs/limitations.md and docs/performance.md:

* A program's address-space reservation (and, under strict overcommit,
  its commit charge) for goroutine stacks stays at its peak after a
  burst of goroutines ends; resident memory falls as today.
* On the mprotect path (Linux ≤ 6.12) the mapping count stays at its
  peak; the ~32 000 live-goroutine cap is unchanged (M62).
* `GBC_STATS=1` prints one more line.

## Unresolved questions

* Whether `process_madvise` accepts `MADV_GUARD_INSTALL` for the calling
  process on 6.13 (T3 probes it in the guest; if not, §3 (a) is dropped).
  Answered by T3: accepted on Linux 6.15.11 (the guest); not checked on
  6.13 or 6.14 themselves (the probe decides at run time).
* Whether the guest numbers carry over to a bare-metal 6.13+ machine
  (none available; M33's open item).
* If T2 shows the retained mappings matter (mprotect path), whole-chunk
  unmapping (§1 alternative (a)) is the fallback; that is a plan change,
  not a new design.

## Implementation notes (M66 T2, 2026-12-10)

* `gbc_galloc` takes the worker's warm cache, then the global warm cache,
  then the worker's local cold list (refilled with up to 32 stacks from
  the global cold list under `gbc_qmu`), then carves. `gbc_gcache` puts
  what exceeds the global warm cache on the worker's release list;
  `gbc_stack_release` sorts it by address with an insertion sort on the
  list (small frame: it may run on the resumed goroutine's stack),
  merges adjacent slots and issues one `madvise(MADV_DONTNEED)` per
  range, then moves the stacks to the cold list under one lock. It runs
  at 64 stacks, before the worker spins or sleeps in
  `gbc_findrunnable`, and before a worker returning from a system call
  without a P sleeps. There is no exit-time drain in the runtime (the
  "drain" of §1 did not exist): stacks are unmapped by the process exit;
  release lists left at exit are not flushed.
* LSan root regions are unregistered in `gbc_gcache` and registered
  again in `gbc_galloc` on reuse (sanitizer builds).
* `MADV_FREE` was measured as a variant (performance.md "Goroutine stack
  reuse"): 16% faster on goexit, 7% slower on manyg 100000 in the guest,
  RSS left at the peak; `MADV_DONTNEED` kept, the variant removed.
* The bars of goexit and manyg 100000 (1.25x Go) are not met (guest 2.69
  and 1.32, from 9.90 and 4.91); recorded as a plan change request in
  progress/M66.

## Implementation notes (M66 T3, 2026-12-10)

* Probe: on the guard-region path (`GBC_STACKGUARD` unset or `auto`),
  `pidfd_open(getpid())` and one `process_madvise(pidfd, iov[1],
  MADV_GUARD_INSTALL)` on a scratch mapping, through `syscall` (no libc
  wrapper, no new symbol: `TestNoGCDependencies` unchanged). Accepted in
  the 6.15.11 guest; `GBC_STATS=1` then reports
  `gbc: stackguard=madvise-vectored`. `GBC_STACKGUARD=madvise` keeps one
  `madvise` per stack (`stackguard=madvise`); before 6.13 nothing changes
  (`mprotect`).
* `gbc_guard_chunk` installs a new chunk's guards 16 slots per call (a
  256-byte `iovec` array: it may run on a goroutine's stack), then
  prefaults those slots' top pages with `MADV_POPULATE_WRITE` in one
  more call. A failed or partial guard call falls back to one `madvise`
  per stack for that chunk (a guard installed twice is harmless).
* Measured in the guest (Linux 6.15.11, 2 vCPUs and 2 workers under the
  CPU budget of 2026-12-10; `bench/guardvm/m66t3.sh`, 30 interleaved
  runs per variant, 3 rounds), `daisy` against one `madvise` per stack:
  (a) vectored −6.3% (−13.8% to −4.5%), kept; (a)+(b) prefault −9.5%
  (−16.6% to −6.1%), i.e. (b) alone −3.4% over (a) (−3.5%, −3.4%,
  −1.8%), kept (at the 3% bar). `daisy` 0.89x Go (0.79-0.97); spawn and
  goexit unchanged within noise (+0.1%, −2.5%).

