// Package triplicate assembles digital chromosomes into a first-match program.
// Its alphabet and machine are invented. The only inputs at run time are six bits.
package triplicate

import (
	"fmt"
	"strings"
)

// A Rule returns Result if its input is set. Test 6 is the fallback.
type Rule struct{ Test, Result int }

// A Protein records a translated region, including dormant alternatives.
// Strand and Start are one-based chromosome and triplet coordinates.
type Protein struct {
	Strand, Start int
	Role          string
	Sockets       []string
	Value         int // -1 for a scaffold
	Gate          string
	Active        bool
}

// An Assembly keeps the source, translated parts and executable decision list.
type Assembly struct {
	Source   string
	Switch   string
	Spacers  int
	Proteins []Protein
	Rules    []Rule
}

// Run follows the first matching rule, reading inputs from q0 through q5 by index.
func (a *Assembly) Run(bits [6]bool) int {
	for _, r := range a.Rules {
		if r.Test == 6 || bits[r.Test] {
			return r.Result
		}
	}
	panic("assembly has no fallback")
}

const MaxBytes = 16384

// Compile reads one chromosome per nonempty line. Each line starts a new
// reading frame. Chromosome order and the order of parts never assign priority.
func Compile(input []byte) (*Assembly, error) {
	if len(input) > MaxBytes {
		return nil, fmt.Errorf("source exceeds %d bytes", MaxBytes)
	}
	a := new(Assembly)
	var lines []string
	for i, line := range strings.Split(string(input), "\n") {
		if strings.Trim(line, " \t\r") == "" {
			continue
		}
		codons, err := triplets(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		lines = append(lines, strings.Join(codons, " "))
		if err := a.read(len(lines), codons); err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	a.Source = strings.Join(lines, "\n") + "\n"
	if len(a.Source) > MaxBytes {
		return nil, fmt.Errorf("formatted source exceeds %d bytes", MaxBytes)
	}
	if err := a.link(); err != nil {
		return nil, err
	}
	return a, nil
}

func triplets(s string) ([]string, error) {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'a', 'c', 'g', 't':
			r -= 'a' - 'A'
		case 'A', 'C', 'G', 'T':
		case ' ', '\r', '\t':
			continue
		default:
			return nil, fmt.Errorf("expected A C G or T at letter %d, got %q", b.Len()+1, r)
		}
		b.WriteRune(r)
	}
	if b.Len()%3 != 0 {
		return nil, fmt.Errorf("%d letters leave an incomplete triplet", b.Len())
	}
	var out []string
	for text := b.String(); len(text) > 0; text = text[3:] {
		out = append(out, text[:3])
	}
	return out, nil
}

// Outside a coding region only a selector, a gate or an opening has meaning.
func (a *Assembly) read(strand int, words []string) error {
	gate := ""
	for i := 0; i < len(words); i++ {
		w := words[i]
		switch w {
		case "CGA", "CGT":
			if a.Switch != "" {
				return fmt.Errorf("triplet %d repeats the global switch", i+1)
			}
			a.Switch = w
		case "CCA", "CCT":
			if i+1 == len(words) || words[i+1] != "CCC" {
				return fmt.Errorf("gate %d must precede CCC", i+1)
			}
			gate = w
		case "CCC":
			end := i + 1
			for end < len(words) && words[end] != "GGG" {
				if words[end] == "CCC" {
					return fmt.Errorf("nested opening at triplet %d", end+1)
				}
				end++
			}
			if end == len(words) {
				return fmt.Errorf("missing GGG after triplet %d", i+1)
			}
			p, err := translate(words[i+1 : end])
			if err != nil {
				return fmt.Errorf("triplet %d: %w", i+1, err)
			}
			p.Strand, p.Start, p.Gate = strand, i+1, gate
			a.Proteins = append(a.Proteins, p)
			gate = ""
			i = end
		default:
			a.Spacers++
		}
	}
	return nil
}

// Two spellings of each value translate to the same residue.
var values = [7][2]string{
	{"GAA", "GAC"}, {"GAG", "GAT"}, {"GCA", "GCC"}, {"GCG", "GCT"},
	{"GTA", "GTC"}, {"GTG", "GTT"}, {"GGA", "GGC"},
}

func translate(chain []string) (Protein, error) {
	bad := func(reason string) (Protein, error) { return Protein{}, fmt.Errorf("invalid chain: %s", reason) }
	if len(chain) < 3 {
		return bad("expected a role and at least two residues")
	}
	p := Protein{Value: -1}
	switch chain[0] {
	case "TGC":
		p.Role, p.Sockets = "scaffold", chain[1:len(chain):len(chain)]
		if len(p.Sockets) > 7 {
			return bad("scaffold exceeds seven sockets")
		}
	case "TAC", "TCC":
		p.Role = "question"
		if chain[0] == "TCC" {
			p.Role = "answer"
		}
		if len(chain) != 3 {
			return bad("expected role, socket, value")
		}
		p.Sockets = chain[1:2:2]
		for n, pair := range values {
			if chain[2] == pair[0] || chain[2] == pair[1] {
				p.Value = n
			}
		}
		if p.Value < 0 {
			return bad("unknown value " + chain[2])
		}
	default:
		return bad("unknown role " + chain[0])
	}
	for _, s := range p.Sockets {
		if s[0] != 'A' {
			return bad("expected socket, got " + s)
		}
	}
	return p, nil
}

// Each socket must bind one question and one answer. The scaffold orders
// these complexes. Reject ambiguous assemblies instead of guessing a winner.
func (a *Assembly) link() error {
	if a.Switch == "" {
		return fmt.Errorf("missing CGA or CGT switch")
	}
	var order []string
	questions, answers := map[string]int{}, map[string]int{}
	for i := range a.Proteins {
		p := &a.Proteins[i]
		p.Active = p.Gate == "" || p.Gate[2] == a.Switch[2]
		if !p.Active {
			continue
		}
		if p.Role == "scaffold" {
			if order != nil {
				return fmt.Errorf("two active scaffolds")
			}
			order = p.Sockets
			continue
		}
		m := questions
		if p.Role == "answer" {
			m = answers
		}
		s := p.Sockets[0]
		if _, exists := m[s]; exists {
			return fmt.Errorf("socket %s has two active %s parts", s, p.Role)
		}
		m[s] = p.Value
	}
	if len(order) == 0 {
		return fmt.Errorf("missing active scaffold")
	}
	for _, s := range order {
		q, okQ := questions[s]
		r, okR := answers[s]
		if !okQ || !okR {
			return fmt.Errorf("socket %s needs one unused question and one unused answer", s)
		}
		a.Rules = append(a.Rules, Rule{q, r})
		delete(questions, s)
		delete(answers, s)
	}
	if len(questions)+len(answers) > 0 {
		return fmt.Errorf("active parts outside the scaffold")
	}
	return validate(a.Rules)
}

func validate(rules []Rule) error {
	if len(rules) < 2 || len(rules) > 7 {
		return fmt.Errorf("expected one to six tests plus a fallback")
	}
	seen := [7]bool{}
	for i, r := range rules {
		switch {
		case r.Test < 0 || r.Test > 6 || r.Result < 0 || r.Result > 6:
			return fmt.Errorf("rule %d: index outside 0..6", i+1)
		case (r.Test == 6) != (i == len(rules)-1):
			return fmt.Errorf("only the last test must be 6 (fallback)")
		case seen[r.Test]:
			return fmt.Errorf("repeated test %d", r.Test)
		}
		seen[r.Test] = true
	}
	return nil
}
