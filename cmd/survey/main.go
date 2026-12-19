// Command survey compares all one-letter edits of a program with its original.
package main

import (
	"bufio"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strconv"

	"github.com/YesterdaysLemon/triplicate"
)

const alphabet = "ACGT"
const maxLetters = 2000

// Line boundaries matter to the compiler. Ignore whitespace only for counting.
func positions(code []byte) ([]int, error) {
	var offsets []int
	for i, c := range code {
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		case 'A', 'C', 'G', 'T':
			if len(offsets) == maxLetters {
				return nil, fmt.Errorf("source exceeds %d letters", maxLetters)
			}
			offsets = append(offsets, i)
		default:
			return nil, fmt.Errorf("byte %d: expected A, C, G, T or whitespace, got %q", i+1, c)
		}
	}
	if len(offsets) == 0 {
		return nil, fmt.Errorf("empty source")
	}
	return offsets, nil
}

type table [64]int

// Reading a row number in binary from left to right gives q0 through q5.
func outputs(a *triplicate.Assembly) table {
	var results table
	for row := range results {
		var bits [6]bool
		for i := range bits {
			bits[i] = row&(32>>i) != 0
		}
		results[row] = a.Run(bits)
	}
	return results
}

type category string

const (
	rejected    category = "rejected"
	sameRules   category = "same_rules"
	sameOutputs category = "same_outputs"
	drift       category = "drift"
)

type edit struct {
	position      int
	from, to      byte
	kind          category
	changed       int
	witness       string
	before, after int
}

func (e *edit) compare(original, candidate table, equalRules bool) {
	e.kind = sameOutputs
	if equalRules {
		e.kind = sameRules
	}
	for row, result := range candidate {
		if result == original[row] {
			continue
		}
		if e.changed == 0 {
			e.kind = drift
			e.witness = fmt.Sprintf("%06b", row)
			e.before, e.after = original[row], result
		}
		e.changed++
	}
}

func survey(code []byte) ([]edit, error) {
	offsets, err := positions(code)
	if err != nil {
		return nil, err
	}
	base, err := triplicate.Compile(code)
	if err != nil {
		return nil, fmt.Errorf("original program did not compile: %w", err)
	}
	original := outputs(base)
	edits := make([]edit, 0, 3*len(offsets))
	trial := slices.Clone(code)
	for letter, i := range offsets {
		from := code[i]
		for j := range alphabet {
			to := alphabet[j]
			if to == from {
				continue
			}
			e := edit{position: letter + 1, from: from, to: to, kind: rejected}
			trial[i] = to
			if candidate, err := triplicate.Compile(trial); err == nil {
				e.compare(original, outputs(candidate), slices.Equal(base.Rules, candidate.Rules))
			}
			edits = append(edits, e)
		}
		trial[i] = from
	}
	return edits, nil
}

func summary(out io.Writer, letters int, edits []edit) error {
	w := bufio.NewWriter(out)
	count := make(map[category]int)
	var first edit
	for _, e := range edits {
		count[e.kind]++
		if e.kind == drift && first.position == 0 {
			first = e
		}
	}
	fmt.Fprintf(w, "%d letters, %d substitutions, 64 possible inputs\n", letters, len(edits))
	fmt.Fprintf(w, "%5d  rejected by compiler\n", count[rejected])
	fmt.Fprintf(w, "%5d  unchanged rules\n", count[sameRules])
	fmt.Fprintf(w, "%5d  different rules, identical outputs\n", count[sameOutputs])
	fmt.Fprintf(w, "%5d  different outputs\n", count[drift])
	if first.position != 0 {
		fmt.Fprintf(w, "First drift at letter %d (%c -> %c), q0..q5 = %s, result %d -> %d\n",
			first.position, first.from, first.to, first.witness, first.before, first.after)
	}
	return w.Flush()
}

func writeCSV(out io.Writer, edits []edit) error {
	w := csv.NewWriter(out)
	if err := w.Write([]string{"letter", "from", "to", "class", "changed_inputs", "q0_to_q5", "before", "after"}); err != nil {
		return err
	}
	for _, e := range edits {
		var changed, before, after string
		if e.kind != rejected {
			changed = strconv.Itoa(e.changed)
		}
		if e.kind == drift {
			before, after = strconv.Itoa(e.before), strconv.Itoa(e.after)
		}
		if err := w.Write([]string{strconv.Itoa(e.position), string(e.from), string(e.to), string(e.kind),
			changed, e.witness, before, after}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func main() {
	log.SetFlags(0)
	asCSV := flag.Bool("csv", false, "write one row per substitution, with one-based letter positions")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("usage: survey [-csv] FILE")
	}
	f, err := os.Open(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	code, err := io.ReadAll(io.LimitReader(f, triplicate.MaxBytes+1))
	f.Close()
	if err != nil {
		log.Fatal(err)
	}
	edits, err := survey(code)
	if err != nil {
		log.Fatal(err)
	}
	if *asCSV {
		err = writeCSV(os.Stdout, edits)
	} else {
		err = summary(os.Stdout, len(edits)/3, edits)
	}
	if err != nil {
		log.Fatal(err)
	}
}
