package cell

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
)

// A digital chromosome is a line. A selector controls which bank assembles.
// Different loci hold signatures, bodies and strings. Nothing embeds source.
const MaxGenomeBytes = 24 << 20

const letters = "ACGT"

func triplet(n int) string {
	return string([]byte{letters[n/16], letters[n/4%4], letters[n%4]})
}

func opcode(op Op) string {
	return triplet(int(op/16)*32 + int(op%16))
}

// Eight terminal digits, eight continuations. Low groups come first.
func number(b *strings.Builder, n uint64) {
	for n >= 8 {
		b.WriteString(" " + triplet(56+int(n%8)))
		n >>= 3
	}
	b.WriteString(" " + triplet(48+int(n)))
}

// Encode accepts a primary program and optionally a dormant alternative.
func Encode(p Program, alt ...Program) ([]byte, error) {
	if len(alt) > 1 {
		return nil, fmt.Errorf("expected at most two programs")
	}
	var b strings.Builder
	b.WriteString("TTT CGA TTT\n")
	for bank, q := range append([]Program{p}, alt...) {
		if err := Validate(q); err != nil {
			return nil, err
		}
		start := func(role string, id int) {
			b.WriteString("TTT " + []string{"CCA", "CCT"}[bank] + " CCC " + role)
			number(&b, uint64(id))
		}
		for i, f := range q.Funcs {
			start("CAA", i)
			number(&b, uint64(f.Arity))
			number(&b, uint64(f.Slots))
			b.WriteString(" CGC TTT\n")
			start("CAC", i)
			for _, ins := range f.Code {
				b.WriteString(" " + opcode(ins.Op))
				if effects[ins.Op].operand != "" {
					n := uint64(ins.Arg)
					if ins.Op == OpInt {
						n = n<<1 ^ uint64(ins.Arg>>63)
					}
					number(&b, n)
				}
			}
			b.WriteString(" CGC TTT\n")
		}
		for i, s := range q.Text {
			start("CAG", i)
			for j := 0; j < len(s); j++ {
				number(&b, uint64(s[j]))
			}
			b.WriteString(" CGC TTT\n")
		}
	}
	if b.Len() > MaxGenomeBytes {
		return nil, fmt.Errorf("genome exceeds %d bytes", MaxGenomeBytes)
	}
	return []byte(b.String()), nil
}

// Part indices connect chains even when the source lines are shuffled.
type signature struct{ arity, slots int }
type bank struct {
	sig                map[int]signature
	bodies             map[int][]Instr
	text               map[int]string
	codeSize, textSize int
}

func newBank() *bank {
	return &bank{sig: make(map[int]signature), bodies: make(map[int][]Instr), text: make(map[int]string)}
}

func (b *bank) link() (Program, error) {
	if len(b.sig) != len(b.bodies) {
		return Program{}, fmt.Errorf("signature/body count mismatch")
	}
	var p Program
	for i := 0; i < len(b.sig); i++ {
		s, hasSig := b.sig[i]
		code, hasBody := b.bodies[i]
		if !hasSig || !hasBody {
			return Program{}, fmt.Errorf("incomplete function %d", i)
		}
		p.Funcs = append(p.Funcs, Function{s.arity, s.slots, code})
	}
	for i := 0; i < len(b.text); i++ {
		s, ok := b.text[i]
		if !ok {
			return Program{}, fmt.Errorf("missing text %d", i)
		}
		p.Text = append(p.Text, s)
	}
	if err := Validate(p); err != nil {
		return Program{}, err
	}
	return p, nil
}

type chain string

func (c *chain) take() string {
	if len(*c) < 3 {
		return ""
	}
	w := string((*c)[:3])
	*c = (*c)[3:]
	return w
}

func (c *chain) number() (uint64, error) {
	var n uint64
	for shift := 0; shift <= 63; shift += 3 {
		w := c.take()
		if len(w) != 3 || w[0] != 'T' {
			return 0, fmt.Errorf("expected a number, got %q", w)
		}
		digit := strings.IndexByte(letters, w[1])*4 + strings.IndexByte(letters, w[2])
		if shift == 63 && digit > 1 {
			break
		}
		n |= uint64(digit%8) << shift
		if digit < 8 {
			if digit == 0 && shift > 0 {
				return 0, fmt.Errorf("overlong number")
			}
			return n, nil
		}
	}
	return 0, fmt.Errorf("number exceeds 64 bits")
}

func (c *chain) small(limit int) (int, error) {
	n, err := c.number()
	if err != nil {
		return 0, err
	}
	if n >= uint64(limit) {
		return 0, fmt.Errorf("value %d must be less than %d", n, limit)
	}
	return int(n), nil
}

// Translation consumes one chain, never looking ahead into another locus.
func (b *bank) translate(c chain) error {
	role := c.take()
	id, err := c.small(maxText)
	if err != nil {
		return err
	}
	if role != "CAG" && id >= maxFuncs {
		return fmt.Errorf("function id %d too large", id)
	}
	switch role {
	case "CAA":
		if _, ok := b.sig[id]; ok {
			return fmt.Errorf("duplicate signature %d", id)
		}
		arity, err := c.small(maxSlots + 1)
		if err != nil {
			return err
		}
		slots, err := c.small(maxSlots + 1)
		if err != nil {
			return err
		}
		if len(c) != 0 {
			return fmt.Errorf("extra signature data")
		}
		b.sig[id] = signature{arity, slots}
	case "CAC":
		if _, ok := b.bodies[id]; ok {
			return fmt.Errorf("duplicate body %d", id)
		}
		var code []Instr
		for len(c) > 0 {
			b.codeSize++
			if b.codeSize > maxCode {
				return fmt.Errorf("too many instructions")
			}
			w := c.take()
			if w[0] != 'A' && w[0] != 'G' {
				return fmt.Errorf("expected opcode, got %q", w)
			}
			op := Op(strings.IndexByte(letters, w[1])*4 + strings.IndexByte(letters, w[2]))
			if w[0] == 'G' {
				op += 16
			}
			var arg int64
			if effects[op].operand != "" {
				n, err := c.number()
				if err != nil {
					return fmt.Errorf("%s: %w", op, err)
				}
				arg = int64(n)
				if op == OpInt {
					arg = int64(n>>1) ^ -int64(n&1)
				}
			}
			code = append(code, Instr{op, arg})
		}
		b.bodies[id] = code
	case "CAG":
		if _, ok := b.text[id]; ok {
			return fmt.Errorf("duplicate text %d", id)
		}
		var s strings.Builder
		for len(c) > 0 {
			n, err := c.small(256)
			if err != nil {
				return err
			}
			b.textSize++
			if b.textSize > 1<<20 {
				return fmt.Errorf("text exceeds 1 MiB")
			}
			s.WriteByte(byte(n))
		}
		b.text[id] = s.String()
	default:
		return fmt.Errorf("unknown part role %q", role)
	}
	return nil
}

type genome struct {
	selector string
	a, t     *bank
}

func (g *genome) read(line string) error {
	var clean strings.Builder
	for _, r := range line {
		switch r {
		case 'a', 'c', 'g', 't':
			r -= 'a' - 'A'
		case 'A', 'C', 'G', 'T':
		case ' ', '\t', '\r':
			continue
		default:
			return fmt.Errorf("unexpected character %q", r)
		}
		clean.WriteRune(r)
	}
	if clean.Len()%3 != 0 {
		return fmt.Errorf("incomplete triplet")
	}
	c := chain(clean.String())
scan:
	for len(c) > 0 {
		w := c.take()
		switch w {
		case "CGA", "CGT":
			if g.selector != "" {
				return fmt.Errorf("duplicate selector")
			}
			g.selector = w
		case "CCA", "CCT":
			if c.take() != "CCC" {
				return fmt.Errorf("expected CCC after gate")
			}
			b := g.a
			if w == "CCT" {
				if g.t == nil {
					g.t = newBank()
				}
				b = g.t
			}
			start := c
			for {
				switch c.take() {
				case "":
					return fmt.Errorf("missing CGC after coding region")
				case "CGC":
					if err := b.translate(start[:len(start)-len(c)-3]); err != nil {
						return err
					}
					continue scan
				}
			}
		case "CCC", "CGC":
			return fmt.Errorf("stray boundary %s", w)
		default: // inert spacer
		}
	}
	return nil
}

// Decode validates dormant code too. Selecting a bank never changes how an
// instruction is translated or gives invalid code a chance to run.
func Decode(data []byte) (Program, error) {
	if len(data) > MaxGenomeBytes {
		return Program{}, fmt.Errorf("oversized genome")
	}
	g := genome{a: newBank()}
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(nil, MaxGenomeBytes+1)
	for i := 1; lines.Scan(); i++ {
		if err := g.read(lines.Text()); err != nil {
			return Program{}, fmt.Errorf("line %d: %w", i, err)
		}
	}
	if err := lines.Err(); err != nil {
		return Program{}, err
	}
	if g.selector == "" {
		return Program{}, fmt.Errorf("missing selector")
	}
	a, err := g.a.link()
	if err != nil {
		return Program{}, fmt.Errorf("bank A: %w", err)
	}
	if g.t != nil {
		t, err := g.t.link()
		if err != nil {
			return Program{}, fmt.Errorf("bank T: %w", err)
		}
		if g.selector == "CGT" {
			return t, nil
		}
	} else if g.selector == "CGT" {
		return Program{}, fmt.Errorf("no bank T in this genome")
	}
	return a, nil
}

// Listing disassembles a validated program without recovering source names.
func Listing(p Program) string {
	var b strings.Builder
	for i, s := range p.Text {
		fmt.Fprintf(&b, "text %d = %q\n", i, s)
	}
	for i, f := range p.Funcs {
		fmt.Fprintf(&b, "fn %d  (%d args, %d slots)\n", i, f.Arity, f.Slots)
		for pc, ins := range f.Code {
			fmt.Fprintf(&b, "  %03d  %s", pc, ins.Op)
			if effects[ins.Op].operand != "" {
				fmt.Fprintf(&b, " %d", ins.Arg)
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}
