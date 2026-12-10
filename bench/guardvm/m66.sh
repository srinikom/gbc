# Runs inside the guest booted by bench/guardvm/run.sh with
# GUEST=bench/guardvm/m66.sh (busybox sh, cwd /b holding the static
# binaries). M66 (docs/design/0085-goroutine-stack-reuse.md): the stacks
# line, and GBC (guard regions) against Go, interleaved (tm.go, N runs per
# variant), in 3 rounds: goexit, manyg 100000, daisy and the rest of the
# M25 table.
set -o pipefail
export GBC_MAXPROCS=8 GOMAXPROCS=8
N=${N:-30}
echo "=== stacks"
GBC_STATS=1 ./goexit.gbc 2>&1 | grep -v allocs
GBC_STATS=1 ./manyg.gbc 100000 2>&1 | grep -v allocs
for round in 1 2 3; do
  echo "--- round $round"
  for b in goexit daisy spawn pingpong workerpool mutexcount atomiccount parsum fanin; do
    ./tm $N $b.gbc X=1 ./$b.gbc :: $b.go X=1 ./$b.go
  done
  ./tm $N manyg100k.gbc X=1 ./manyg.gbc 100000 :: manyg100k.go X=1 ./manyg.go 100000
done
