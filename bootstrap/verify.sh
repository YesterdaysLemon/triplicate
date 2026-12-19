#!/bin/sh
# Run from the repository root. A fresh scratch directory keeps each stage
# independent of any local examples or executables from previous runs.
set -eu
if [ "$#" -gt 1 ]; then
    echo "usage: sh bootstrap/verify.sh [new-directory]" >&2
    exit 2
fi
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

# The original seed builds a compiler for a language larger than its own.
compiler=bootstrap/compiler.sprig
"$d/seed" < "$compiler" > "$d/compiler.dna"
"$d/sprig" compile "$compiler" > "$d/reference.dna"
cmp "$d/compiler.dna" "$d/reference.dna"
"$d/sprig" run "$d/compiler.dna" < "$compiler" > "$d/self.dna"
cmp "$d/compiler.dna" "$d/self.dna"

# Use a Sprig program to put a new construct into the compiler itself.
"$d/sprig" run "$d/self.dna" < bootstrap/rewrite.sprig > "$d/rewrite.dna"
"$d/sprig" run "$d/rewrite.dna" < "$compiler" > "$d/next.sprig"
if "$d/seed" < "$d/next.sprig" > "$d/rejection" 2>&1; then
    echo "The seed unexpectedly accepted the rewritten compiler" >&2
    exit 1
fi
grep 'expected name' "$d/rejection"
"$d/sprig" run "$d/self.dna" < "$d/next.sprig" > "$d/next.dna"
"$d/sprig" compile "$d/next.sprig" > "$d/reference.dna"
cmp "$d/next.dna" "$d/reference.dna"
"$d/sprig" build -o "$d/sprigc" "$d/next.dna"
"$d/sprigc" < "$d/next.sprig" > "$d/rebuilt.dna"
cmp "$d/next.dna" "$d/rebuilt.dna"
"$d/sprigc" < "$seed" > "$d/ancestor.dna"
cmp "$d/ancestor.dna" "$d/0.dna"
wc -c "$d/compiler.dna" "$d/next.dna"
echo "The rewritten compiler reproduced itself and rebuilt its ancestor."
if [ "$#" = 1 ]; then
    # Refuse to replace an existing destination.
    case "$1" in
        /*) dest=$1 ;;
        *) dest=./$1 ;;
    esac
    mkdir "$dest"
    cp "$d/sprigc" "$d/next.sprig" "$d/next.dna" "$dest/"
    echo "Saved the standalone compiler, source and genome in $dest"
fi
