# Triplicate · Language reference 0.1

Triplicate describes finite, ordered decision lists. All identifiers below are fictional digital opcodes. It uses no biological translation tables, chemistry or external services.

## 1. Read

Each nonempty line is an independent chromosome. Remove ASCII spaces, tabs and carriage returns within a line, accept uppercase or lowercase A, C, G, T, and read triplets from the left. A short final triplet is an error. Lines cannot share an open chain. Raw and normalized source are each capped at 16 KiB. Normalization prints uppercase triplets separated by spaces, one chromosome per line with a trailing newline.

Outside a chain, read each triplet according to this table.

| Triplet | Meaning |
| --- | --- |
| `CGA` or `CGT` | Set the global selector to A or T. Exactly one per program. |
| `CCA` or `CCT` | Gate the immediately following chain on selector A or T. The next triplet must be `CCC`. |
| `CCC` | Open a chain, continuing through the first `GGG` on this chromosome. A nested opening fails. |
| Any other triplet | Inert spacer, including an isolated `GGG`. |

An ungated chain is always active. A spacer has no effect while it remains a spacer. A substitution can turn one into a control token. A change of length inside a line can shift the rest of its frame. Chromosomes can be moved as whole lines.

## 2. Translate

The compiler checks every chain, including dormant chains. Each triplet in a body contributes one typed residue. An opening and a closing delimiter surround each body.

| Body | Protein |
| --- | --- |
| `TGC socket socket …` | A scaffold with 2 to 7 ordered sockets |
| `TAC socket value` | One question |
| `TCC socket value` | One answer |

A socket is any triplet beginning with A. Its full spelling is its address. A value is one of the following synonym pairs.

| Number | Spellings |
| ---: | --- |
| 0 | GAA GAC |
| 1 | GAG GAT |
| 2 | GCA GCC |
| 3 | GCG GCT |
| 4 | GTA GTC |
| 5 | GTG GTT |
| 6 | GGA GGC |

## 3. Assemble

Select all ungated proteins and the gated proteins matching the global selector. Require one active scaffold. In scaffold order, consume exactly one active question and one active answer at each socket. Reject repeated scaffold sockets, duplicate active parts, missing partners, orphans and missing scaffolds. Dormant parts do not participate in these checks.

Each assembled pair yields `Rule{Test, Result}`. Every test occurs at most once. Test 6 is mandatory in the last pair and forbidden elsewhere. It always matches. The other tests read bits q0 through q5 from left to right. Return the first matching result. There is no implicit fallback.

A small program that returns 2 when q0 is set and 4 otherwise follows.

```text
CGA CCC TGC AAA AAC GGG
CCC TAC AAA GAA GGG CCC TAC AAC GGA GGG
CCC TCC AAA GCA GGG CCC TCC AAC GTA GGG
```

## 4. Observe

`Compile` returns the normalized source, control setting, count of spacers, translated parts with one-based positions, and active rules. `Run` executes the rules. `GoSource` emits standalone Go including a six-bit input reader. `Encode` chooses one representative for a valid rule list. For valid lists `Compile(Encode(rules)).Rules == rules` in the sense of element-wise equality. Going back from rules loses dormant parts, synonyms, spacing and ordering of chromosomes. Save the source when those matter.

The separate survey tool accepts uppercase files with up to 2,000 letters. It numbers letters from one, ignoring whitespace in coordinates and preserving the original line boundaries during recompilation. Its notion of output equivalence covers every six-bit input. Access order, timing and source identity are distinct observations.
