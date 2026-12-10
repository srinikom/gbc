# Runs inside the guest booted by bench/guardvm/run.sh with
# GUEST=bench/guardvm/m66t3.sh (M66 T3, 0085 decision 3): the guard path
# the probe picks, overflow on each path (new and recycled cold stacks),
# and daisy with one madvise per stack (GBC_STACKGUARD=madvise) and the
# vectored guard install per chunk with the top-page prefault (auto)
# against Go, interleaved, 3 rounds. (T3 measured the prefault as a
# separate variant through a knob since removed; progress/M66.) W workers (default 2: the CPU budget of 2026-12-10 runs the
# guest with 2 vCPUs).
set -o pipefail
W=${W:-2}
export GBC_MAXPROCS=$W GOMAXPROCS=$W
N=${N:-30}
ROUNDS=${ROUNDS:-1 2 3}
echo "=== guard paths"
for m in auto madvise mprotect; do
  echo "--- GBC_STACKGUARD=$m"
  GBC_STATS=1 GBC_STACKGUARD=$m ./stackguard.gbc 2>&1 | grep -v allocs
  GBC_STACKGUARD=$m ./stackguard.gbc overflow 2>&1 | head -1
  GBC_STACKGUARD=$m ./sched_overflow.gbc >/dev/null 2>/tmp/e; echo "sched_overflow exit $?: $(head -1 /tmp/e)"
  GBC_STACKGUARD=$m GBC_MAXPROCS=4 ./sched_overflow_reuse.gbc >/dev/null 2>/tmp/e; echo "sched_overflow_reuse exit $?: $(head -1 /tmp/e)"
  GBC_STATS=1 GBC_STACKGUARD=$m GBC_MAXPROCS=4 ./sched_overflow_reuse.gbc nooverflow 2>&1 | grep -v allocs
done
GBC_STATS=1 ./manyg.gbc 200000 2>&1 | grep -v allocs
for round in $ROUNDS; do
  echo "--- round $round"
  ./tm $N daisy.madvise GBC_STACKGUARD=madvise ./daisy.gbc :: daisy.vec X=1 ./daisy.gbc :: daisy.go X=1 ./daisy.go
  ./tm 10 spawn.madvise GBC_STACKGUARD=madvise ./spawn.gbc :: spawn.vec X=1 ./spawn.gbc :: spawn.go X=1 ./spawn.go
  ./tm 10 goexit.madvise GBC_STACKGUARD=madvise ./goexit.gbc :: goexit.vec X=1 ./goexit.gbc :: goexit.go X=1 ./goexit.go
done
