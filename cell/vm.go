package cell

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"
)

const (
	vmSteps      = 10_000_000
	vmFrames     = 1024
	vmValues     = 65536
	vmLineBytes  = 1 << 20
	vmTextBytes  = 64 << 20
	vmWorkBytes  = 1 << 30
	vmKeys       = 65536
	vmKeyBytes   = 256
	vmPrintBytes = 16 << 20
)

// The zero value is integer zero, including in fresh local slots.
type vmValue struct {
	n    int64 // integer value, or cached character count for text
	s    string
	text bool
}

func vmText(s string) vmValue { return vmValue{n: int64(utf8.RuneCountInString(s)), s: s, text: true} }

func vmBool(b bool) vmValue {
	if b {
		return vmValue{n: 1}
	}
	return vmValue{}
}

func (v vmValue) truth() bool { return v.n != 0 }

func (v vmValue) display() string {
	if v.text {
		return v.s
	}
	return strconv.FormatInt(v.n, 10)
}

// Each frame owns its slots followed by its operand stack. The last
// arguments pushed by the caller are already in the first slots.
type vmFrame struct{ fn, pc, base int }

type machine struct {
	p        Program
	frames   []vmFrame
	stack    []vmValue
	literals []vmValue
	dict     map[string]vmValue
	in       io.Reader
	input    *bufio.Reader
	out      io.Writer

	steps, textBytes, workBytes, printBytes int
}

// Run validates the complete program before performing I/O. All execution
// state belongs to this invocation. Entry's return value is discarded.
func Run(p Program, in io.Reader, out io.Writer) error {
	if err := Validate(p); err != nil {
		return err
	}
	m := machine{
		p: p, in: in, out: out, steps: vmSteps,
		textBytes: vmTextBytes, workBytes: vmWorkBytes, printBytes: vmPrintBytes,
		dict: make(map[string]vmValue), literals: make([]vmValue, len(p.Text)),
	}
	for i, s := range p.Text {
		m.literals[i] = vmText(s)
	}
	if err := m.call(0); err != nil {
		return fmt.Errorf("function 0 pc 0: %w", err)
	}
	for len(m.frames) > 0 {
		f := &m.frames[len(m.frames)-1]
		fn, pc := f.fn, f.pc
		ins := p.Funcs[fn].Code[pc]
		if m.steps == 0 {
			return fmt.Errorf("function %d pc %d: step limit exceeded", fn, pc)
		}
		m.steps--
		f.pc++
		if err := m.execute(f, ins); err != nil {
			return fmt.Errorf("function %d pc %d (%s): %w", fn, pc, ins.Op, err)
		}
	}
	return nil
}

func (m *machine) call(fn int) error {
	if len(m.frames) == vmFrames {
		return fmt.Errorf("call depth limit exceeded")
	}
	callee := m.p.Funcs[fn]
	locals := callee.Slots - callee.Arity
	if locals > vmValues-len(m.stack) {
		return fmt.Errorf("stack limit exceeded")
	}
	// Charge initialization too, so large local arrays cannot bypass fuel.
	if locals > m.steps {
		return fmt.Errorf("step limit exceeded")
	}
	m.steps -= locals
	m.frames = append(m.frames, vmFrame{fn: fn, base: len(m.stack) - callee.Arity})
	m.stack = append(m.stack, make([]vmValue, locals)...)
	return nil
}

// Validation already established operand counts and indices. The dynamic
// limit applies across all active frames, including their locals.
func (m *machine) push(v vmValue) error {
	if len(m.stack) == vmValues {
		return fmt.Errorf("stack limit exceeded")
	}
	m.stack = append(m.stack, v)
	return nil
}

func (m *machine) pop() vmValue {
	n := len(m.stack) - 1
	v := m.stack[n]
	m.stack = m.stack[:n]
	return v
}

func (m *machine) execute(f *vmFrame, i Instr) error {
	switch i.Op {
	case OpInt:
		return m.push(vmValue{n: i.Arg})
	case OpText:
		return m.push(m.literals[i.Arg])
	case OpLoad:
		return m.push(m.stack[f.base+int(i.Arg)])
	case OpStore:
		v := m.pop()
		m.stack[f.base+int(i.Arg)] = v
	case OpPop:
		m.pop()
	case OpJump:
		f.pc = int(i.Arg)
	case OpFalse:
		if !m.pop().truth() {
			f.pc = int(i.Arg)
		}
	case OpCall:
		return m.call(int(i.Arg))
	case OpRet:
		v := m.pop()
		m.stack = m.stack[:f.base]
		m.frames = m.frames[:len(m.frames)-1]
		return m.push(v)
	case OpPrint:
		return m.printLine(m.pop().display())
	case OpInput, OpRead:
		return m.read(i.Op == OpRead)
	case OpGet, OpPut:
		return m.dictionary(i.Op)
	case OpOrd:
		v := m.pop()
		if !v.text || v.n != 1 {
			return fmt.Errorf("expected one character")
		}
		r, _ := utf8.DecodeRuneInString(v.s)
		return m.push(vmValue{n: int64(r)})
	case OpNot:
		return m.push(vmBool(!m.pop().truth()))
	case OpNeg:
		v := m.pop()
		if v.text {
			return fmt.Errorf("expected an integer")
		}
		return m.push(vmValue{n: -v.n})
	case OpStr:
		v := m.pop()
		if v.text {
			return m.push(v)
		}
		s := v.display()
		if err := m.allocate(len(s)); err != nil {
			return err
		}
		return m.push(vmText(s))
	case OpNum:
		v := m.pop()
		if !v.text {
			return m.push(v)
		}
		if err := m.charge(len(v.s)); err != nil {
			return err
		}
		n, err := strconv.ParseInt(v.s, 10, 64)
		if err != nil {
			return fmt.Errorf("expected a signed 64-bit decimal integer")
		}
		return m.push(vmValue{n: n})
	case OpLen:
		v := m.pop()
		if !v.text {
			return fmt.Errorf("expected text")
		}
		return m.push(vmValue{n: v.n})
	case OpAt:
		index, v := m.pop(), m.pop()
		if !v.text || index.text {
			return fmt.Errorf("expected text and an integer index")
		}
		if index.n < 0 || index.n >= v.n {
			return fmt.Errorf("index %d out of range", index.n)
		}
		// In valid UTF-8, equal byte and character counts imply ASCII.
		if int64(len(v.s)) == v.n {
			return m.push(vmText(v.s[index.n : index.n+1]))
		}
		if err := m.charge(len(v.s)); err != nil {
			return err
		}
		s := v.s
		for j := int64(0); j < index.n; j++ {
			_, size := utf8.DecodeRuneInString(s)
			s = s[size:]
		}
		_, size := utf8.DecodeRuneInString(s)
		return m.push(vmText(s[:size]))
	case OpAdd, OpSub, OpMul, OpDiv, OpMod, OpEq, OpNe, OpLt, OpLe, OpGt, OpGe:
		y, x := m.pop(), m.pop()
		return m.binary(i.Op, x, y)
	default:
		return fmt.Errorf("unknown opcode %d", i.Op)
	}
	return nil
}

func (m *machine) binary(op Op, x, y vmValue) error {
	if x.text != y.text {
		if op == OpEq || op == OpNe {
			return m.push(vmBool(op == OpNe))
		}
		return fmt.Errorf("operands must have the same type")
	}
	if x.text {
		if err := m.charge(len(x.s) + len(y.s)); err != nil {
			return err
		}
		if op == OpAdd {
			if err := m.allocate(len(x.s) + len(y.s)); err != nil {
				return err
			}
			return m.push(vmValue{n: x.n + y.n, s: x.s + y.s, text: true})
		}
		if op == OpSub || op == OpMul || op == OpDiv || op == OpMod {
			return fmt.Errorf("expected two integers")
		}
	}
	switch op {
	case OpAdd:
		return m.push(vmValue{n: x.n + y.n})
	case OpSub:
		return m.push(vmValue{n: x.n - y.n})
	case OpMul:
		return m.push(vmValue{n: x.n * y.n})
	case OpDiv:
		if y.n == 0 {
			return fmt.Errorf("division by zero")
		}
		return m.push(vmValue{n: x.n / y.n})
	case OpMod:
		if y.n == 0 {
			return fmt.Errorf("remainder by zero")
		}
		return m.push(vmValue{n: x.n % y.n})
	}
	d := cmp.Compare(x.n, y.n)
	if x.text {
		d = cmp.Compare(x.s, y.s)
	}
	switch op {
	case OpEq:
		return m.push(vmBool(d == 0))
	case OpNe:
		return m.push(vmBool(d != 0))
	case OpLt:
		return m.push(vmBool(d < 0))
	case OpLe:
		return m.push(vmBool(d <= 0))
	case OpGt:
		return m.push(vmBool(d > 0))
	default: // OpGe
		return m.push(vmBool(d >= 0))
	}
}

func (m *machine) dictionary(op Op) error {
	var v vmValue
	if op == OpPut {
		v = m.pop()
	}
	key := m.pop()
	if !key.text || len(key.s) > vmKeyBytes {
		return fmt.Errorf("expected a text key of at most %d bytes", vmKeyBytes)
	}
	if op == OpGet {
		return m.push(m.dict[key.s])
	}
	if _, exists := m.dict[key.s]; !exists && len(m.dict) >= vmKeys {
		return fmt.Errorf("dictionary limit exceeded")
	}
	m.dict[key.s] = v
	return m.push(v)
}

// Count created text separately from repeated scans of existing text.
func (m *machine) allocate(n int) error {
	if n > m.textBytes {
		return fmt.Errorf("text allocation limit exceeded")
	}
	m.textBytes -= n
	return nil
}

func (m *machine) charge(n int) error {
	if n > m.workBytes {
		return fmt.Errorf("text work limit exceeded")
	}
	m.workBytes -= n
	return nil
}

func (m *machine) read(all bool) error {
	if m.in == nil {
		return fmt.Errorf("missing input reader")
	}
	// Share the same reader across both operations to retain read-ahead.
	if m.input == nil {
		m.input = bufio.NewReaderSize(m.in, vmLineBytes+2)
	}
	var data []byte
	var err error
	if all {
		// Peek one byte beyond the limit, so even a stream without
		// delimiters cannot grow the input buffer.
		data, err = m.input.Peek(vmLineBytes + 1)
		if err == io.EOF {
			err = nil
		}
	} else {
		data, err = m.input.ReadSlice('\n')
		if err == io.EOF {
			err = nil
		} else if err == nil {
			data = data[:len(data)-1]
			if len(data) > 0 && data[len(data)-1] == '\r' {
				data = data[:len(data)-1]
			}
		}
	}
	if err == bufio.ErrBufferFull || len(data) > vmLineBytes {
		return fmt.Errorf("input limit exceeded")
	}
	if err != nil {
		return fmt.Errorf("input: %w", err)
	}
	if err := m.allocate(len(data)); err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return fmt.Errorf("input is not valid UTF-8")
	}
	value := vmText(string(data))
	if all {
		// Consume the bytes only after copying the borrowed Peek slice.
		if _, err := m.input.Discard(len(data)); err != nil {
			return fmt.Errorf("input: %w", err)
		}
	}
	return m.push(value)
}

func (m *machine) printLine(s string) error {
	if m.out == nil {
		return fmt.Errorf("missing output writer")
	}
	if len(s) >= m.printBytes {
		return fmt.Errorf("output limit exceeded")
	}
	m.printBytes -= len(s) + 1
	for _, part := range []string{s, "\n"} {
		n, err := io.WriteString(m.out, part)
		if err != nil {
			return fmt.Errorf("output: %w", err)
		}
		if n != len(part) {
			return io.ErrShortWrite
		}
	}
	return nil
}
