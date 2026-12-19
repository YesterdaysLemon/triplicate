# Sprig

Sprig is a small language for writing Triplicate programs. Compile a `.sprig` source file into a digital `.dna` file, then inspect its instructions, run it, or build a standalone executable.

## First run

Start in the repository root with Go 1.23 or later. The following commands build the tool and run [hello.sprig](examples/hello.sprig).

```sh
go build -o sprig ./cmd/sprig
./sprig compile -o hello.dna examples/hello.sprig
./sprig check hello.dna
./sprig run hello.dna
```

Expect `ok` from the checker and `Hello, world!` from the program. Open `hello.dna` to see the encoded instructions. Run `./sprig inspect hello.dna` to see the same program as a numbered listing.

## Count repeated characters

Save this program as `count.sprig`. It prints each character and the number of times it has appeared so far.

```text
fn main() {
    let line = input()
    let i = 0
    while i < len(line) {
        let c = at(line, i)
        print(c + " " + str(bump(c)))
        i = i + 1
    }
}

fn bump(key) {
    let n = get(key) + 1
    put(key, n)
    return n
}
```

Compile it and pass a three-character word to standard input.

```sh
./sprig compile -o count.dna count.sprig
printf 'été\n' | ./sprig run count.dna
```

The second occurrence of `é` increments its own counter.

```text
é 1
t 1
é 2
```

Each call to `bump` gets a fresh local `n`. The dictionary survives across calls. Run the command again and the counts start over.

## Functions and statements

Execution starts at `fn main() { ... }`. Functions can call themselves or functions defined later. Arguments evaluate from left to right, and the compiler checks the argument count. A standalone call discards its result. Use `return expression` to return early. Falling off the end returns integer zero. The runtime discards the result of `main`.

- `let x = expression` declares a local. Names must be unique within a block. Parameters share the function body's scope.
- `x = expression` changes the nearest visible `x`. A new `let` inside a branch or loop can hide an outer name. Its initializer still sees the outer name.
- `if condition { ... } else if condition { ... } else { ... }` runs the first matching branch. Both kinds of `else` are optional.
- `while condition { ... }` tests before each iteration. Braces are required around the body of every loop and branch.
- `print(value)` writes one value followed by a newline. It is a statement, so it cannot appear inside an expression.

Names are case-sensitive. Start with a Unicode letter or `_`, then use letters, underscores or ASCII digits. The keywords are `fn`, `let`, `if`, `else`, `while`, `return` and `print`. Built-in function names cannot be redefined as functions. Semicolons are optional. Use `//` for line comments or `/* ... */` for block comments.

## Values and operators

Values are signed 64-bit integers or UTF-8 text. Integer literals are decimal even with leading zeros. Double-quoted strings accept Go escapes such as `\n`, `\"`, `\\` and `\u00e9`. The decoded string must be valid UTF-8.

Only `0` and `""` are false. The text `"0"` is true. Comparisons and logical operators return integer `0` or `1`. Logical operators short-circuit, so `i < len(s) && at(s, i) == "x"` skips the lookup at the end of the string.

Operators in each row bind more tightly than the rows below. Binary operators of equal precedence group left to right. Parentheses override the order.

| Operators | Meaning |
| --- | --- |
| `!` and unary `-` | Logical negation and integer negation |
| `*` `/` `%` | Multiply, divide toward zero, take remainder |
| `+` `-` | Add or subtract integers. Use `+` to join two strings |
| `<` `<=` `>` `>=` | Compare integers numerically or strings in UTF-8 byte order |
| `==` `!=` | Compare for equality. Values of different types are unequal |
| `&&` | Logical AND |
| `\|\|` | Logical OR |

Arithmetic overflow wraps. Division or remainder by zero stops the program. Use explicit conversions when mixing types. For example, `"score " + str(3)` works and `"score " + 3` fails at runtime.

## Built-in functions

| Call | Result |
| --- | --- |
| `input()` | Next line of standard input with the LF or CRLF removed. A blank line and end of input both give `""` |
| `read()` | All remaining standard input, including line endings. Waits for end of input |
| `len(s)` | Number of Unicode code points in text `s` |
| `at(s, i)` | One code point as text, starting at index zero. An index outside the string is an error |
| `ord(c)` | Integer value of a single Unicode code point, as in `ord("é")` → `233` |
| `str(x)` | Decimal representation of an integer, or unchanged text |
| `num(x)` | Signed decimal text parsed as an integer, or an unchanged integer. Spaces and out-of-range values are errors |
| `get(key)` | Value stored under a text key, or integer zero if absent |
| `put(key, value)` | Stores the value in the shared dictionary and returns it |

## More commands

The [factorial example](examples/factorial.sprig) reads an integer and uses recursion. Both runs below print `720`. The `build` command uses Go to package the selected program and its interpreter together. The executable runs without Go or the original files.

```sh
./sprig compile examples/factorial.sprig > fact.dna
printf '6\n' | ./sprig run fact.dna
./sprig build -o fact fact.dna
printf '6\n' | ./fact
```

Place flags before the input filename. Without `-o`, `compile` writes to standard output. To include a second program, use `./sprig compile -alt examples/moon.sprig -o pair.dna examples/hello.sprig`. Both programs must pass validation. The first runs by default. See [the file format](GENOME.md) for how the selector works and [the bootstrap guide](BOOTSTRAP.md) to build a standalone compiler written in Sprig. The original seed reads a smaller dialect. Its descendant can read the examples on this page.

## Diagnostics and limits

Syntax errors include the line and column. The `check` command validates program structure and stack use. Errors that depend on values surface during execution.

Try feeding `abc` to the factorial example. To trace the resulting `function 0 pc 1 (num)` error, run `./sprig inspect fact.dna` and find instruction `001` under `fn 0`. Function zero is always `main`. Here the `num` instruction tried to parse a line with no digits.

| Resource | Limit |
| --- | --- |
| Source and parser | 1 MiB per source file and 256 nesting levels across blocks, conditionals and expressions |
| Encoded file | 24 MiB total |
| Each program | 4,096 functions, 262,144 instructions and 65,536 slots per function including parameters |
| Text constants | 65,536 distinct strings totaling at most 1 MiB per program |
| Execution | 10,000,000 steps, counting each instruction and each non-parameter slot initialized on entry |
| Active calls | 1,024 frames and 65,536 values across locals, arguments and operands |
| Dictionary | 65,536 distinct keys of up to 256 bytes each |
| Input and output | 1 MiB of UTF-8 per input call and 16 MiB total output including newlines |
| Text processing | 64 MiB of new text and 1 GiB of text work per run |

Text budgets are cumulative. Repeatedly appending to a growing string charges the whole result each time. Indexing non-ASCII text charges the entire string on every lookup. For long reports, printing each completed line directly saves repeated copying.
