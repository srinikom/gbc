# Runs inside the guest booted by bench/guardvm/run.sh (busybox sh, cwd
# /b holding the static binaries). M33 T2: the stack-guard path, overflow
# under each path, live-goroutine counts, and the M25 table with both
# guard paths and Go, interleaved (tm.go).
set -o pipefail
export GBC_MAXPROCS=8 GOMAXPROCS=8
N=30
echo "=== correctness"
for m in auto mprotect madvise; do
  echo "--- GBC_STACKGUARD=$m"
  GBC_STATS=1 GBC_STACKGUARD=$m ./stackguard.gbc 2>&1 | grep -v allocs
  GBC_STACKGUARD=$m ./stackguard.gbc overflow 2>&1 | head -1; echo "exit $?"
  GBC_STACKGUARD=$m ./sched_overflow.gbc >/dev/null 2>/tmp/e; echo "sched_overflow exit $?: $(head -1 /tmp/e)"
done
echo "=== live goroutines (vm.max_map_count=$(cat /proc/sys/vm/max_map_count))"
for n in 30000 40000 100000 200000; do
  for m in madvise mprotect; do
    echo "--- manyg $n GBC_STACKGUARD=$m"
    GBC_STATS=1 GBC_STACKGUARD=$m ./manyg.gbc $n 2>&1 | grep -v allocs; echo "exit $?"
  done
  echo "--- manyg $n go"; ./manyg.go $n; echo "exit $?"
done
echo "=== M25 table: 8 workers, wall-clock seconds, $N interleaved runs per variant"
for round in 1 2 3; do
  echo "--- round $round"
  for b in spawn daisy pingpong workerpool mutexcount atomiccount parsum fanin; do
    ./tm $N $b.gbc-madvise GBC_STACKGUARD=madvise ./$b.gbc :: \
      $b.gbc-mprotect GBC_STACKGUARD=mprotect ./$b.gbc :: $b.go X=1 ./$b.go
  done
done
echo "--- live goroutines, 10 interleaved runs"
./tm 10 manyg30k.madvise GBC_STACKGUARD=madvise ./manyg.gbc 30000 :: \
  manyg30k.mprotect GBC_STACKGUARD=mprotect ./manyg.gbc 30000 :: manyg30k.go X=1 ./manyg.go 30000
./tm 10 manyg100k.madvise GBC_STACKGUARD=madvise ./manyg.gbc 100000 :: manyg100k.go X=1 ./manyg.go 100000
