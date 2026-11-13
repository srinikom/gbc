#!/usr/bin/env bash
# Compares GBC-compiled programs against the Go toolchain on the same source.
# Usage: bench/run.sh   (from the repository root)
# Prints a markdown table; record results in PROGRESS.md.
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
	t0=$(now); "$work/gbc" build -o "$work/$name.gbc" "$f"; t1=$(now)
	go build -o "$work/$name.go" "$f"
	rss() { /usr/bin/time -f "%M" "$@" 2>&1 >/dev/null | tail -1; }
	t2=$(now); GBC_LEAKCHECK=1 "$work/$name.gbc" > "$work/$name.gbc.out"; t3=$(now)
	t4=$(now); "$work/$name.go" > "$work/$name.go.out"; t5=$(now)
	grss=$(rss "$work/$name.gbc" || echo "?")
	orss=$(rss "$work/$name.go" || echo "?")
	match=no; cmp -s "$work/$name.gbc.out" "$work/$name.go.out" && match=yes
	printf "| %s | %.2f | %.2f | %.2f | %s | %s | %s |\n" "$name" \
		"$(echo "$t1 - $t0" | bc)" "$(echo "$t3 - $t2" | bc)" "$(echo "$t5 - $t4" | bc)" "$grss" "$orss" "$match"
done
