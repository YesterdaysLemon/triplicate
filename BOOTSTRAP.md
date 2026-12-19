# The compiler’s first day at work

We gave the new compiler a copy of its job description, written in the language it was hired to understand.

The job description was [its own source code](bootstrap/seed.sprig).

```sh
sh bootstrap/verify.sh
```

This uses Go 1.23 or later and a POSIX shell. For a portable check of the interpreted stages, run `go test -v -count=1 ./cell -run TestBootstrap`.

## What the experiment does

1. The [Go compiler for Sprig](cell/sprig.go) compiles the seed source, producing genome zero.
2. The machine runs genome zero with that same source on standard input. Its output is genome one.
3. Genome one gets the same assignment and writes genome two.
4. The build command packages genome two as a standalone compiler. That executable reads the same source and writes genome three.

All four files matched byte for byte in our run. Each was 22,516 bytes including spaces and line endings. The script compares the actual files. A compiler could pass this test by always printing one fixed answer.

So the script gives the new compiler four other programs. Both compilers must emit identical files for the two greetings, a recursive factorial and a [quine](examples/quine.sprig). Finally, it builds and runs the quine and compares the result with its entire 1,374-byte source file. No input is needed by the quine.

The distinction is worth keeping. A self-hosting compiler **reads** its own source as one of many possible inputs and emits an executable. A quine **prints** its own source without receiving it as input. In the quine, a literal stores a template with one hole. The code fills that hole with a quoted copy of the template. The earlier [Mirror](QUINE.md) fits a different output language into 52 bytes.

## Try changing the compiler

Build `sprig` as shown in the [tutorial](SPRIG.md), then make a new program for the seed to compile.

```sh
./sprig compile bootstrap/seed.sprig > seed.dna
printf '%s\n' 'fn main() { print(6 * 7) }' | ./sprig run seed.dna > answer.dna
./sprig inspect answer.dna
./sprig run answer.dna
```

Find `operator("*", 6, 6)` in a copy of the seed. Change its last argument to `4`, the opcode for addition. Compile this modified seed with the Go front end and run the experiment again. You should get 13. Its own compiler logic also uses multiplication, so asking that modified seed to compile itself is a different experiment.

## The boundary of the claim

The seed is a working compiler for a **subset** of Sprig. Its scanner, name tables, precedence parser, jump patcher, instruction writer and string table are ordinary Sprig code. No primitive calls out to the Go compiler. The seed uses decimal literals from zero through 2^62−1, ASCII source, simple double-quoted strings with backslash and quote escapes, line comments, one local name table per function, and braced branches. Stick to distinct local names and use them only after declaration in the same or an enclosing block. Use binary arithmetic and comparisons. Spell negation as `0 - x`. Use nested conditionals for short-circuit logic. Omit semicolons.

The reference front end additionally handles Unicode, block scopes, shadowing, more escapes and operators, and stronger diagnostics. Use it to check unfamiliar input. The seed assumes well-formed programs within its subset, has less precise errors, and shares the machine’s resource limits. Its repeated string concatenations and linear search through constants favor small programs.

The virtual machine, validator, native packaging and browser host remain in Go. A matching fixed point is evidence of reproducibility on these inputs. It cannot establish compiler correctness for all programs or eliminate trust in the first compiler and evaluator.
