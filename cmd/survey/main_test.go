package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/YesterdaysLemon/triplicate"
)

func TestPositions(t *testing.T) {
	offsets, err := positions([]byte("A C\tG\r\nT\n"))
	if err != nil || !slices.Equal(offsets, []int{0, 2, 4, 7}) {
		t.Fatalf("read %v, %v", offsets, err)
	}
	for _, bad := range []string{" \n", "a", "A0", strings.Repeat("A", maxLetters+1)} {
		if _, err := positions([]byte(bad)); err == nil {
			t.Fatal("accepted invalid source")
		}
	}
	if _, err := survey([]byte("A")); err == nil {
		t.Fatal("surveyed invalid baseline")
	}
}

func TestComparison(t *testing.T) {
	var before, after table
	var unchanged, equivalent, changed edit
	unchanged.compare(before, after, true)
	equivalent.compare(before, after, false)
	if unchanged.kind != sameRules || equivalent.kind != sameOutputs {
		t.Fatal("lost distinction between rules and outputs")
	}
	after[1], after[63] = 3, 2
	changed.compare(before, after, false)
	if changed.kind != drift || changed.changed != 2 || changed.witness != "000001" || changed.before != 0 || changed.after != 3 {
		t.Fatalf("expected two differences with the first witness, got %+v", changed)
	}
}

func TestCourt(t *testing.T) {
	data, err := os.ReadFile("../../examples/court.dna")
	if err != nil {
		t.Fatal(err)
	}
	offsets, err := positions(data)
	if err != nil {
		t.Fatal(err)
	}
	edits, err := survey(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(edits) != 3*len(offsets) {
		t.Fatalf("got %d edits", len(edits))
	}
	for i, offset := range offsets {
		c := data[offset]
		seen := map[byte]bool{c: true}
		for _, e := range edits[3*i : 3*i+3] {
			if e.position != i+1 || e.from != c || seen[e.to] || !strings.ContainsRune(alphabet, rune(e.to)) {
				t.Fatalf("unexpected edit %+v", e)
			}
			seen[e.to] = true
		}
	}

	// Splitting the first word makes both lines invalid. Flattening the
	// program before compilation would accidentally repair the input.
	split := append([]byte{data[0], '\n'}, data[1:]...)
	if _, err := survey(split); err == nil {
		t.Fatal("lost line boundaries")
	}
}

// If both branches return 0, changing only the question must leave the
// program's answer alone. Exercise this category with a real program.
func TestSameOutputs(t *testing.T) {
	code, err := triplicate.Encode([]triplicate.Rule{{Test: 0, Result: 0}, {Test: 6, Result: 0}})
	if err != nil {
		t.Fatal(err)
	}
	edits, err := survey([]byte(code))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range edits {
		if e.kind == sameOutputs {
			return
		}
	}
	t.Fatal("no equivalent alternative found")
}
