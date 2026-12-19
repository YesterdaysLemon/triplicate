# Reading a Sprig executable by hand

A Sprig genome is a portable program for the [cell machine](cell/vm.go). The alphabet and rules are inventions for software. The original [Court](LANGUAGE.md) and [Mirror](QUINE.md) experiments have their own readers. A filename ending in `.dna` alone cannot tell you which machine it belongs to.

## What says hello?

Open [hello.dna](examples/hello.dna). Its first three lines say which bank to load, how to call the entry function, and what that function does.

```text
TTT CGA TTT
TTT CCA CCC CAA TAA TAA TAA CGC TTT
TTT CCA CCC CAC TAA AAC TAA GCC AAA TAA GCA CGC TTT
```

In the body, `AAC TAA` pushes text constant zero, `GCC` prints it, `AAA TAA` pushes integer zero, and `GCA` returns it. The fourth line supplies the string. Move it above the body. The output stays the same because the reference to the string is by number.

Delete the fourth line entirely and the linker refuses to let the program start. Change one of the outer `TTT` spacers to `AAA` and nothing happens. Change `GCC` to `GCG` and the program consumes the text without printing it. You have replaced `print` with `pop`.

## Outside a chain

Each physical line begins in frame zero. Ignore horizontal spaces, tabs and carriage returns. Fold lowercase to uppercase. All other characters must be A, C, G or T. Each line must contain a whole number of triplets.

- Exactly one `CGA` or `CGT` selector chooses bank A or T.
- `CCA` or `CCT` assigns a chain to A or T. A gate must be followed immediately by `CCC`. The chain ends at `CGC` on the same line. Stray boundaries are errors.
- Other triplets outside chains are inert. The canonical writer emits a spacer at each end of each line, puts the selector first and writes one chain per subsequent line. A line can carry multiple complete chains.

Try two programs with a one-letter switch.

```sh
go build -o sprig ./cmd/sprig
./sprig compile -alt examples/moon.sprig examples/hello.sprig > pair.dna
sed '1s/CGA/CGT/' pair.dna > other.dna
./sprig run pair.dna
./sprig run other.dna
```

Output changes from `Hello, world!` to `Hello, moon!`. Both programs were already there. The selector changes which set of parts gets to run. Changing a spacer, changing a selector and changing an instruction have different consequences.

## Inside a chain

All fields after the role have a defined type. Each number uses one or more triplets. A body interleaves opcodes with their required operands.

| First triplet | Contents after it | Component |
| --- | --- | --- |
| `CAA` | Function ID, arity, number of slots including arguments | Signature |
| `CAC` | Function ID, then instructions until the end marker | Body |
| `CAG` | Text ID, then one number per UTF-8 byte | Text literal |

IDs start at zero and have no gaps within a bank. Match signatures and bodies by ID. Function zero takes no arguments. Each bank has its own function and text tables. A is required, T is optional. The decoder checks every bank present, including inactive code. It rejects duplicate parts, missing partners, invalid UTF-8 and bad operands. It traces reachable control flow to reject stack underflow, inconsistent stack heights, a return without exactly one result, and falling off a function. Types of actual values are checked at runtime.

[Translation](cell/genome.go) builds components, linking joins them, and [validation](cell/model.go) checks their relationships. A decoded `Program` holds only the selected instructions, signatures and text. Preserve the original genome if the other bank or the spacers matter.

## Numbers

Use A, C, G, T for 0, 1, 2, 3. A number triplet `Txy` contributes `4x + y`. Values 0–7 terminate and 8–15 mean “subtract eight and read another digit.” Combine the digits in base eight, least significant first. Reject redundant high zeros and values beyond 64 bits. For example `TGA TGC TAC` gives `0 + 1×8 + 1×64 = 72`, the byte for H.

Only the operand of `int` uses a signed mapping. Encode nonnegative `n` as `2n`, and negative `n` as `−2n−1`. All IDs, indices, counts and bytes are unsigned.

## All 32 instructions

The last two letters give the column and row within each group of 16. The table reads left to right. An asterisk marks an instruction that consumes a number from the chain. All other inputs are stack values.

| Prefix | A | C | G | T |
| --- | --- | --- | --- | --- |
| AA | int* | text* | load* | store* |
| AC | add | sub | mul | div |
| AG | mod | neg | eq | ne |
| AT | lt | le | gt | ge |
| GA | not | jump* | false* | call* |
| GC | return | print | pop | input |
| GG | len | at | str | num |
| GT | get | put | read | ord |

Jump targets count instructions from zero inside the current function. The conditional jump consumes the condition. A call takes its argument count from the destination signature, gives each argument a local slot and produces one value. Return from function zero ends execution. See [Sprig](SPRIG.md) for value semantics and limits.

The `build` command emits a temporary Go literal for the selected program, bundles it with the same evaluator and checker, and builds a standalone host executable. Text is quoted as data. The guest has no instruction for invoking Go or inspecting the original source.
