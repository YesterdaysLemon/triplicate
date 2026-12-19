# Can a compiler pass on a new rule?

Two compilers agree that six times seven is thirteen. They produce byte-for-byte identical programs to say so. Ask each to compile its own source once, then ask their children the same question.

One says thirteen. The other says minus one.

Run [the experiment](cell/heredity_test.go) from the repository root with Go 1.23 or later.

```sh
go test -v -count=1 ./cell -run '^TestHeredity$'
```

## The family tree

The [seed compiler](bootstrap/seed.sprig) doubles a number when writing a nonnegative integer literal. Make two copies. One uses the original `arg * 2`. The other uses `arg + arg`. Both compile this probe to a program that prints 42.

```text
fn main() { print(6 * 7) }
```

Now give each compiler its own source with one change. Replace `operator("*", 6, 6)` with `operator("*", 6, 4)`. This keeps the precedence of multiplication and tells the compiler to emit addition instead. In each compiled file exactly one letter changes, T to G at letter 4,382 in this version, counting from one and skipping whitespace.

For each generation, run the compiler on the probe and execute the program it produces. Separately, run that compiler on the same edited source to make its successor.

| Compiler used for the probe | Writer uses `arg * 2` | Writer uses `arg + arg` |
| --- | ---: | ---: |
| Original | 42 | 42 |
| First with the new rule | 13 | 13 |
| Child | −1 | 13 |
| Grandchild | Rejects the probe | 13 |

## Why minus one?

The first edited compiler already knows how to turn `*` into addition. Its own writer was built under the old rule, so it still doubles numbers correctly. It emits instructions for `6 + 7`.

When compiling itself, it applies the new rule to its own writer. Its child calculates `arg + 2` where the original calculated `arg * 2`. The machine still uses the same [signed number format](GENOME.md#numbers). An even code means half its value. An odd code means the negative of half the next even number.

| Literal | Correct code | Child writes | Machine reads |
| --- | ---: | ---: | ---: |
| 6 | 12 | 8 | 4 |
| 7 | 14 | 9 | −5 |

The machine adds 4 and −5. It gets −1.

The next generation inherits the same error in the compiler's own literals. The ASCII check uses 127. The child writes 129, which decodes as −65. The grandchild passes structural validation, then rejects the very first character of the probe with `Token 0 - the seed reads ASCII`.

## Keeping the rule

The second writer uses addition to double its numbers. Changing the meaning of `*` leaves that calculation intact. In four successive recompilations the entire compiler stayed identical, all 22,516 bytes, and every probe printed 13.

That is a [fixed point](BOOTSTRAP.md) for this source on this machine. It is also a warning about testing a compiler only on the programs it produces today. The first two edited compilers agreed down to the last byte of the probe. Their disagreement surfaced when the program they compiled was themselves.
