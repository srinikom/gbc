#!/usr/bin/env bash
# Compares GBC-compiled programs against the Go toolchain on the same source.
# Usage: bench/run.sh   (from the repository root)
# Prints a markdown table; record results in docs/performance.md.
# Programs using GBC-only syntax (e.g. views) have a Go twin in bench/go/.
# GBC programs are built with -release (the whole program as one C file,
# docs/design/0027-build-cache.md); the compile column is that build.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go build -o "$work/gbc" "$root/cmd/gbc"
now() { date +%s.%N; }
echo "| benchmark | gbc compile (s) | gbc run (s) | go run (s) | gbc max RSS (KB) | go max RSS (KB) | output match |"
echo "|---|---|---|---|---|---|---|"
for f in "$root"/bench/*.go; do
	name=$(basename "$f" .go)
	t0=$(now); "$work/gbc" build -lang=gbc -gbc-syntax -release -o "$work/$name.gbc" "$f"; t1=$(now)
	gosrc="$f"; [ -f "$root/bench/go/$name.go" ] && gosrc="$root/bench/go/$name.go"
	go build -o "$work/$name.go" "$gosrc"
	rss() { /usr/bin/time -f "%M" "$@" 2>&1 >/dev/null | tail -1; }
	t2=$(now); GBC_LEAKCHECK=1 "$work/$name.gbc" > "$work/$name.gbc.out"; t3=$(now)
	t4=$(now); "$work/$name.go" > "$work/$name.go.out"; t5=$(now)
	grss=$(rss "$work/$name.gbc" || echo "?")
	orss=$(rss "$work/$name.go" || echo "?")
	match=no; cmp -s "$work/$name.gbc.out" "$work/$name.go.out" && match=yes
	printf "| %s | %.2f | %.2f | %.2f | %s | %s | %s |\n" "$name" \
		"$(echo "$t1 - $t0" | bc)" "$(echo "$t3 - $t2" | bc)" "$(echo "$t5 - $t4" | bc)" "$grss" "$orss" "$match"
done

# Binary sizes (bytes). GBC binaries link libc dynamically by default; Go
# binaries are statically linked and carry the Go runtime (scheduler, GC,
# reflection metadata). The static GBC column links glibc statically for an
# apples-to-apples comparison against Go's self-contained executables.
cc=${CC:-cc}
size() { stat -c %s "$1"; }
echo
echo "| benchmark | gbc | gbc stripped | gbc static stripped | go | go -s -w |"
echo "|---|---|---|---|---|---|"
for f in "$root"/bench/*.go; do
	name=$(basename "$f" .go)
	cp "$work/$name.gbc" "$work/$name.gbc.s" && strip "$work/$name.gbc.s"
	"$work/gbc" emit-c -lang=gbc -gbc-syntax "$f" > "$work/$name.c"
	static="?"
	if "$cc" -O2 -std=gnu11 -fwrapv -fno-strict-aliasing -w -static -s -o "$work/$name.gbc.static" "$work/$name.c" -lm -pthread 2>/dev/null; then
		static=$(size "$work/$name.gbc.static")
	fi
	gosrc="$f"; [ -f "$root/bench/go/$name.go" ] && gosrc="$root/bench/go/$name.go"
	go build -ldflags="-s -w" -o "$work/$name.go.s" "$gosrc"
	printf "| %s | %s | %s | %s | %s | %s |\n" "$name" \
		"$(size "$work/$name.gbc")" "$(size "$work/$name.gbc.s")" "$static" \
		"$(size "$work/$name.go")" "$(size "$work/$name.go.s")"
done

# Panic strategy (docs/design/0009-panics.md): the default unwinds
# (landing blocks, flag tests after calls); -panic=abort compiles the same
# C with GBC_PANIC_ABORT, where the tests fold away.
echo
echo "| benchmark | unwind run (s) | abort run (s) | unwind size | abort size |"
echo "|---|---|---|---|---|"
for f in "$root"/bench/*.go; do
	name=$(basename "$f" .go)
	"$work/gbc" build -lang=gbc -gbc-syntax -release -panic=abort -o "$work/$name.abort" "$f"
	best() { # best of 3 wall-clock runs
		local b=999
		for _ in 1 2 3; do
			local s e d
			s=$(now); "$1" > /dev/null; e=$(now)
			d=$(echo "$e - $s" | bc)
			b=$(echo "if ($d < $b) $d else $b" | bc)
		done
		echo "$b"
	}
	printf "| %s | %.2f | %.2f | %s | %s |\n" "$name" "$(best "$work/$name.gbc")" "$(best "$work/$name.abort")" \
		"$(size "$work/$name.gbc")" "$(size "$work/$name.abort")"
done
