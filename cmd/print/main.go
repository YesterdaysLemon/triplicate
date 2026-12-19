// Command print runs the experimental triplet stack language in QUINE.md.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	push      = "AAA"
	mark      = "AAC"
	end       = "AAT"
	dup       = "ACA"
	quote     = "ACC"
	swap      = "ACG"
	concat    = "ACT"
	printlnOp = "AGA"

	maxBytes = 4096 // per line, including the final newline
	maxDepth = 64
)

type instruction struct {
	op, data string
}

var arity = map[string]int{push: 0, dup: 1, quote: 1, swap: 2, concat: 2, printlnOp: 1}

// A literal is AAA (AAC word)* AAT. Even the delimiter can be data.
func compile(source []byte) ([]instruction, error) {
	if len(source) > maxBytes || len(source) < 4 || source[len(source)-1] != '\n' {
		return nil, fmt.Errorf("expected a nonempty line of at most %d bytes ending in LF", maxBytes)
	}
	line := source[:len(source)-1]
	if len(line)%3 != 0 || len(bytes.Trim(line, "ACGT")) != 0 {
		return nil, fmt.Errorf("expected complete uppercase ACGT triplets")
	}
	var code []instruction
	for i := 0; i < len(line); {
		op := string(line[i : i+3])
		i += 3
		if _, ok := arity[op]; !ok {
			return nil, fmt.Errorf("triplet %d: unknown instruction %q", i/3, op)
		}
		inst := instruction{op: op}
		switch op {
		case push:
			var data strings.Builder
			for i+6 <= len(line) && string(line[i:i+3]) == mark {
				data.Write(line[i+3 : i+6])
				i += 6
			}
			if i == len(line) || string(line[i:i+3]) != end {
				return nil, fmt.Errorf("triplet %d: expected AAC plus data, or AAT", i/3+1)
			}
			inst.data = data.String()
			i += 3
		case printlnOp:
			if i != len(line) {
				return nil, fmt.Errorf("print must be last")
			}
		}
		code = append(code, inst)
	}
	if code[len(code)-1].op != printlnOp {
		return nil, fmt.Errorf("missing final print")
	}
	return code, nil
}

func literal(data string) string {
	var b strings.Builder
	b.WriteString(push)
	for i := 0; i < len(data); i += 3 {
		b.WriteString(mark)
		b.WriteString(data[i : i+3])
	}
	b.WriteString(end)
	return b.String()
}

// execute sees only decoded instructions. Its only input values are literals.
func execute(code []instruction) (string, error) {
	var stack []string
	for i, inst := range code {
		n := len(stack)
		if n < arity[inst.op] {
			return "", fmt.Errorf("instruction %d: stack underflow", i+1)
		}
		switch inst.op {
		case push:
			stack = append(stack, inst.data)
		case dup:
			stack = append(stack, stack[n-1])
		case quote:
			stack[n-1] = literal(stack[n-1])
		case swap:
			stack[n-2], stack[n-1] = stack[n-1], stack[n-2]
		case concat:
			stack[n-2] += stack[n-1]
			stack = stack[:n-1]
		case printlnOp:
			if n != 1 {
				return "", fmt.Errorf("print requires exactly one value, got %d", n)
			}
			return stack[0] + "\n", nil
		}
		if len(stack) > maxDepth || len(stack[len(stack)-1]) >= maxBytes {
			return "", fmt.Errorf("instruction %d: stack or value limit exceeded", i+1)
		}
	}
	return "", fmt.Errorf("missing print")
}

func run(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	source, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return err
	}
	code, err := compile(source)
	if err != nil {
		return err
	}
	text, err := execute(code)
	if err != nil {
		return err
	}
	_, err = io.WriteString(os.Stdout, text)
	return err
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: print file.dna")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "print:", err)
		os.Exit(1)
	}
}
