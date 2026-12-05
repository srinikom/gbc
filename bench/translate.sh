#!/usr/bin/env bash
# M14: translates the Go twins in bench/go/ with `gbc translate`, then
# compares the translated programs with the hand-written GBC versions in
# bench/ and with Go. Usage: bench/translate.sh (from the repository root).
# Prints a markdown table; record results in docs/performance.md.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go build -o "$work/gbc" "$root/cmd/gbc"
now() { date +%s.%N; }
echo "| benchmark | flags | translate (s) | translated run (s) | hand GBC run (s) | go run (s) | output match |"
echo "|---|---|---|---|---|---|---|"
for f in "$root"/bench/go/*.go; do
	name=$(basename "$f" .go)
	flags=""
	[ "$name" = rctree ] && flags="-rc"
	t0=$(now)
	if ! "$work/gbc" translate $flags "$f" > "$work/$name.t.go" 2> "$work/$name.err"; then
		printf "| %s | %s | — | not translated: %s | | | |\n" "$name" "$flags" "$(grep -m1 -o 'cannot translate: [^;]*' "$work/$name.err" | head -c 90)"
		continue
	fi
	t1=$(now)
	"$work/gbc" build -lang=gbc -gbc-syntax -o "$work/$name.t" "$work/$name.t.go"
	"$work/gbc" build -lang=gbc -gbc-syntax -o "$work/$name.h" "$root/bench/$name.go"
	go build -o "$work/$name.go" "$f"
	(cd "$work" && t2=$(now) && GBC_LEAKCHECK=1 "./$name.t" > "$name.t.out" && t3=$(now) &&
		t4=$(now) && GBC_LEAKCHECK=1 "./$name.h" > /dev/null && t5=$(now) &&
		t6=$(now) && "./$name.go" > "$name.go.out" && t7=$(now) &&
		match=no && { cmp -s "$name.t.out" "$name.go.out" && match=yes || true; } &&
		printf "| %s | %s | %.2f | %.2f | %.2f | %.2f | %s |\n" "$name" "$flags" \
			"$(echo "$t1 - $t0" | bc)" "$(echo "$t3 - $t2" | bc)" "$(echo "$t5 - $t4" | bc)" "$(echo "$t7 - $t6" | bc)" "$match")
done
