package cell

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func example(t *testing.T, path string) string {
	t.Helper()
	src, err := os.ReadFile("../" + path + ".sprig")
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

func fromGo(t *testing.T, src string) []byte {
	t.Helper()
	p, err := Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The only bridge between generations is the output stream. The child
// receives a source text as stdin, with no access to the host compiler.
func executeGenome(t *testing.T, genome []byte, input string) []byte {
	t.Helper()
	p, err := Decode(genome)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Run(p, strings.NewReader(input), &out); err != nil {
		t.Fatalf("%v (output %q)", err, out.String())
	}
	return out.Bytes()
}

func TestBootstrap(t *testing.T) {
	seed := example(t, "bootstrap/seed")
	zero := fromGo(t, seed)
	current := zero
	for i := 1; i <= 2; i++ {
		current = executeGenome(t, current, seed)
		if !bytes.Equal(zero, current) {
			t.Fatalf("generation %d differs from the reference", i)
		}
		t.Logf("generation %d identical (%d bytes)", i, len(current))
	}
	for _, name := range []string{"hello", "moon", "factorial", "quine"} {
		t.Run(name, func(t *testing.T) {
			src := example(t, "examples/"+name)
			dna := executeGenome(t, current, src)
			if !bytes.Equal(fromGo(t, src), dna) {
				t.Fatal("the two compilers disagree")
			}
			input, want := "", "Hello, world!\n"
			switch name {
			case "moon":
				want = "Hello, moon!\n"
			case "factorial":
				input, want = "6\n", "720\n"
			case "quine":
				want = src
			}
			got := executeGenome(t, dna, input)
			if string(got) != want {
				t.Fatalf("unexpected output %q", got)
			}
		})
	}
}
