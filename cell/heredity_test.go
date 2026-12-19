package cell

import (
	"bytes"
	"strings"
	"testing"
)

// The two compilers differ in whether they rely on the operator they
// redefine. Give each successive compiler the same edited source.
func TestHeredity(t *testing.T) {
	const probe = "fn main() { print(6 * 7) }"
	seed := example(t, "bootstrap/seed")
	original := fromGo(t, seed)
	check := func(compiler []byte, want string) []byte {
		t.Helper()
		program := executeGenome(t, compiler, probe)
		got := string(executeGenome(t, program, ""))
		if got != want+"\n" {
			t.Fatalf("got %q, want %s", got, want)
		}
		t.Logf("6 * 7 gives %s", want)
		return program
	}
	edit := func(writer string) (string, []byte) {
		t.Helper()
		src := strings.Replace(seed, "arg * 2", writer, 1)
		parent := executeGenome(t, original, src)
		check(parent, "42")
		edited := strings.Replace(src, `operator("*", 6, 6)`, `operator("*", 6, 4)`, 1)
		current := executeGenome(t, parent, edited)
		i := 0
		for i < len(parent) && i < len(current) && parent[i] == current[i] {
			i++
		}
		if len(parent) != len(current) || i == len(parent) || parent[i] != 'T' ||
			current[i] != 'G' || !bytes.Equal(parent[i+1:], current[i+1:]) {
			t.Fatal("expected exactly one T to G substitution")
		}
		letter := 1
		for _, c := range parent[:i] {
			if strings.IndexByte("ACGT", c) >= 0 {
				letter++
			}
		}
		t.Logf("%s: T to G at letter %d", writer, letter)
		return edited, current
	}

	src, first := edit("arg * 2")
	program := check(first, "13")
	child := executeGenome(t, first, src)
	check(child, "-1")
	grandchild, err := Decode(executeGenome(t, child, src))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = Run(grandchild, strings.NewReader(probe), &out)
	if err == nil || out.String() != "Token 0 - the seed reads ASCII\n" {
		t.Fatalf("expected ASCII rejection, got %q, %v", out.String(), err)
	}
	t.Logf("grandchild: %s", strings.TrimSpace(out.String()))

	repaired, current := edit("arg + arg")
	if !bytes.Equal(program, check(current, "13")) {
		t.Fatal("first probe genomes differ")
	}
	for i := 1; i <= 4; i++ {
		next := executeGenome(t, current, repaired)
		if !bytes.Equal(current, next) {
			t.Fatalf("generation %d changed", i)
		}
		current = next
		check(current, "13")
	}
	t.Logf("four identical recompilations (%d bytes each)", len(current))
}
