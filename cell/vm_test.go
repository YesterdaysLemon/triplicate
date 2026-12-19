package cell

import (
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"
)

func vmProgram(code ...Instr) Program {
	code = append(code, Instr{OpInt, 0}, Instr{OpRet, 0})
	return Program{Funcs: []Function{{Code: code}}}
}

func TestVMFrames(t *testing.T) {
	// Keep a temporary alive below the arguments. Call twice to check
	// that the second invocation does not inherit the first one's locals.
	p := vmProgram(
		Instr{OpInt, 10}, Instr{OpInt, 4}, Instr{OpInt, 3}, Instr{OpCall, 1},
		Instr{OpAdd, 0}, Instr{OpPrint, 0},
		Instr{OpInt, 0}, Instr{OpInt, 6}, Instr{OpCall, 1}, Instr{OpPrint, 0},
	)
	p.Funcs = append(p.Funcs, Function{Arity: 2, Slots: 3, Code: []Instr{
		{OpLoad, 2}, {OpPrint, 0}, {OpInt, 99}, {OpStore, 2},
		{OpLoad, 0}, {OpLoad, 1}, {OpSub, 0}, {OpRet, 0},
	}})
	var out strings.Builder
	if err := Run(p, nil, &out); err != nil || out.String() != "0\n11\n0\n-6\n" {
		t.Fatalf("output %q, error %v", out.String(), err)
	}
}

func TestVMScalars(t *testing.T) {
	for _, tc := range []struct {
		want string
		code []Instr
	}{
		{"-9223372036854775808", []Instr{{OpInt, math.MaxInt64}, {OpInt, 1}, {OpAdd, 0}}},
		{"-9223372036854775808", []Instr{{OpInt, math.MinInt64}, {OpInt, -1}, {OpDiv, 0}}},
		{"-1", []Instr{{OpInt, -7}, {OpInt, 3}, {OpMod, 0}}},
		{"0", []Instr{{OpInt, 0}, {OpText, 0}, {OpEq, 0}}},
		{"1", []Instr{{OpInt, 0}, {OpText, 0}, {OpNe, 0}}},
		{"1", []Instr{{OpText, 0}, {OpText, 1}, {OpLt, 0}}},
		{"1", []Instr{{OpText, 0}, {OpNot, 0}}},
		{"3", []Instr{{OpText, 1}, {OpText, 2}, {OpAdd, 0}, {OpLen, 0}}},
		{"128512", []Instr{{OpText, 1}, {OpInt, 1}, {OpAt, 0}, {OpOrd, 0}}},
		{"a", []Instr{{OpText, 2}, {OpInt, 0}, {OpAt, 0}}},
	} {
		p := vmProgram(append(tc.code, Instr{OpPrint, 0})...)
		p.Text = []string{"", "é😀", "a"}
		var out strings.Builder
		if err := Run(p, nil, &out); err != nil || out.String() != tc.want+"\n" {
			t.Errorf("%v: got %q, %v, want %q", tc.code, out.String(), err, tc.want)
		}
	}
}

func TestVMDictionaryLifetime(t *testing.T) {
	p := vmProgram(
		Instr{OpText, 0}, Instr{OpGet, 0}, Instr{OpPrint, 0},
		Instr{OpText, 0}, Instr{OpText, 1}, Instr{OpPut, 0}, Instr{OpPrint, 0},
		Instr{OpText, 0}, Instr{OpGet, 0}, Instr{OpPrint, 0},
	)
	p.Text = []string{"key", "value"}
	for i := 0; i < 2; i++ {
		var out strings.Builder
		if err := Run(p, nil, &out); err != nil || out.String() != "0\nvalue\nvalue\n" {
			t.Fatalf("run %d: %q, %v", i, out.String(), err)
		}
	}
}

func TestVMFailures(t *testing.T) {
	for _, tc := range []struct {
		want string
		code []Instr
	}{
		{"division by zero", []Instr{{OpInt, 4}, {OpInt, 0}, {OpDiv, 0}}},
		{"remainder by zero", []Instr{{OpInt, 4}, {OpInt, 0}, {OpMod, 0}}},
		{"same type", []Instr{{OpInt, 1}, {OpText, 0}, {OpAdd, 0}}},
		{"two integers", []Instr{{OpText, 0}, {OpText, 0}, {OpMul, 0}}},
		{"out of range", []Instr{{OpText, 0}, {OpInt, -1}, {OpAt, 0}}},
		{"out of range", []Instr{{OpText, 0}, {OpInt, 2}, {OpAt, 0}}},
		{"one character", []Instr{{OpText, 0}, {OpOrd, 0}}},
		{"decimal", []Instr{{OpText, 0}, {OpNum, 0}}},
		{"text key", []Instr{{OpInt, 1}, {OpGet, 0}}},
		{"256 bytes", []Instr{{OpText, 1}, {OpInt, 1}, {OpPut, 0}}},
	} {
		p := vmProgram(append(tc.code, Instr{OpPop, 0})...)
		p.Text = []string{" 2", strings.Repeat("é", 129)}
		err := Run(p, nil, io.Discard)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "function 0 pc ") {
			t.Errorf("%v: got %v, want %q", tc.code, err, tc.want)
		}
	}
}

type vmShortWriter struct{}

func (vmShortWriter) Write([]byte) (int, error) { return 0, nil }

func TestVMStreams(t *testing.T) {
	p := vmProgram(Instr{OpInput, 0}, Instr{OpPrint, 0}, Instr{OpRead, 0}, Instr{OpPrint, 0}, Instr{OpInput, 0}, Instr{OpPrint, 0})
	var out strings.Builder
	if err := Run(p, strings.NewReader("a\r\nb\nc"), &out); err != nil || out.String() != "a\nb\nc\n\n" {
		t.Fatalf("output %q, error %v", out.String(), err)
	}
	if err := Run(p, strings.NewReader("abc"), vmShortWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write: %v", err)
	}
	for _, op := range []Op{OpInput, OpRead} {
		p := vmProgram(Instr{op, 0}, Instr{OpPop, 0})
		if err := Run(p, iotest.ErrReader(io.ErrUnexpectedEOF), nil); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%s reader failure: %v", op, err)
		}
		for _, input := range []string{"\xff", strings.Repeat("x", vmLineBytes+1)} {
			if err := Run(p, strings.NewReader(input), nil); err == nil {
				t.Errorf("%s accepted invalid input", op)
			}
		}
	}
}

func TestVMLimits(t *testing.T) {
	depth := vmProgram(Instr{OpCall, 0}, Instr{OpPop, 0})
	stack := vmProgram()
	stack.Funcs[0].Slots = vmValues
	for want, p := range map[string]Program{
		"step limit":  vmProgram(Instr{OpJump, 0}),
		"call depth":  depth,
		"stack limit": stack,
	} {
		if err := Run(p, nil, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q, got %v", want, err)
		}
	}
}

func TestVMValidatesBeforeOutput(t *testing.T) {
	p := vmProgram(Instr{OpInt, 42}, Instr{OpPrint, 0}, Instr{OpLoad, 42})
	var out strings.Builder
	if err := Run(p, nil, &out); err == nil || out.Len() != 0 {
		t.Fatalf("output %q, error %v", out.String(), err)
	}
}
