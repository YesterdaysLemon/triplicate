package cell

import (
	"bytes"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Keep a hand-written example independent of the encoder's number and
// opcode tables. These two functions return -1 and 4 respectively.
const (
	headerA = "TTT CGA TTT\n"
	sigA    = "TTT CCA CCC CAA TAA TAA TAA CGC TTT\n"
	bodyA   = "TTT CCA CCC CAC TAA AAA TAC GCA CGC TTT\n"
	sigT    = "TTT CCT CCC CAA TAA TAA TAA CGC TTT\n"
	bodyT   = "TTT CCT CCC CAC TAA AAA TGA TAC GCA CGC TTT\n"
)

func genomeReturn(n int64) Program {
	return Program{Funcs: []Function{{Code: []Instr{{OpInt, n}, {OpRet, 0}}}}}
}

func TestGenomeCanonical(t *testing.T) {
	a, alt := genomeReturn(-1), genomeReturn(4)
	data, err := Encode(a, alt)
	if err != nil {
		t.Fatal(err)
	}
	if want := headerA + sigA + bodyA + sigT + bodyT; string(data) != want {
		t.Fatalf("encoded %q, want %q", data, want)
	}
	p := genomeReturn(0)
	p.Text = []string{"", "é", "e\u0301", "🌱", "\x00\r\n", "漢字", "TAA", "quote: \"", "last"}
	p.Funcs[0] = Function{Slots: maxSlots, Code: []Instr{
		{OpInt, math.MinInt64}, {OpStore, maxSlots - 1},
		{OpInt, math.MaxInt64}, {OpLoad, maxSlots - 1}, {OpCall, 1}, {OpPop, 0},
		{OpText, 8}, {OpPrint, 0}, {OpInt, 0}, {OpRet, 0},
	}}
	p.Funcs = append(p.Funcs, Function{Arity: 2, Slots: 2, Code: []Instr{
		{OpLoad, 0}, {OpLoad, 1}, {OpAdd, 0}, {OpRet, 0},
	}})
	data, err = Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("round trip got %#v, error %v", got, err)
	}
	again, err := Encode(got)
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("unstable encoding: %v", err)
	}
}

func TestGenomeReorderAndSwitch(t *testing.T) {
	a, alt := genomeReturn(1), genomeReturn(2)
	a.Text = []string{"A", "other"}
	alt.Text = []string{"T"}
	alt.Funcs = append(alt.Funcs, Function{Code: []Instr{{OpText, 0}, {OpRet, 0}}})
	data, err := Encode(a, alt)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	slices.Reverse(lines)
	// Keep the selector last and try both shuffled chromosomes and
	// several chains on one chromosome, separated by inert spacers.
	for _, separator := range []string{"\nAAA GGG\n", " GGG\tAAA\r "} {
		source := strings.Join(lines, separator)
		for selector, want := range map[string]Program{"CGA": a, "CGT": alt} {
			src := strings.Replace(source, "TTT CGA TTT", "TTT "+selector+" TTT", 1)
			src = strings.ReplaceAll(strings.ToLower(src), " ", "")
			got, err := Decode([]byte(src))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("selector %s assembled %#v, want %#v, error %v", selector, got, want, err)
			}
		}
	}
}

func TestGenomeMalformed(t *testing.T) {
	// The active bank is valid. All of the faults below are in dormant T.
	const good = headerA + sigA + bodyA
	const prefix = "CCT CCC CAC TAA "
	for _, tc := range []struct{ name, dormant, want string }{
		{"missing body", sigT, "count mismatch"},
		{"missing signature", bodyT, "count mismatch"},
		{"mismatched IDs", sigT + "CCT CCC CAC TAC AAA TAA GCA CGC", "incomplete function"},
		{"duplicate signature", sigT + bodyT + sigT, "duplicate signature"},
		{"duplicate body", sigT + bodyT + bodyT, "duplicate body"},
		{"duplicate text", sigT + bodyT + strings.Repeat("CCT CCC CAG TAA CGC\n", 2), "duplicate text"},
		{"missing text", sigT + bodyT + "CCT CCC CAG TAC CGC", "missing text"},
		{"invalid UTF-8", sigT + bodyT + "CCT CCC CAG TAA TTT TTT TAT CGC", "UTF-8"},
		{"byte overflow", sigT + bodyT + "CCT CCC CAG TAA TGA TGA TCA CGC", "less than 256"},
		{"bad role", "CCT CCC CAT TAA CGC", "unknown part"},
		{"extra data", "CCT CCC CAA TAA TAA TAA TAA CGC", "extra signature"},
		{"truncated operand", sigT + prefix + "AAA TGA CGC", "expected a number"},
		{"noncanonical operand", sigT + prefix + "AAA TGA TAA GCA CGC", "overlong number"},
		{"overflow", sigT + prefix + "AAA " + strings.Repeat("TGA ", 21) + "TAG GCA CGC", "exceeds 64 bits"},
		{"bad opcode", sigT + prefix + "TAA CGC", "expected opcode"},
		{"stack underflow", sigT + prefix + "GCA CGC", "invalid stack"},
		{"stack residue", sigT + prefix + "AAA TAA AAA TAA GCA CGC", "invalid stack"},
		{"jump past end", sigT + prefix + "GAC TAC CGC", "invalid jump"},
		{"unknown callee", sigT + prefix + "GAT TAC GCA CGC", "invalid call"},
		{"bad dead instruction", sigT + prefix + "AAA TAA GCA AAC TAA CGC", "invalid text"},
		{"inconsistent back edge", sigT + prefix + "AAA TAA GAC TAA CGC", "inconsistent stack"},
		{"fallthrough", sigT + prefix + "AAA TAA CGC", "falls off end"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Decode([]byte(good + tc.dormant)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestGenomeFraming(t *testing.T) {
	const good = headerA + sigA + bodyA
	for _, tc := range []struct{ src, want string }{
		{sigA + bodyA, "missing selector"},
		{good + "CGT", "duplicate selector"},
		{"CGT\n" + sigA + bodyA, "no bank T"},
		{good + "CC", "incomplete triplet"},
		{good + "X", "unexpected character"},
		{good + "CCA TTT", "expected CCC"},
		{good + "CCC", "stray boundary"},
		{good + "CGC", "stray boundary"},
		{good + "CCA CCC CAA TAA\nTAA TAA CGC", "missing CGC"},
		{good + "CCT CCC CAC TAA AAA", "missing CGC"},
		{"CGT\n" + sigA + sigT + bodyT, "bank A"},
	} {
		if _, err := Decode([]byte(tc.src)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: got %v, want %q", tc.src, err, tc.want)
		}
	}
}

func TestGenomeRejectsInvalidProgram(t *testing.T) {
	good := genomeReturn(0)
	if _, err := Encode(good, good, good); err == nil {
		t.Fatal("accepted three banks")
	}
	for _, code := range [][]Instr{
		{{Op(255), 0}},
		{{OpInt, 1}, {OpRet, 1}},
		{{OpLoad, 0}, {OpRet, 0}},
		{{OpJump, -1}},
		{{OpCall, 1}, {OpRet, 0}}, // callee needs one argument
		{{OpInt, 0}, {OpFalse, 3}, {OpInt, 1}, {OpInt, 0}, {OpRet, 0}},
	} {
		p := Program{Funcs: []Function{{Code: code}, {Arity: 1, Slots: 1, Code: []Instr{{OpLoad, 0}, {OpRet, 0}}}}}
		if _, err := Encode(good, p); err == nil {
			t.Errorf("accepted invalid dormant code %v", code)
		}
	}
}

func FuzzGenomeDecode(f *testing.F) {
	f.Add([]byte(headerA + sigA + bodyA))
	f.Add([]byte("CGT\n" + bodyT + sigA + bodyA + sigT))
	f.Add([]byte("CGA CCA CCC CAC TAA AAA TGA"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64<<10 {
			t.Skip()
		}
		p, err := Decode(data)
		if err != nil {
			return
		}
		canonical, err := Encode(p)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(canonical)
		if err != nil || !reflect.DeepEqual(p, got) {
			t.Fatalf("selected program changed on re-encoding: %v", err)
		}
	})
}
