package cell

import (
	"bytes"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

// Start with a single Go translation of the seed. Only Sprig code produces
// the next stages. The reference compiler is used separately as a check.
func rewrittenCompiler(t *testing.T) []byte {
	t.Helper()
	seed := fromGo(t, example(t, "bootstrap/seed"))
	src := example(t, "bootstrap/compiler")
	grown := executeGenome(t, seed, src)
	matchCompiler(t, src, grown)
	self := executeGenome(t, grown, src)
	if !bytes.Equal(self, grown) {
		t.Fatal("compiler built by the seed changed on recompilation")
	}
	t.Logf("seed and self-build match (%d bytes)", len(self))

	tool := example(t, "bootstrap/rewrite")
	rewrite := executeGenome(t, self, tool)
	matchCompiler(t, tool, rewrite)
	next := string(executeGenome(t, rewrite, src))
	old := "fn word(c) {\n    if digit(c) { return 1 }\n    return letter(c)\n}"
	fresh := "fn word(c) { return digit(c) || letter(c) }"
	if next == src || next != strings.Replace(src, old, fresh, 1) {
		t.Fatal("expected exactly one rewrite of word")
	}
	// Prove the new source really is outside the seed's language.
	p, err := Decode(seed)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Run(p, strings.NewReader(next), &out); err == nil || !strings.Contains(out.String(), "expected name") {
		t.Fatalf("expected the seed to reject ||, got %q, %v", out.String(), err)
	}
	after := executeGenome(t, self, next)
	matchCompiler(t, next, after)
	if bytes.Equal(after, grown) {
		t.Fatal("rewriting word should change the instructions")
	}
	child := executeGenome(t, after, next)
	if !bytes.Equal(child, after) {
		t.Fatal("rewritten compiler did not reproduce itself")
	}
	t.Logf("the seed rejected the rewrite, which rebuilt itself (%d bytes)", len(child))
	return child
}

func matchCompiler(t *testing.T, src string, got []byte) {
	t.Helper()
	want := fromGo(t, src)
	if !bytes.Equal(want, got) {
		t.Fatalf("Sprig and Go disagree on %.70q (got %d bytes, want %d)", src, len(got), len(want))
	}
}

func TestRewrite(t *testing.T) {
	compiler := rewrittenCompiler(t)
	// Can the new compiler also go back and build its ancestors?
	for _, name := range []string{"bootstrap/seed", "bootstrap/compiler", "bootstrap/rewrite",
		"examples/hello", "examples/moon", "examples/factorial", "examples/quine"} {
		t.Run(name, func(t *testing.T) {
			src := example(t, name)
			dna := executeGenome(t, compiler, src)
			matchCompiler(t, src, dna)
			if name == "examples/quine" && string(executeGenome(t, dna, "")) != src {
				t.Fatal("quine differs from source")
			}
		})
	}
	long := strings.Repeat("x", 300)
	for _, src := range []string{
		"fn main(){ let " + long + "1=0 let " + long + "2=42 print(" + long + "2) }",
		`fn main(){ print("` + strings.Repeat("a", 4000) + `") }`,
		`fn main(){ print("\360\x9F\x8c\xb1" == "🌱") }`,
		`fn main(){ let α = 42 print(α) }`,
		`fn main(){ let x=1 if x { let x=x+1; print(x) } print(x) }`,
		`fn main() { print(1 || put("bad",9)) print(0 && 1/0) print(get("bad")) }`,
		`/* quotes */ fn main() { print("🌱" == "\U0001F331") print("é" == "\xc3\xa9") print("\101\t\n") };`,
		`fn main(){ print(-9223372036854775808) print(9223372036854775807) print(-(-8)) }`,
	} {
		matchCompiler(t, src, executeGenome(t, compiler, src))
	}
}

func TestRewriteInvalidSources(t *testing.T) {
	p, err := Decode(fromGo(t, example(t, "bootstrap/compiler")))
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		`fn main(){ if 1 { let x=1 } print(x) }`,
		`fn main(){ let x=2 let x=3 }`,
		`fn main(){ let if=1 }`,
		`fn main(){ print(1 && ) }`,
		`fn main(){ /*`,
		`fn main(){ print(f()) } fn f(n) { return n }`,
		`fn main(){ print("\uD800") }`,
		`fn main(){ print(-9223372036854775809) }`,
		`fn main(){ print("\xff") }`,
		`fn main(){ print("\xe0\x9f\xa0") }`,
		`fn main(){ print("\xf4\x90\x80\x80") }`,
		`fn main(){ print("\xc3x") }`,
		`fn main(){ print("\xc3") }`,
	} {
		if _, err := Compile(src); err == nil {
			t.Errorf("reference accepted %q", src)
		}
		var out bytes.Buffer
		if err := Run(p, strings.NewReader(src), &out); err == nil {
			t.Errorf("Sprig accepted %q", src)
		}
	}
}

// Compare translation, without executing arbitrary arithmetic (some
// expressions deliberately divide by zero or have mismatched operand types).
func TestExpressionAgreement(t *testing.T) {
	if testing.Short() {
		t.Skip("generated expression corpus")
	}
	compiler := rewrittenCompiler(t)
	r := rand.New(rand.NewSource(1219))
	ops := []string{"+", "-", "*", "/", "%", "==", "!=", "<=", ">=", "<", ">", "&&", "||"}
	atoms := []string{"0", "1", "-0", "-8", "--8", "-9223372036854775808", "9223372036854775807",
		"1", "3", "4", "7", "8", "32", "-32", "01234", "str(17)", `len("a")`, `ord("λ")`, "x", "!x"}
	var expr func(int) string
	expr = func(depth int) string {
		if depth == 0 || r.Intn(5) == 0 {
			if r.Intn(4) == 0 {
				return strconv.FormatInt(int64(r.Uint64()), 10)
			}
			return atoms[r.Intn(len(atoms))]
		}
		switch r.Intn(6) {
		case 0:
			return "(" + expr(depth-1) + ")"
		case 1:
			return "-" + expr(depth-1)
		case 2:
			return "!" + expr(depth-1)
		default:
			return expr(depth-1) + ops[r.Intn(len(ops))] + expr(depth-1)
		}
	}
	for i := 0; i < 500; i++ {
		s := "fn main(){let x=1;"
		for j := 0; j < 6; j++ {
			s += "print(" + expr(6) + ");"
		}
		s += "}"
		matchCompiler(t, s, executeGenome(t, compiler, s))
	}
}
