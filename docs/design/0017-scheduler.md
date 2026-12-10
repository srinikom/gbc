# 0017 — User-space goroutine scheduler

Status: implemented (M15; see "Implementation" for where the code
differs from the design below). Builds on 0009 (panics), 0010
(concurrency), 0011 (sync) and 0015 (blocking I/O, `time.Sleep`).

## Motivation

M12 runs every goroutine on its own detached POSIX thread with an 8 MB
stack, and parks a blocked goroutine on a per-thread condition variable
under one global scheduler lock (`gbc_sched_mu`). That is simple and
sound, but every channel handoff costs two futex system calls and a
kernel context switch, and every `go` statement costs a `pthread_create`:

| benchmark (docs/performance.md) | GBC (threads) | Go | ratio |
|---|---|---|---|
| pingpong, 200k round trips, unbuffered | 2.40 s (hand), 1.52 s (translated) | 0.14 s | 11–17× |
| workerpool, 4 workers, 200k jobs | 0.26 s | 0.08 s | 3× |

Programs with many goroutines (one per connection, one per task) also hit
thread limits ("runtime: failed to create new OS thread") long before Go
would. A user-space scheduler multiplexes goroutines onto a small pool of
worker threads and switches between them without entering the kernel.

The language does not change: Send/Sync rules, channel ownership,
`wg.Go`, `mutex[T]`, `arc[T]`, panics and cleanup keep the semantics of
0009–0012. This milestone replaces the runtime under them.

## Goals and non-goals

Goals
* Goroutine switch on channel/mutex/WaitGroup handoff without a system
  call in the common case; `go` without `pthread_create`.
* Tens of thousands of live goroutines in a few hundred MB of *virtual*
  memory (stacks are reserved, committed lazily).
* Parallelism on multiple cores (M:N), as today.
* Same observable behavior: every existing concurrency fixture produces
  the same output, deadlock diagnostics are unchanged, the leak checker
  still accounts for every goroutine's allocations.
* ASan, UBSan and TSan keep working (fiber annotations).
* No new runtime dependency beyond libc + pthreads; no GC.

Non-goals (this milestone)
* Asynchronous (signal-based) preemption. Scheduling is cooperative; see
  "Preemption".
* A network poller (the stdlib has no networking yet).
* Growable / copying stacks (impossible in C: pointers into the stack are
  not tracked). Stacks are fixed-size reservations.

## Design

### Model: M:N with per-worker run queues

* `P` workers = `GBC_MAXPROCS` (environment variable; default: number of
  online CPUs, capped by the CPU affinity mask). Each worker is a pthread
  with its own *scheduler context* (a small stack running the scheduling
  loop) and a local run queue (bounded ring, 256 entries, lock-free for
  the owner, CAS for thieves — the Go/Chase-Lev shape).
* A global run queue (mutex-protected) takes overflow and goroutines
  readied from threads that hold no worker (syscall returns, timers).
* `go f(x)`: allocate a `gbc_g` + stack (from a per-worker free cache),
  push it to the **front slot** of the local queue (`runnext`, as Go does,
  so a producer/consumer pair runs back to back on one core), wake an idle
  worker if there is one and work is queued.
* A worker with an empty queue: `runnext` → local queue → global queue
  (every 61st schedule check global first, for fairness) → steal half of
  a random victim's queue → park on a futex/condvar (idle list). Spinning
  workers are bounded (≤ P/2) as in Go, so idle CPUs do not burn.
* The main goroutine is g0 of worker 0 and runs on the process's main
  thread stack, so `main` keeps its large stack and `os.Exit`/`atexit`
  behave as before.

### Context switch

* x86-64 and aarch64: a hand-written `gbc_swapctx(from, to)` that saves
  and restores only callee-saved registers, the stack pointer and (x86)
  the MXCSR/x87 control words — ~10 ns, no `sigprocmask` system call
  (which `swapcontext(3)` makes on every switch).
* Other targets: `ucontext` fallback, with a `docs/performance.md` note on its cost.
* A goroutine never switches directly to another goroutine's stack while
  holding the scheduler state of the old one: park = "record wake-up
  condition, switch to the worker's scheduler context, which releases the
  lock and picks the next g". This is the standard way to avoid a
  goroutine being woken (and resumed on another worker) while its
  registers are still being saved.

### Stacks

* Each goroutine stack is a reservation (`MAP_NORESERVE`), default
  **256 KiB**, with a 16 KiB `PROT_NONE` guard below it. Physical memory
  is committed only for touched pages (typically 8–16 KiB).
* Since M31 stacks are carved from worker-local chunks of up to 8 MiB
  (one `mmap` per chunk, `gbc_stack_carve`) instead of one `mmap` per
  stack; each stack still gets its own guard (one `mprotect`). The guard
  splits the chunk's mapping exactly as separate mappings would, so the
  number of mappings per live goroutine (two) and the `vm.max_map_count`
  limit are unchanged (on Linux 6.13+ since M33 the guard is a guard
  region that does not split the mapping: see the amendment "Guard
  regions (M33)"). Past the limit (M62 T1, 0086 decision 1) the program
  stops with exit status 2 and
  `fatal error: runtime: too many live goroutines for vm.max_map_count (N; each goroutine stack takes two memory mappings before Linux 6.13): raise it (sysctl -w vm.max_map_count=262144) or use Linux 6.13 or later`
  (N the running value, read at start-up on the `mprotect` path; the
  runtime counts its mappings when a stack cannot be mapped or guarded),
  and when memory or address space runs out instead with
  `fatal error: runtime: cannot allocate a goroutine stack (out of memory)`.
  A stack larger than 2 MiB, and each worker's
  scheduler stack, get a mapping of their own. Since M66 no stack is
  unmapped while the program runs: exited goroutines' stacks are reused
  with their guards (warm caches, then a cold list whose memory is
  released with batched `madvise(MADV_DONTNEED)`); see
  [0085](0085-goroutine-stack-reuse.md). (Before M66 released stacks
  were `munmap`ped individually, a partial unmap of their chunk.)
* Size is set by `gbc build -stack=SIZE` (and the `GBC_STACK` environment
  variable at run time). Large stack-allocated arrays in goroutines need a
  larger value; the compiler's existing frame-size information lets it warn
  when a function called from a goroutine has a frame over ¼ of the stack.
* Overflow hits the guard page → `SIGSEGV`; a handler on a per-worker
  `sigaltstack` recognizes a guard-page address and prints
  `fatal error: goroutine stack overflow (stack size N; use -stack)`,
  then exits with status 2 (same as Go's fatal errors). Stack overflow is
  not a recoverable panic (it is not in Go either).
* Exited goroutines return their stack to a per-worker cache (64
  stacks) and a global one (1 024); since M66 surplus stacks go to a cold
  list after their memory is released in per-worker batches
  (`madvise(MADV_DONTNEED)`, guards kept), and are reused before a new
  stack is carved ([0085](0085-goroutine-stack-reuse.md)).

### Per-goroutine state (was thread-local)

Everything that is logically per-goroutine moves from `_Thread_local`
into `gbc_g`, reached through the worker's current-g pointer:

| state | today | M15 |
|---|---|---|
| panic flag, value, message, chain, `recover` slot (0009) | `GBC_TLS` | `gbc_g` |
| allocation counters for the leak check | `GBC_TLS`, merged at goroutine exit | `gbc_g`, merged at exit |
| `gbc_curg` (park state, select sudogs, rng) | `GBC_TLS gbc_g` | the `gbc_g` itself |
| `fmt` output buffer, `errno` | per thread | unchanged (worker-level; never live across a park) |

A goroutine can resume on a different worker thread, so a thread-local
address computed before a park must not be reused after it. GCC and Clang
may cache the TLS base across a call; all accesses to the current g go
through one `noinline` accessor (`gbc_getg()`, reading the worker's TLS
slot) and panic state is reached through the g pointer, never through a
cached `&tls_var`. The GBC_PANICKING fast path becomes
`gbc_getg()->panicking`; the panic-unwinding milestone already threads
this check after every call, so its cost is measured (one extra load).

Panic unwinding (0009) is flag propagation through ordinary returns, not
`longjmp`, so it is unaffected by stack switching. An unrecovered panic in
any goroutine still ends the program after printing it (`gbc_die`).
`-panic=abort` is unchanged.

### Parking: channels, select, WaitGroup, mutex, rwmutex

`gbc_park`/`gbc_ready` keep their contract; only their implementation
changes (switch to the scheduler instead of `pthread_cond_wait`;
`gbc_ready` pushes the g on the readier's `runnext`). Sudogs stay on the
parked goroutine's stack (still valid: the stack does not move).

Phase 1 kept the single scheduler lock for channel state. Since M30 each
channel has its own lock and `select` locks its channels in address
order (Implementation, "Channel locks").

`mutex[T]` keeps its fast path (one CAS) and bounded spinning; the slow
path parks the goroutine instead of the thread.

### Blocking system calls and timers

* `time.Sleep(d)`: a per-runtime timer heap (min-heap by deadline, under
  the scheduler lock). The goroutine parks; an idle worker's park uses the
  nearest deadline as its timeout. `Sleep(0)` / negative yields.
* Channel timers and `AfterFunc` (M39, docs/design/0035-time-timers-
  context.md decisions 4-5): the heap (`gbc_tmu`) holds `gbc_tnode`
  entries, a sleeping goroutine or a `gbc_timer`, each with its heap
  index so `Stop` removes it. A worker that finds timers due
  (`gbc_timers_run`, from `gbc_timers_poll` or the idle timer worker)
  readies the sleepers and collects the timers under `gbc_tmu`, then
  fires them without it: a channel timer sends the current time without
  blocking (capacity 1, reported as 0) on its channel, pinned under
  `gbc_tmu`; an `AfterFunc` timer starts a goroutine running its closure
  (runs of one timer are serialized by a runtime mutex, since the closure
  may mutate its captures). A ticker re-enters the heap when its firing
  completes, so one timer never has two firings in flight; ticks missed
  meanwhile are dropped, as in Go. `Stop`/`Reset` bump the timer's
  sequence number and drain its channel; a firing sends only if the
  number is unchanged, checked under the channel lock (no stale value
  after they return, Go 1.23). A channel's timer is stopped and freed
  with the channel's last handle (`time.After`/`time.Tick` collected).
  Under `-sched=threads` one timer thread (`pthread_cond_timedwait` on
  `CLOCK_MONOTONIC`) owns a separate heap and fires the same way.
* Blocking calls in the runtime (`read`, `write`, `open`, `close`,
  `fsync`, `nanosleep` outside the timer path, stdin `bufio.Scanner`
  reads): wrapped in `gbc_entersyscall()` / `gbc_exitsyscall()`. Enter
  marks the worker's P as "in syscall"; if it stays there longer than
  ~20 µs (checked by the idle workers / a monitor thread) its run queue is
  handed to a spare thread so other goroutines keep running. Exit
  reacquires a P, or queues the g globally and parks the thread. Thread
  count = P + threads in long syscalls (bounded by `GBC_MAXTHREADS`,
  default 10000, as Go's `SetMaxThreads`).
* User code cannot make raw system calls (no `syscall`, `unsafe`, cgo —
  rejected since M1), so the runtime knows every blocking point.

### Preemption

Cooperative: a goroutine yields only at channel/select operations, mutex
and WaitGroup waits, `time.Sleep`, blocking I/O, goroutine exit, and
`runtime.Gosched()` (added; `sched_yield` under `-sched=threads`). A goroutine
spinning in a loop occupies one worker but cannot stall the program
unless all P workers are spinning — the same situation as Go before 1.14.
Two options for the future: compiler-inserted yield checks on loop back
edges (a load and a predicted branch), or signal-based preemption. Not in
M15; recorded in "Decisions needed".

### Deadlock detection and exit

* "All goroutines are asleep" = every live goroutine is parked **and** no
  timers are pending **and** no goroutine is in a system call. The
  message and exit status stay the same. Since M39 an armed channel or
  `AfterFunc` timer (and a one-shot timer's firing until its send is
  done) counts as one live goroutine in `gbc_gcount` (`gbc_tlive`): a
  goroutine waiting on a pending timer is not deadlocked, one waiting on
  a stopped or fired-and-drained timer is. The firing that removes the
  last live unit checks for the deadlock itself. At exit (`gbc_finish`)
  pending timers are discarded before the leak check (Go never runs
  them); `gbc_quiesce` does not wait for timers.
* `gbc_quiesce` (leak check at the end of `main`) and the ~100 ms grace
  period in `gbc_drop_globals` wait on a scheduler condition instead of
  polling with `nanosleep`.
* Goroutines blocked forever at exit still skip the leak check with the
  existing message.

### Backend selection

`gbc build -sched=threads` keeps the M12 backend (one OS thread per
goroutine) for comparison and as a fallback on unsupported targets.
Default after M15: `-sched=user`. Both are tested.

### Sanitizers

* ASan: `__sanitizer_start_switch_fiber` / `__sanitizer_finish_switch_fiber`
  around every switch so ASan tracks the current stack (otherwise it
  reports false stack-buffer errors and misses real ones); unpoison a
  cached stack before reuse.
* TSan: `__tsan_create_fiber`, `__tsan_switch_to_fiber`,
  `__tsan_destroy_fiber`; happens-before edges are already established by
  the scheduler lock and the run-queue atomics.
* Both annotations compile only under the sanitizer builds.

### Memory and GC audit

No new library: `mmap`, `munmap`, `mprotect`, `sigaltstack`, futex (via
`pthread_cond`) only. `gcfree_test.go` gains the user-scheduler build.
Every `gbc_g` and stack is owned by the runtime and freed (or cached) at
goroutine exit; caches are drained at process exit so ASan's leak check
stays clean.

## Implementation plan

| step | content |
|---|---|
| M15.1 | context switch (asm x86-64/aarch64, ucontext fallback), mmap stacks + guard page + overflow handler, per-g panic/alloc state via `gbc_getg()`, single worker (N:1) scheduler, park/ready on the scheduler, timers for `Sleep`, `-sched=threads` kept; all run fixtures pass on both backends |
| M15.2 | P workers, local queues + `runnext` + global queue + work stealing, idle worker parking/spinning limits, `GBC_MAXPROCS` |
| M15.3 | `entersyscall`/`exitsyscall` handoff for blocking I/O, `GBC_MAXTHREADS`, deadlock detection with syscalls and timers |
| M15.4 | ASan/TSan fiber annotations, benchmarks, docs, PROGRESS numbers; per-channel locks if measurements justify them |

## Verification

* Every existing concurrency run fixture (channels, select, WaitGroup,
  mutex, rwmutex, atomics, arc, panics in goroutines, deadlock) runs under
  `-sched=user` and `-sched=threads`; outputs must match the goldens. The
  driver test runs both backends.
* New run fixtures:
  * 100 000 goroutines alive at once (chain of channels — the classic
    "daisy chain"), with alloc/free counters balanced;
  * goroutine migration stress: panics and `recover` in goroutines that
    park between `panic` and the deferred `recover` (checks per-g panic
    state survives a move to another worker);
  * `time.Sleep` ordering among many goroutines; sleeping goroutines do
    not count as deadlocked; `Sleep` + deadlock after the timer fires;
  * a goroutine blocked in a stdin read while others make progress
    (`GBC_MAXPROCS=1`);
  * a CPU-bound goroutine with `GBC_MAXPROCS=2` does not stall a
    channel-driven pair (documents cooperative scheduling);
  * stack overflow in a goroutine → the fatal message, status 2;
  * `-stack=` size honored; destructors on goroutine exit still run.
* `GBC_MAXPROCS=1` and `=4` runs of the whole concurrency fixture set
  (catches ordering assumptions).
* ASan + UBSan and TSan runs of the run fixtures under `-sched=user`.
* Fuzz: none new (no front-end change); the scheduler gets a randomized
  stress test (random spawns, sends, selects, sleeps, mutex sections) with
  a fixed seed list in `internal/driver`.
* GC-free dependency test for the new backend.

## Performance targets (recorded, not exit criteria for safety)

| benchmark | today | target |
|---|---|---|
| pingpong | 2.40 s | ≤ 0.30 s (≤ 2× Go) |
| workerpool | 0.26 s | ≤ 0.15 s |
| new: spawn/join 1M goroutines | (threads: ~10 s est.) | within 3× Go |
| new: daisy chain 100k | (threads: thread limit) | runs; within 3× Go |
| memory per idle goroutine | 8 MB virtual / ~8 KiB RSS | 256 KiB virtual / ~8 KiB RSS |

Single-goroutine programs must not get slower: programs without `go`
statements do not link the scheduler (as today with `GBC_THREADS`), and
the extra cost of `gbc_getg()` in the panic check is measured on the
existing non-concurrent benchmarks.

## Compatibility impact

None at the language level. Observable runtime differences: goroutines
may now run in a different interleaving (programs whose output depends on
scheduling were already nondeterministic); a goroutine needing more than
the stack size crashes with a clear message where it previously had 8 MB;
a CPU-bound goroutine can delay others on the same worker.

## Decisions made

All five recommendations were accepted (2026-11-14): `-sched=user` is
the default and `-sched=threads` remains; goroutine stacks are 256 KiB
reserved (`-stack`, `GBC_STACK`); scheduling is cooperative with
`runtime.Gosched`; M15.1–M15.4 were implemented in order; the `runtime`
package has `Gosched`, `NumGoroutine` and `GOMAXPROCS` (query only).

## Implementation

Code: `runtime/gbc_rt.h` (`GBC_USCHED` section, selected for x86-64
Linux unless `-DGBC_SCHED_THREADS`), `runtime/gbc_std.h` (syscall
wrappers, `time.Sleep`, `runtime` externs), `stdlib/_src/runtime`,
`internal/driver` (`-sched`, `-stack`, C flags), `cmd/gbc`.

Where it differs from the design above:

* **Targets.** Only x86-64 Linux has the assembly switch. Other targets
  build with the thread backend (no `ucontext` fallback: its
  `sigprocmask` system call per switch would cost as much as the futex
  handoff it replaces). aarch64 needs its own `gbc_swapctx` and
  `gbc_gs` (thread-pointer read) — about 30 lines.
* **Per-goroutine state is not thread-local at all.** The design saved
  and restored thread-locals on every switch. ThreadSanitizer showed why
  that is unsound: compilers compute a thread-local *address* once per
  function, and a call that parks can resume the goroutine on another
  thread, after which the cached address names the old thread's
  variable. The panic state and allocation counters therefore live in a
  `gbc_gstate` per goroutine; generated code reaches them through
  `gbc_gs()`, a volatile-asm read of the worker's `gbc_curgs` pointer,
  which the compiler cannot cache across a call. The runtime finds its
  worker the same way (`gbc_getm()`). Cost: one extra load per panic
  check; no measurable change on the concurrent benchmarks.
* **Run queues (M25; M15 had one global FIFO under the scheduler lock).**
  As designed: per-worker 256-entry rings, lock-free for the owner, CAS
  for thieves, plus `runnext`; an idle worker steals half of a random
  victim's queue, and another worker's `runnext` only after it has stayed
  unrun for 3 µs while that worker runs. A global queue (overflow,
  goroutines readied by a worker without a P, yields) has its own lock
  (`gbc_qmu`, which also guards the idle-worker list and the shared
  goroutine cache); it is taken first every 61st switch for fairness.
  **One** worker spins at a time (up to 50 µs), not up to P/2 as in Go:
  with P/2 spinners, woken mutex waiters migrated to other cores at once
  and `mutexcount` ran 3× slower; a spinner that finds work wakes the
  next if more is queued. A worker that gives up its P rechecks the
  queues, and every worker's `runnext` (as Go's `runqempty` does), and
  wakes a spinner, so no work is left behind a busy worker. (Until a
  maintenance fix of 2026-12-10 it rechecked the queues only: a goroutine
  started by one that then busy-waits for it stayed in that worker's
  `runnext` forever when the last spinner was giving up at that moment.)
* **Post-switch actions (M25).** The scheduler lock is no longer handed
  from goroutine to goroutine across a switch. What must wait until the
  switched-out stack is saved — releasing the lock a goroutine parked
  under, queueing a goroutine after `Gosched` or a system call without a
  P, caching an exited goroutine — is done by the context switched to,
  so no worker can resume a goroutine whose stack is still in use.
* **Locks (M25).** Futex locks (spin, then sleep) rather than pthread
  mutexes: a goroutine locks one on its stack and the context it
  switches to unlocks it, which pthread mutexes and ThreadSanitizer's
  model of them do not allow. `gbc_sched_mu` guards WaitGroup waiters
  (and parks on nil channels); `gbc_tmu` the timers; each
  `mutex[T]`/`rwmutex[T]` has its own wait-queue word, and each channel
  its own lock (M30); `gbc_qmu` the global queue. Order: one of the
  others (a select: all of its channels' locks, in address order), then
  `gbc_qmu`. With `-sched=threads` everything stays under one pthread
  mutex.
* **Channel locks (M30).** A channel's lock word (`gbc_chan.mu`)
  protects its buffer, its wait queues and `closed`; send, receive,
  close and `len` take only that lock, and a goroutine parks under it
  (released after the switch, as above). Wakeups go through the run
  queues (`gbc_ready` takes `gbc_qmu` while the channel lock is held,
  which the order allows). `select` locks the distinct non-nil channels
  of its cases in address order, tries the cases from a random start,
  else links a sudog into every case's queue and parks; the context it
  switches to releases all of those locks, after copying their list off
  the parked stack (the goroutine can be resumed elsewhere as soon as
  the first is released). Each sudog of a parked select is marked; a
  waker that pops one claims the select with a CAS on `g.seldone` (Go's
  `selectDone`): the winner completes that case, a loser unlinks the
  stale sudog and takes the next waiter. The woken select relocks its
  channels and unlinks its remaining sudogs. With `-DGBC_LOCKSTATS`,
  `fanin` and `workerpool` take the scheduler lock 0 times (M25: once
  per send and receive).
* **Contended channel locks (M30 T3).** The lock word sits alone on its
  cache lines (`gbc_chan.pad`): next to the buffer indices and queues,
  spinners slowed the holder (`fanin`, 8 workers, 1.67 s; padded, 0.50
  s, M25's figure). Channel locks then spin with exponential backoff (1,
  2, 4 ... 256 pauses between 20 attempts, a CAS only when the word
  reads free) before sleeping on the futex (`gbc_mu_slow_backoff`):
  `fanin` 0.50 → 0.22 s, `workerpool` 0.13 → 0.07 s. The spin count
  alone (25 to 6400 pauses, M25's CAS-per-pause loop) changed nothing.
  The other locks keep M25's loop: backoff there looked slower on
  `mutexcount`, but that comparison was confounded by an unrelated
  regression found later (a counter sharing `gbc_tnext`'s cache line,
  0a31e8b).
* **Goroutine counts.** Live and parked goroutines share one atomic word
  (`gbc_gcount`; the deadlock check uses the value its own
  read-modify-write returns).
* **Global layout.** The scheduler's globals are one structure
  (`gbc_sched_globals`) grouped by writer, each group on its own 128
  bytes: read-mostly settings (including `gbc_tnext`, read at every
  switch), the global queue under `gbc_qmu`, the spinner counters, the
  timers, start/exit counters, the scheduler lock, the goroutine count.
  Left to the linker the layout moved with unrelated changes: the count
  beside `gbc_tnext` cost `mutexcount` 10–20%, and padding the count
  alone cost `pingpong` 12% on 8 workers (`TestSchedGlobalsLayout`).
  A select's post-switch unlock is out of line (`gbc_unlock_sel`): the
  inline copy cost `pingpong` 7% on 8 workers.
* **WaitGroup (M25).** One atomic word (count and a waiter bit, as Go):
  `wg.Go` and a goroutine's exit are one atomic operation; the scheduler
  lock is taken only to wake a parked `Wait`.
* **Deadlock detection (M25).** `gbc_ngor` and `gbc_nblocked` are
  updated with atomic read-modify-writes, so park, ready and exit check
  them without a global lock.
* **System calls.** `gbc_entersyscall` gives up the P immediately (its
  local queue goes to the global queue, waking a worker) instead of a
  monitor thread retaking it after 20 µs. It also wakes a worker when
  timers are pending and no idle worker is the timer worker: a goroutine
  asleep on the timer heap is in no queue, and only a worker looking for
  work or idle runs the timers (before this fix, main in `time.Sleep`
  never woke once the only worker blocked in `Accept` with
  `GBC_MAXPROCS=1`; `TestSchedNetSleep`, maintenance 2026-12-06). Simpler, and correct for every
  blocking call; `gbc_exitsyscall` takes a free P with one CAS. Wrapped: `os` open/read/write. Since M40
  (0036 decision 4) reads and writes of a regular file take the direct
  path (no handoff: they cannot block indefinitely, and the handoff moves
  the worker's whole run queue to the global queue): `os.OpenFile`
  records whether the descriptor is a regular file (`fstat`), and the
  read/write/pread/pwrite externs take a `direct` flag. `open` (a FIFO
  blocks until its other end opens), `fsync`, and the standard streams,
  pipes, terminals and sockets keep the handoff. `TestSchedBlockingRead`
  (stdin pipe) and `TestSchedBlockingFIFO` (open and read of a named
  pipe) run with one processor and fail if the handoff is removed: the
  blocked goroutine first signals that it runs, since with one processor
  main's loop could otherwise finish before it is scheduled. `fmt` printing
  through stdio's buffer is not wrapped (a full pipe on stdout can stall
  a worker). The thread limit is a fixed 10000; there is no
  `GBC_MAXTHREADS` variable. Since M34 (0050 decision 3) socket calls
  (`accept`, `connect`, reads and writes) take the handoff too and count
  in `gbc_nnetwait`, which the exit path counts as blocked: a goroutine
  waiting on the network when `main` returns is not waited for (the leak
  check is skipped), but it is never reported as deadlocked.
* **Stacks.** Guard area 16 KiB (`-fstack-clash-protection` makes large
  frames probe it). Up to 1024 exited goroutines' stacks are cached;
  with 64 (the first version), creating 1000 goroutines per round
  remapped 936 stacks per round and ran 50× slower. Each live goroutine
  costs two memory mappings (stack + guard), so Linux's default
  `vm.max_map_count` (65530) limits a program to about 32 000 live
  goroutines; beyond that, creation fails with a fatal error naming the
  setting. `gbc build`/`run` warn when a function reachable from a `go`
  statement or `wg.Go` literal (through direct calls, function values and
  closures; not through interface calls or function-value parameters) has
  an estimated frame (the sum of its locals' sizes) over ¼ of the
  `-stack` size (`codegen.LargeGoroutineFrames`). The estimate cannot see
  a larger `GBC_STACK` set at run time.
* **ASan.** Besides the fiber-switch annotations, goroutine stacks are
  registered as LeakSanitizer root regions (LSan scans only the stacks
  threads are running on, so allocations owned by a switched-out
  goroutine — including the main goroutine — looked leaked when a
  program exited from another goroutine).
* **TSan.** Fibers per goroutine, synchronizing switches. TSan cannot
  track tens of thousands of fibers (`sched_daisy` is skipped under it).
* **CET.** Builds use `-fcf-protection=branch`: shadow stacks cannot
  follow hand-made stack switches.
* `time.Sleep(d)` with `d <= 0` returns immediately (as Go), it does not
  yield. `runtime.GOMAXPROCS(n)` with `n != 0` panics: the worker count
  is fixed at start-up (`GBC_MAXPROCS`).

## Unresolved questions

* Per-channel locks (M30) remove the scheduler lock from channel paths,
  but a single hot channel (`fanin`) is still one contended lock;
  lock-free fast paths (Go's for buffered channels) are out of M30's
  scope.
* Backoff for the other futex locks (mutex wait queues, run queue,
  timers): not adopted in M30; worth re-measuring with `perf stat -r 30`
  now that the counter regression is fixed.
* Stack guard cost: with chunked mapping (M31) each new stack still
  costs one `mprotect` for its guard (a mapping split, ~7 µs on Linux
  6.8), ~0.1 s of `daisy`'s 0.20 s (20 000 live goroutines; Go 0.10 s).
  `MADV_GUARD_INSTALL` (Linux 6.13) installs guards without splitting
  mappings; M33 uses it when the kernel has it (see the 2026-12-05
  amendment; unmeasured: the reference machine runs 6.8). M25's report that chunked stacks slowed
  `mutexcount` did not reproduce (M31 T1).
* Preemption (loop back-edge checks or signals) for CPU-bound goroutines.
* A way past `vm.max_map_count` for programs with more than ~32 000 live
  goroutines (grouped stacks without per-stack guards would need stack
  checks in function prologues).
* aarch64 and other targets.
* Whether to expose stack-size per `go` statement (no Go equivalent).
* Signal-based preemption interaction with unwinding-by-flag (0009) if it
  is ever added.

## Amendment (2026-12-05, delegated): guard regions (M33)

Accepted under the human's 2026-12-05 delegation (plan M33-guard-regions).
No user-visible language semantics change; only how the runtime installs
the guard below each goroutine stack.

* **Probe once.** `gbc_sched_init` maps two pages, calls
  `madvise(page, MADV_GUARD_INSTALL)` (advice 102, Linux 6.13+) on the
  first, and unmaps them. Success selects *guard regions*; any error
  (`EINVAL` on older kernels, or a sanitizer runtime that refuses the
  call) selects the existing `mprotect` path. The probe runs before the
  first stack (a worker's scheduler stack) is mapped.
* **Guard regions.** On the fast path each stack's 16 KiB guard is
  installed with `madvise(MADV_GUARD_INSTALL)` on the chunk's mapping:
  no mapping split, so a live goroutine costs no mappings of its own
  (one per 8 MiB chunk) and the `vm.max_map_count` limit (~32 000 live
  goroutines) no longer applies; the stack and guard layout, the chunk
  carving and `munmap` of a released stack (which removes its guard) are
  unchanged. If `MADV_GUARD_INSTALL` fails on a stack after the probe
  succeeded, that stack falls back to `mprotect`.
* **Override.** The `GBC_STACKGUARD` environment variable chooses the
  path: unset or `auto` (probe), `mprotect` (skip the probe, always the
  fallback), `madvise` (require guard regions: if the probe fails the
  program stops with
  `fatal error: runtime: GBC_STACKGUARD=madvise: MADV_GUARD_INSTALL is not available (needs Linux 6.13 or later)`,
  exit status 2). Any other value is treated as `auto`. With
  `GBC_STATS=1` the runtime reports the path in use at exit
  (`gbc: stackguard=madvise` or `gbc: stackguard=mprotect`) when the
  user-space scheduler ran, followed by the stacks line of M66
  (`gbc: stacks new=N warm=N cold=N released=N`: goroutine stacks carved,
  served from a warm cache, served from the cold list, and released to
  it; docs/design/0085-goroutine-stack-reuse.md).
* **Overflow.** A guard region faults with `SIGSEGV` at the touched
  address exactly as a `PROT_NONE` page does, so the handler (an address
  check against `g->stk .. g->stk + GBC_GUARD`) and the fatal error
  `fatal error: goroutine stack overflow (stack size N KiB; ...)` are the
  same on both paths.
* **Sanitizers.** ASan/TSan fiber annotations, LSan root regions and the
  stack bounds given to them are unchanged (they never covered the
  guard). Sanitizer builds probe like any other build.
* **Verification.** Both paths are tested on every machine: the
  `mprotect` path by forcing it (`GBC_STACKGUARD=mprotect`, fixture
  `sched_overflow_mprotect`), the probe by a test that compares its
  result with the running kernel's version (unavailable before 6.13;
  `TestSchedStackGuard`). The guard-region path itself runs only on a
  6.13+ kernel: M33 T2 ran it in a KVM guest (Linux 6.15.11 on the 6.8
  reference machine, `bench/guardvm/run.sh`): the probe chooses it,
  overflow is the same fatal error, 200 000 live goroutines run with the
  default `vm.max_map_count`, and `daisy` is 27–32% faster than with
  `mprotect` but ~9% slower than Go (bar: 5%; docs/performance.md
  "Stack guard regions"). No 6.13+ machine without virtualisation has
  run it yet.
