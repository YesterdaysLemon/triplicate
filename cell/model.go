// Package cell implements Sprig and Triplicate's general-purpose digital machine.
package cell

import (
	"fmt"
	"unicode/utf8"
)

// Function zero is the entry point. A slot belongs to a single invocation.
type Program struct {
	Funcs []Function
	Text  []string
}
type Function struct {
	Arity, Slots int
	Code         []Instr
}
type Instr struct {
	Op  Op
	Arg int64
}
type Op uint8

const (
	OpInt Op = iota
	OpText
	OpLoad
	OpStore
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
	OpNot
	OpJump
	OpFalse
	OpCall
	OpRet
	OpPrint
	OpPop
	OpInput
	OpLen
	OpAt
	OpStr
	OpNum
	OpGet
	OpPut
	OpRead
	OpOrd
)

type effect struct {
	name       string
	take, give int
	operand    string
}

var effects = [...]effect{
	OpInt: {"int", 0, 1, "literal"}, OpText: {"text", 0, 1, "text"},
	OpLoad: {"load", 0, 1, "slot"}, OpStore: {"store", 1, 0, "slot"},
	OpAdd: {"add", 2, 1, ""}, OpSub: {"sub", 2, 1, ""}, OpMul: {"mul", 2, 1, ""},
	OpDiv: {"div", 2, 1, ""}, OpMod: {"mod", 2, 1, ""}, OpNeg: {"neg", 1, 1, ""},
	OpEq: {"eq", 2, 1, ""}, OpNe: {"ne", 2, 1, ""}, OpLt: {"lt", 2, 1, ""},
	OpLe: {"le", 2, 1, ""}, OpGt: {"gt", 2, 1, ""}, OpGe: {"ge", 2, 1, ""},
	OpNot: {"not", 1, 1, ""}, OpJump: {"jump", 0, 0, "pc"}, OpFalse: {"false", 1, 0, "pc"},
	OpCall: {"call", 0, 1, "fn"}, OpRet: {"return", 1, 0, ""},
	OpPrint: {"print", 1, 0, ""}, OpPop: {"pop", 1, 0, ""}, OpInput: {"input", 0, 1, ""},
	OpLen: {"len", 1, 1, ""}, OpAt: {"at", 2, 1, ""}, OpStr: {"str", 1, 1, ""},
	OpNum: {"num", 1, 1, ""}, OpGet: {"get", 1, 1, ""}, OpPut: {"put", 2, 1, ""},
	OpRead: {"read", 0, 1, ""}, OpOrd: {"ord", 1, 1, ""},
}

func (op Op) String() string {
	if int(op) >= len(effects) {
		return "invalid"
	}
	return effects[op].name
}

const (
	maxFuncs = 4096
	maxText  = 65536
	maxCode  = 262144
	maxSlots = 65536
)

// Validate checks every operand, including dead code. Stack height must agree
// along all reachable edges, including back edges. Values are dynamically typed.
func Validate(p Program) error {
	if len(p.Funcs) < 1 || len(p.Funcs) > maxFuncs || p.Funcs[0].Arity != 0 {
		return fmt.Errorf("need 1..%d functions and a zero-argument entry", maxFuncs)
	}
	if len(p.Text) > maxText {
		return fmt.Errorf("too many text constants")
	}
	size := 0
	for i, s := range p.Text {
		size += len(s)
		if size > 1<<20 || !utf8.ValidString(s) {
			return fmt.Errorf("text %d: require UTF-8 and at most 1 MiB total", i)
		}
	}
	total := 0
	for i, f := range p.Funcs {
		total += len(f.Code)
		if total > maxCode || len(f.Code) == 0 || f.Arity < 0 || f.Arity > f.Slots || f.Slots > maxSlots {
			return fmt.Errorf("function %d: invalid arity, slot count or program size", i)
		}
	}
	for i, f := range p.Funcs {
		if err := checkFunction(p, f); err != nil {
			return fmt.Errorf("function %d: %w", i, err)
		}
	}
	return nil
}
func checkFunction(p Program, f Function) error {
	for pc, ins := range f.Code {
		if int(ins.Op) >= len(effects) {
			return fmt.Errorf("instruction %d: unknown opcode %d", pc, ins.Op)
		}
		var limit int
		switch effects[ins.Op].operand {
		case "literal":
			continue
		case "text":
			limit = len(p.Text)
		case "slot":
			limit = f.Slots
		case "pc":
			limit = len(f.Code)
		case "fn":
			limit = len(p.Funcs)
		case "":
			limit = 1 // only zero is canonical
		}
		if ins.Arg < 0 || ins.Arg >= int64(limit) {
			return fmt.Errorf("instruction %d: invalid %s operand %d", pc, ins.Op, ins.Arg)
		}
	}
	heights := make([]int, len(f.Code))
	for i := range heights {
		heights[i] = -1
	}
	heights[0] = 0
	queue := []int{0}
	follow := func(pc, h int) error {
		if pc >= len(heights) {
			return fmt.Errorf("execution falls off end")
		}
		if heights[pc] < 0 {
			heights[pc] = h
			queue = append(queue, pc)
		} else if heights[pc] != h {
			return fmt.Errorf("instruction %d: inconsistent stack height", pc)
		}
		return nil
	}
	for len(queue) > 0 {
		pc := queue[0]
		queue = queue[1:]
		ins := f.Code[pc]
		e := effects[ins.Op]
		if ins.Op == OpCall {
			e.take = p.Funcs[ins.Arg].Arity
		}
		h := heights[pc] - e.take + e.give
		if heights[pc] < e.take || (ins.Op == OpRet && h != 0) {
			return fmt.Errorf("instruction %d: invalid stack for %s", pc, ins.Op)
		}
		if ins.Op == OpJump || ins.Op == OpFalse {
			if err := follow(int(ins.Arg), h); err != nil {
				return err
			}
		}
		if ins.Op != OpJump && ins.Op != OpRet {
			if err := follow(pc+1, h); err != nil {
				return err
			}
		}
	}
	return nil
}
