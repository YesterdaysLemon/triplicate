#!/bin/sh
# Run from the repository root. A fresh scratch directory keeps each stage
# independent of any local examples or executables from previous runs.
set -eu
export GOTOOLCHAIN=local GOWORK=off GOPROXY=off
d=$(mktemp -d)
trap 'rm -rf "$d"' EXIT
go build -o "$d/sprig" ./cmd/sprig
seed=bootstrap/seed.sprig
"$d/sprig" compile "$seed" > "$d/0.dna"
"$d/sprig" run "$d/0.dna" < "$seed" > "$d/1.dna"
"$d/sprig" run "$d/1.dna" < "$seed" > "$d/2.dna"
cmp "$d/0.dna" "$d/1.dna"
cmp "$d/1.dna" "$d/2.dna"
wc -c "$d/"*.dna
"$d/sprig" build -o "$d/seed" "$d/2.dna"
"$d/seed" < "$seed" > "$d/3.dna"
cmp "$d/2.dna" "$d/3.dna"
for name in hello moon factorial quine; do
    src=examples/$name.sprig
    "$d/seed" < "$src" > "$d/$name.dna"
    "$d/sprig" compile "$src" > "$d/reference.dna"
    cmp "$d/reference.dna" "$d/$name.dna"
done
"$d/sprig" run "$d/hello.dna"
"$d/sprig" build -o "$d/quine" "$d/quine.dna"
"$d/quine" > "$d/copy.sprig"
cmp examples/quine.sprig "$d/copy.sprig"
echo "Three generations agree. Four other programs agree. The quine printed its source."
