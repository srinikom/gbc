#!/usr/bin/env bash
# Build times over the C tree (docs/performance.md, M51 T13): cold (empty
# object and lowering cache), warm (nothing changed) and after one-line
# edits, for a generated 50-package module (bench/module_gen.py; Go input)
# and each bench program (GBC input). Median of RUNS (default 3) runs.
# Usage: bench/buildtime.sh [gbc ...]   (from the repository root; default:
# the gbc built from this tree). Each gbc gets its own columns.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
runs=${RUNS:-3}
if [ $# -eq 0 ]; then
	go build -o "$work/gbc" "$root/cmd/gbc"
	set -- "$work/gbc"
fi
now() { date +%s.%N; }
median() { sort -n | awk '{a[NR]=$1} END {printf "%.2f", a[int((NR+1)/2)]}'; }
# build GBC SRC LANG: time one build with the cache in $work/cache
build() {
	local t0 t1
	t0=$(now)
	GBC_CACHE="$work/cache" "$1" build -lang="$3" -o "$work/prog" "$2" >/dev/null
	t1=$(now)
	echo "$t1 - $t0" | bc
}
# measure GBC SRC LANG FILE BODYSED [APIFILE APISED]: prints "cold warm
# body api"
measure() {
	local g=$1 src=$2 lang=$3 file=$4 body=$5 afile=${6:-} api=${7:-}
	local c=() w=() b=() a=()
	for _ in $(seq "$runs"); do
		rm -rf "$work/cache"
		cp "$file" "$work/orig"
		c+=("$(build "$g" "$src" "$lang")")
		w+=("$(build "$g" "$src" "$lang")")
		sed -i "$body" "$file"
		b+=("$(build "$g" "$src" "$lang")")
		cp "$work/orig" "$file"
		if [ -n "$api" ]; then
			build "$g" "$src" "$lang" >/dev/null # back to the cached state
			cp "$afile" "$work/aorig"
			sed -i "$api" "$afile"
			a+=("$(build "$g" "$src" "$lang")")
			cp "$work/aorig" "$afile"
		fi
	done
	printf "%s %s %s %s" "$(printf "%s\n" "${c[@]}" | median)" "$(printf "%s\n" "${w[@]}" | median)" \
		"$(printf "%s\n" "${b[@]}" | median)" "$( [ -n "$api" ] && printf "%s\n" "${a[@]}" | median || echo -)"
}
python3 "$root/bench/module_gen.py" "$work/big" 50
echo "| program | gbc | cold (s) | warm (s) | body edit (s) | API edit (s) |"
echo "|---|---|---|---|---|---|"
for g in "$@"; do
	read -r c w b a <<<"$(measure "$g" "$work/big" auto "$work/big/p25/ops.go" 's/% 1000$/% 999/' \
		"$work/big/p25/types.go" 's/^\tName string$/\tName string\n\tExtra int/')"
	echo "| 50-package module | $(basename "$g") | $c | $w | $b | $a |"
done
for f in "$root"/bench/*.go; do
	name=$(basename "$f" .go)
	cp "$f" "$work/$name.go"
	for g in "$@"; do
		# one-line edit: a comment line after the package clause (every
		# later line moves, so the whole file's unit recompiles)
		read -r c w b a <<<"$(measure "$g" "$work/$name.go" gbc "$work/$name.go" '1a // edited')"
		echo "| $name | $(basename "$g") | $c | $w | $b | - |"
	done
done
