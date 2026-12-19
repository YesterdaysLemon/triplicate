package cell

import (
	"fmt"
	"strconv"
	"strings"
	"text/scanner"
	"unicode"
	"unicode/utf8"
)

// Compile translates a Sprig source file to a validated program. Statements
// emit instructions directly. Function references are linked once all the
// declarations are known, so mutual recursion needs no special syntax.
func Compile(src string) (prog Program, err error) {
	if len(src) > 1<<20 {
		return Program{}, fmt.Errorf("Sprig source exceeds 1 MiB")
	}
	// Syntax errors unwind the recursive descent to here. Any unexpected
	// panic still propagates to the caller.
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(sprigError); ok {
				prog, err = Program{}, e.error
				return
			}
			panic(v)
		}
	}()

	p := sprig{
		program: Program{Funcs: make([]Function, 1)}, // reserve entry for main
		names:   make(map[string]int),
		texts:   make(map[string]int),
	}
	p.init(src)
	for p.tok.kind != scanner.EOF {
		p.function()
		p.accept(";")
	}
	if _, ok := p.names["main"]; !ok {
		p.tok.fail("missing fn main()")
	}
	for _, c := range p.calls {
		id, ok := p.names[c.name.text]
		if !ok {
			c.name.fail("unknown function %q", c.name.text)
		}
		c.name.checkArgs(p.program.Funcs[id].Arity, c.argc)
		p.program.Funcs[c.caller].Code[c.pc].Arg = int64(id)
	}
	if err := Validate(p.program); err != nil {
		return Program{}, err
	}
	return p.program, nil
}

type sprigCall struct {
	name             sprigToken
	caller, pc, argc int
}

type sprig struct {
	scan         scanner.Scanner
	tok          sprigToken
	depth        int
	program      Program
	names, texts map[string]int
	calls        []sprigCall
	current      int
	fn           *Function
	emitted      int
	scopes       []map[string]int
}

type sprigToken struct {
	kind      rune
	text      string
	line, col int
}

type sprigError struct{ error }

func (t sprigToken) fail(format string, args ...any) {
	panic(sprigError{fmt.Errorf("Sprig %d:%d: %s", t.line, t.col, fmt.Sprintf(format, args...))})
}

func (t sprigToken) checkArgs(want, got int) {
	if want != got {
		t.fail("%s expects %d argument(s), got %d", t.text, want, got)
	}
}

func (p *sprig) init(src string) {
	p.scan.Init(strings.NewReader(src))
	p.scan.Mode = scanner.ScanIdents | scanner.ScanStrings | scanner.ScanComments | scanner.SkipComments
	// Group digits in identifiers, then parse digit-led tokens ourselves.
	// This keeps 012 decimal and rejects an adjacent name such as 12x.
	p.scan.IsIdentRune = func(r rune, i int) bool {
		return r == '_' || unicode.IsLetter(r) || r >= '0' && r <= '9'
	}
	p.scan.Error = func(s *scanner.Scanner, msg string) {
		pos := s.Pos()
		sprigToken{line: pos.Line, col: pos.Column}.fail("%s", msg)
	}
	p.next()
}

func (p *sprig) next() sprigToken {
	prev := p.tok
	kind := p.scan.Scan()
	t := sprigToken{kind, p.scan.TokenText(), p.scan.Line, p.scan.Column}
	switch kind {
	case scanner.EOF:
		t.text = "end of file"
	case scanner.Ident:
		if t.text[0] >= '0' && t.text[0] <= '9' {
			t.kind = scanner.Int
		}
	case '=', '!', '<', '>':
		if p.scan.Peek() == '=' {
			t.text += string(p.scan.Next())
		}
	case '&', '|':
		if p.scan.Peek() == kind {
			t.text += string(p.scan.Next())
		}
	}
	p.tok = t
	return prev
}

func (p *sprig) accept(s string) bool {
	if p.tok.text != s {
		return false
	}
	p.next()
	return true
}

func (p *sprig) expect(s string) {
	if !p.accept(s) {
		p.tok.fail("expected %q, got %q", s, p.tok.text)
	}
}

func (p *sprig) name() sprigToken {
	t := p.tok
	if t.kind != scanner.Ident {
		t.fail("expected a name, got %q", t.text)
	}
	switch t.text {
	case "fn", "let", "if", "else", "while", "return", "print":
		t.fail("%q is a keyword", t.text)
	}
	return p.next()
}

func (p *sprig) enter() {
	p.depth++
	if p.depth > 256 {
		p.tok.fail("nesting exceeds 256 levels")
	}
}

func (p *sprig) emit(op Op, arg int64) int {
	// A short-circuit expression can emit several instructions per token.
	// Bound the allocation before validation of the complete program.
	if p.emitted == maxCode {
		p.tok.fail("program exceeds %d instructions", maxCode)
	}
	p.emitted++
	pc := len(p.fn.Code)
	p.fn.Code = append(p.fn.Code, Instr{Op: op, Arg: arg})
	return pc
}

func (p *sprig) patch(pc int) {
	p.fn.Code[pc].Arg = int64(len(p.fn.Code))
}

func (p *sprig) declare(t sprigToken) int64 {
	scope := p.scopes[len(p.scopes)-1]
	if _, ok := scope[t.text]; ok {
		t.fail("duplicate local %q", t.text)
	}
	id := p.fn.Slots
	scope[t.text] = id
	p.fn.Slots++
	return int64(id)
}

func (p *sprig) slot(t sprigToken) int64 {
	for i := len(p.scopes) - 1; i >= 0; i-- {
		if id, ok := p.scopes[i][t.text]; ok {
			return int64(id)
		}
	}
	t.fail("unknown local %q", t.text)
	return 0
}

func (p *sprig) function() {
	p.expect("fn")
	name := p.name()
	if _, ok := sprigBuiltins[name.text]; ok {
		name.fail("cannot redefine built-in %q", name.text)
	}
	if _, ok := p.names[name.text]; ok {
		name.fail("duplicate function %q", name.text)
	}
	p.current = 0
	if name.text != "main" {
		p.current = len(p.program.Funcs)
		p.program.Funcs = append(p.program.Funcs, Function{})
	}
	p.names[name.text] = p.current
	p.fn = &p.program.Funcs[p.current]
	p.scopes = []map[string]int{{}}
	p.expect("(")
	if !p.accept(")") {
		for {
			p.declare(p.name())
			if !p.accept(",") {
				break
			}
		}
		p.expect(")")
	}
	p.fn.Arity = p.fn.Slots
	if name.text == "main" && p.fn.Arity != 0 {
		name.fail("main must take no arguments")
	}
	p.block()
	p.emit(OpInt, 0)
	p.emit(OpRet, 0)
}

// Parameters share the function body scope. Each branch and loop gets
// its own scope, with fresh slots even when it shadows an outer name.
func (p *sprig) block() {
	p.enter()
	p.expect("{")
	for !p.accept("}") {
		if p.tok.kind == scanner.EOF {
			p.tok.fail("expected '}' before end of file")
		}
		if !p.accept(";") {
			p.statement()
		}
	}
	p.depth--
}

func (p *sprig) nestedBlock() {
	p.scopes = append(p.scopes, make(map[string]int))
	p.block()
	p.scopes = p.scopes[:len(p.scopes)-1]
}

func (p *sprig) statement() {
	switch {
	case p.accept("let"):
		t := p.name()
		p.expect("=")
		p.expr(1)
		p.emit(OpStore, p.declare(t))
	case p.accept("return"):
		p.expr(1)
		p.emit(OpRet, 0)
	case p.accept("while"):
		start := len(p.fn.Code)
		p.expr(1)
		done := p.emit(OpFalse, 0)
		p.nestedBlock()
		p.emit(OpJump, int64(start))
		p.patch(done)
	case p.accept("if"):
		p.conditional()
	case p.accept("print"):
		p.expect("(")
		p.expr(1)
		p.expect(")")
		p.emit(OpPrint, 0)
	default:
		t := p.name()
		if p.accept("=") {
			id := p.slot(t)
			p.expr(1)
			p.emit(OpStore, id)
		} else {
			p.call(t)
			p.emit(OpPop, 0)
		}
	}
}

func (p *sprig) conditional() {
	p.enter()
	p.expr(1)
	no := p.emit(OpFalse, 0)
	p.nestedBlock()
	if p.accept("else") {
		done := p.emit(OpJump, 0)
		p.patch(no)
		if p.accept("if") {
			p.conditional()
		} else {
			p.nestedBlock()
		}
		p.patch(done)
	} else {
		p.patch(no)
	}
	p.depth--
}

var sprigBuiltins = map[string]Op{
	"input": OpInput, "len": OpLen, "at": OpAt, "str": OpStr, "num": OpNum,
	"get": OpGet, "put": OpPut, "read": OpRead, "ord": OpOrd,
}

func (p *sprig) call(name sprigToken) {
	p.expect("(")
	argc := 0
	if !p.accept(")") {
		for {
			p.expr(1)
			argc++
			if !p.accept(",") {
				break
			}
		}
		p.expect(")")
	}
	if op, ok := sprigBuiltins[name.text]; ok {
		name.checkArgs(effects[op].take, argc)
		p.emit(op, 0)
		return
	}
	pc := p.emit(OpCall, 0)
	p.calls = append(p.calls, sprigCall{name, p.current, pc, argc})
}

var sprigInfix = map[string]struct {
	precedence int
	op         Op
}{
	"||": {1, 0}, "&&": {2, 0},
	"==": {3, OpEq}, "!=": {3, OpNe},
	"<": {4, OpLt}, "<=": {4, OpLe}, ">": {4, OpGt}, ">=": {4, OpGe},
	"+": {5, OpAdd}, "-": {5, OpSub},
	"*": {6, OpMul}, "/": {6, OpDiv}, "%": {6, OpMod},
}

// Precedence climbing, with the right operand of a logical operator
// evaluated only on the branch that needs it.
func (p *sprig) expr(min int) {
	p.enter()
	p.primary()
	for {
		op := sprigInfix[p.tok.text]
		if op.precedence < min {
			break
		}
		switch p.next().text {
		case "&&":
			no := p.emit(OpFalse, 0)
			p.boolExpr(op.precedence + 1)
			done := p.emit(OpJump, 0)
			p.patch(no)
			p.emit(OpInt, 0)
			p.patch(done)
		case "||":
			no := p.emit(OpFalse, 0)
			p.emit(OpInt, 1)
			done := p.emit(OpJump, 0)
			p.patch(no)
			p.boolExpr(op.precedence + 1)
			p.patch(done)
		default:
			p.expr(op.precedence + 1)
			p.emit(op.op, 0)
		}
	}
	p.depth--
}

func (p *sprig) boolExpr(min int) {
	p.expr(min)
	p.emit(OpNot, 0)
	p.emit(OpNot, 0)
}

func (p *sprig) primary() {
	t := p.tok
	switch {
	case p.accept("("):
		p.expr(1)
		p.expect(")")
	case p.accept("!"):
		p.expr(7)
		p.emit(OpNot, 0)
	case p.accept("-"):
		if p.tok.kind == scanner.Int {
			p.integer("-") // also permits the minimum signed integer
		} else {
			p.expr(7)
			p.emit(OpNeg, 0)
		}
	case t.kind == scanner.Int:
		p.integer("")
	case t.kind == scanner.String:
		p.next()
		s, err := strconv.Unquote(t.text)
		if err != nil || !utf8.ValidString(s) {
			t.fail("invalid UTF-8 string literal")
		}
		id, ok := p.texts[s]
		if !ok {
			id = len(p.program.Text)
			p.program.Text = append(p.program.Text, s)
			p.texts[s] = id
		}
		p.emit(OpText, int64(id))
	case t.kind == scanner.Ident:
		p.name()
		if p.tok.text == "(" {
			p.call(t)
		} else {
			p.emit(OpLoad, p.slot(t))
		}
	default:
		t.fail("expected expression, got %q", t.text)
	}
}

func (p *sprig) integer(sign string) {
	t := p.next()
	n, err := strconv.ParseInt(sign+t.text, 10, 64)
	if err != nil {
		t.fail("invalid signed 64-bit decimal integer %q", sign+t.text)
	}
	p.emit(OpInt, n)
}
