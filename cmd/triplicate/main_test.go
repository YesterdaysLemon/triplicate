package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/YesterdaysLemon/triplicate"
)

const court = "../../examples/court.dna"

func TestCourt(t *testing.T) {
	input, err := os.ReadFile(court)
	if err != nil {
		t.Fatal(err)
	}
	a, err := triplicate.Compile(input)
	if err != nil {
		t.Fatal(err)
	}
	emit := func(args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := run(append(args, court), &out, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("%q: exit %d, stderr %s", args, code, &stderr)
		}
		return out.String()
	}

	const listing = `if q0 then 0
if q1 then 1
if q2 then 2
if q3 then 3
if q4 then 4
if q5 then 5
else 6
`
	if got := emit(); got != listing || got != emit("-emit", "rules") {
		t.Errorf("unexpected rule listing %q", got)
	}
	source, err := a.GoSource()
	if err != nil || emit("-emit", "go") != string(source) {
		t.Errorf("Go source mismatch (error %v)", err)
	}
	document, err := json.MarshalIndent(a, "", "  ")
	if err != nil || emit("-emit", "json") != string(document)+"\n" {
		t.Errorf("JSON mismatch (error %v)", err)
	}
	for n := range 64 {
		var bits [6]bool
		for i := range bits {
			bits[i] = n&(32>>i) != 0
		}
		arg := fmt.Sprintf("%06b", n)
		if got, want := emit("-emit", "run", "-bits", arg), fmt.Sprintln(a.Run(bits)); got != want {
			t.Errorf("%s: got %q, want %q", arg, got, want)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		nil, {court, court}, {"-emit", "unknown", court},
		{"-emit", "run", court}, {"-bits", "000001", court},
		{"-emit", "run", "-bits", "00000x", court},
		{"-emit", "run", "-bits", "11111", court},
		{"-emit", "run", "-bits", "1111111", court},
	} {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 2 || out.Len() != 0 || stderr.Len() == 0 {
			t.Errorf("%q: expected usage error, got %d, stdout %q, stderr %q", args, code, out.String(), stderr.String())
		}
	}
}
