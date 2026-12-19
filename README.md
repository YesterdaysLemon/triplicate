# Triplicate

*Please submit all proposed changes to the laws of nature in triplicate.*

**Write a program in Sprig. Run it in four letters.**

```text
fn main() {
    print("Hello, world!")
}
```

[Sprig](SPRIG.md) compiles this into [a digital genome](examples/hello.dna). Triplets become instructions. Separate chains supply a function’s signature, its body and its text. The linker finds their partners by number. The machine can run the resulting program after the source has gone away.

```sh
go build -o sprig ./cmd/sprig
./sprig compile examples/hello.sprig > hello.dna
./sprig inspect hello.dna
./sprig run hello.dna
./sprig build -o hello hello.dna
./hello
```

Use Go 1.23 or later. The tools use only the standard library. For an offline playground, run `sh play.sh > Sprig.html` with Python 3 and open the file in a modern browser. Clear both source editors. Change letter six from A to T. Run it again. The moon has been waiting.

### Does the compiler speak its own language?

The [seed](bootstrap/seed.sprig) reads a small subset of Sprig. It builds a [larger compiler](bootstrap/compiler.sprig) that understands more than the seed does. A Sprig program then rewrites part of that compiler using an operator the seed cannot parse.

**The rewritten compiler rebuilds itself, then rebuilds its ancestor.** The two results match the corresponding Go builds byte for byte. Try **Run bootstrap** in the playground or run `sh bootstrap/verify.sh`. To keep the standalone compiler, run `sh bootstrap/verify.sh sprig-out` with a new directory name. [Read the experiment and its limits](BOOTSTRAP.md#a-compiler-its-parent-cannot-read).

### What happens when a compiler changes its mind?

Teach two copies of the seed that `*` means addition. Both now compile `6 * 7` to the very same program, which prints 13. Let each compiler rebuild itself once. One child still gets 13. The other gets −1.

Try **Run heredity** or run `go test -v -count=1 ./cell -run TestHeredity`. [Follow the changed instruction](HEREDITY.md) to see where the minus sign came from.

| What to try | Reader | Guide |
| --- | --- | --- |
| Write functions, use a loop or compile the compiler | `cmd/sprig` | [Syntax](SPRIG.md) · [32 instructions](GENOME.md) |
| Inspect every possible decision of a tiny court | `cmd/triplicate` | [Court](LANGUAGE.md) |
| Watch a 52-byte program print itself | `cmd/print` | [Mirror](QUINE.md) |

The three machines have distinct grammars. All three use an invented alphabet for software experiments. The compact Court machine below is small enough to let us ask a question about *every possible input*.

## The original question

Two programs in this repository give the same answer to every possible input. They even compile to byte-for-byte identical Go source. Change **letter twelve** in both of them and ask again.

| Program | Input | Before | After |
| --- | --- | ---: | ---: |
| [Court](examples/court.dna) | `000001` | 5 | 6 |
| [Sleeping](examples/sleeping.dna) | `000001` | 5 | 5 |

The two programs differ by one triplet in a dormant answer. Letter twelve selects which answer gets a seat on the court.

**Court**, the first Triplicate experiment, has four letters, six Boolean inputs and seven possible results. Its compiler translates triplets into parts, joins the parts by matching sockets and emits a runnable decision list. You can inspect every step. The entire input space fits in a chessboard.

## Try Court

```sh
go run ./cmd/triplicate examples/court.dna
go run ./cmd/triplicate -emit run -bits 000001 examples/court.dna
go run ./cmd/triplicate -emit json examples/court.dna
go test ./...
```

The first command prints the rules. The second returns `5`. The third shows every part, including the one that sat this case out.

### Compile both, then perturb them

In a POSIX shell, run the following from the repository root.

```sh
d=$(mktemp -d)
for name in court sleeping; do
    file="examples/$name.dna"
    go run ./cmd/triplicate -emit go "$file" > "$d/$name.go"
    sed '1s/CGA/CGT/' "$file" > "$d/$name-flipped.dna"
    go run ./cmd/triplicate -emit run -bits 000001 "$d/$name-flipped.dna"
done
cmp "$d/court.go" "$d/sleeping.go"
go build -o "$d/court" "$d/court.go"
"$d/court" 000001
```

You should see `6` and `5`. The comparison succeeds silently. The original standalone executable prints `5`. The generated Go has no dependency on this repository.

## One rule under a magnifying glass

Consider the sixth socket, `ACC`, in Court. Read one row at a time.

| Chromosome | Source fragment | Contribution |
| --- | --- | --- |
| 1 | `CGA` | Select bank A |
| 1 | `CCC TGC AAA AAC AAG AAT ACA ACC ACG GGG` | Set priority, with ACC sixth |
| 2 | `CCC TAC ACC GTG GGG` | Ask question 5 at ACC |
| 3 | `CCA CCC TCC ACC GTG GGG` | In bank A, answer 5 |
| 3 | `CCT CCC TCC ACC GGA GGG` | In bank T, answer 6 |

The switch sits outside every translated chain. Changing it leaves all the parts intact and changes which ones can assemble. Try moving the third chromosome above the first. That has no effect. Swap two sockets in the scaffold and priority moves with them.

The instruction set is invented for software. “Chromosome” means a line of text. “Protein” is the name we give a typed component. All the mechanics live in the [language reference](LANGUAGE.md).

## Experiment 001 · What can the program become?

Change one letter at a time to each of the other three letters. Recompile each variant. Compare every valid variant with its parent on all 64 inputs. The survey counts a substitution once, even when many answers move.

```sh
go run ./cmd/survey examples/court.dna
go run ./cmd/survey examples/sleeping.dna
go run ./cmd/survey -csv examples/court.dna > court.csv
```

| Parent | Substitutions | Rejected | Same rules | Different rules, same outputs | Changed outputs |
| --- | ---: | ---: | ---: | ---: | ---: |
| Court | 1,179 | 730 | 418 | 0 | 31 |
| Sleeping | 1,179 | 729 | 420 | 0 | 30 |

These are exact counts for two 393-letter texts under this grammar. The experiment measures sensitivity to single substitutions. It assigns no fitness score and says nothing about insertions, deletions or other distributions of programs.

**Can two individually silent edits change an answer together?** Yes. Start with Sleeping. Flip the selector on line one. Separately, change the dormant value `GTG` to `GCG` by replacing its middle letter. Each edit alone preserves all 64 answers. Together they make `000001` return `3`. Run `go test -v -run TestTwoSilentEdits`.

## Experiment 002 · Can a program print itself?

A court can only return a digit. To give it something worth saying, we tried a separate output dialect with a stack and an instruction for quoting a value. [Mirror](QUINE.md) uses it to print all 52 bytes of its own source. The running machine gets no access to the original text. The test clears the source buffer before execution.

```sh
go run ./cmd/print examples/mirror.dna | cmp - examples/mirror.dna
```

## Where to start reading

- [triplicate.go](triplicate.go) reads, translates and links.
- [encode.go](encode.go) grows a representative source from an ordered set of rules.
- [emit.go](emit.go) writes a standalone program.
- [cmd/survey](cmd/survey) walks the neighborhood of a program.

The next question I'd try is how many distinct programs one neutral step away can reach a *particular* new behavior in one more step. Two judges can agree on every case and still leave very different courts to their successors.
