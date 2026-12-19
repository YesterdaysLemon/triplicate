# Mirror · a 52-byte quine

A quine is a program that prints its own source with no input. [Mirror](examples/mirror.dna) runs in a separate experimental stack language. The regular Triplicate compiler still produces six-bit decision lists. To check the entire output, including the final newline, run this from the repository root.

```sh
go run ./cmd/print examples/mirror.dna | cmp - examples/mirror.dna
go test ./cmd/print
```

Let `T` be the five instructions `ACA ACC ACG ACT AGA`. Mirror consists of **a literal containing T, followed by T itself**. First the literal puts T on the stack. Duplicate and quote leave two strings, T and the source that would push T. Swap puts the quotation first. Concatenating and printing gives the original program, down to the LF. The compiler hands the machine only decoded instructions. One test clears the source buffer before execution.

| Triplets | Effect |
| --- | --- |
| `AAA (AAC xyz)* AAT` | Push the concatenated data triplets. Each `xyz` can be any triplet, even `AAT`. |
| `ACA` | Duplicate the top string. |
| `ACC` | Replace the top string with the literal that would push it. |
| `ACG` | Swap the top two strings. |
| `ACT` | Concatenate the last two strings, lower first. |
| `AGA` | Print the sole string and a newline. This instruction must come last. |

Spaces above are for reading. Files contain one line of uppercase A, C, G and T, with no spaces. The source and output each fit in 4,096 bytes including LF. The stack holds at most 64 strings, each shorter than 4,096 bytes.
