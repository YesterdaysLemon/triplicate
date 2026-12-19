package triplicate

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

func specimen(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("examples/" + name + ".dna")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mustCompile(t *testing.T, source string) *Assembly {
	t.Helper()
	a, err := Compile([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestFirstSetBit(t *testing.T) {
	court := mustCompile(t, specimen(t, "court"))
	if n := len(court.Proteins); n != 16 {
		t.Fatalf("got %d products", n)
	}
	for n := range 64 {
		var bits [6]bool
		want := 6
		for i := 5; i >= 0; i-- {
			bits[i] = n&(32>>i) != 0
			if bits[i] {
				want = i
			}
		}
		if court.Run(bits) != want {
			t.Fatalf("input %06b should yield %d", n, want)
		}
	}
	dna, err := Encode(court.Rules)
	if err != nil || dna != court.Source {
		t.Fatal("canonical encoding failed", err)
	}
}

func TestDifferentSequencesSameProgram(t *testing.T) {
	src := specimen(t, "court")
	a := mustCompile(t, src)
	strands := strings.Split(strings.TrimSpace(src), "\n")
	slices.Reverse(strands)
	for _, variant := range []string{
		strings.Join(strands, "\n"), strings.ToLower(src),
		strings.Replace(src, "TTT", "TTA", 1), // spacer
		strings.Replace(src, "GAA", "GAC", 1), // synonym
		specimen(t, "sleeping"),               // dormant variant
	} {
		b := mustCompile(t, variant)
		g, e := a.GoSource()
		h, f := b.GoSource()
		if e != nil || f != nil || !bytes.Equal(g, h) {
			t.Fatal("neutral edit changed code")
		}
	}
}

func TestTwoSilentEdits(t *testing.T) {
	original := specimen(t, "sleeping")
	selectB := func(s string) string { return strings.Replace(s, "CGA", "CGT", 1) }
	changeB := func(s string) string { return strings.Replace(s, "CCT CCC TCC ACC GTG", "CCT CCC TCC ACC GCG", 1) }
	old := mustCompile(t, original)
	for _, s := range []string{selectB(original), changeB(original)} {
		if !slices.Equal(old.Rules, mustCompile(t, s).Rules) {
			t.Fatal("one edit changed rules")
		}
	}
	both := mustCompile(t, selectB(changeB(original)))
	bits := [6]bool{5: true}
	if old.Run(bits) != 5 || both.Run(bits) != 3 {
		t.Fatal("expected 5 to become 3")
	}
	// q5 is checked only after q0..4 fail.
	for i := range 5 {
		bits[i] = true
		if old.Run(bits) != i || both.Run(bits) != i {
			t.Fatal("earlier rule lost priority")
		}
		bits[i] = false
	}
}

func TestScaffoldControlsOrder(t *testing.T) {
	src := specimen(t, "court")
	swapped := mustCompile(t, strings.Replace(src, "TGC AAA AAC", "TGC AAC AAA", 1))
	if swapped.Run([6]bool{true, true}) != 1 {
		t.Fatal("ignored scaffold")
	}
}

func TestRejectsPartialOrAmbiguousPrograms(t *testing.T) {
	src := specimen(t, "court")
	for _, edit := range [][2]string{
		{"TTT", "TT"}, {"CGA", "AAA"}, {"TTT", "CGA"}, {"TTT", "XTG"},
		{"TGC", "TCC"}, {"CCC", "TTT"}, {"CCC TAC", "CCC CCC"},
		{"GAA", "TTT"}, {"AAC GAG", "AAA GAG"}, {"AAA AAC", "AAA AAA"},
		{"TAC AAC GAG", "TAC AAC GAA"}, {"TAC ACG GGA", "TAC ACG GTC"},
		{"CCA CCC", "CCA TTT"}, {"CCT CCC", "CCA CCC"}, {"CCT CCC", "TTT CCC"},
		{"GGG", "TAT"}, {"TCC ACG", "TCC AGG"},
	} {
		bad := strings.Replace(src, edit[0], edit[1], 1)
		if a, err := Compile([]byte(bad)); a != nil || err == nil {
			t.Fatalf("accepted %q", edit)
		}
	}
	if _, err := Compile(make([]byte, MaxBytes+1)); err == nil {
		t.Fatal("size limit")
	}
}

func TestArbitraryBindings(t *testing.T) {
	for length := 1; length <= 6; length++ {
		for start := range 6 {
			for offset := range 7 {
				var rules []Rule
				for i := range length {
					rules = append(rules, Rule{(start + i) % 6, (offset + i) % 7})
				}
				rules = append(rules, Rule{6, offset})
				s, err := Encode(rules)
				if err != nil || !slices.Equal(mustCompile(t, s).Rules, rules) {
					t.Fatal("round trip", rules, err)
				}
			}
		}
	}
}

func FuzzCompile(f *testing.F) {
	src, _ := Encode([]Rule{{3, 1}, {6, 2}})
	f.Add(src)
	f.Add("CCC GGG")
	f.Fuzz(func(t *testing.T, s string) {
		a, err := Compile([]byte(s))
		if err != nil {
			return
		}
		b := mustCompile(t, a.Source)
		if !slices.Equal(a.Rules, b.Rules) {
			t.Fatal("layout changed behavior")
		}
	})
}
