package main

import (
	"os"
	"strings"
	"testing"
)

func TestMirror(t *testing.T) {
	source, err := os.ReadFile("../../examples/mirror.dna")
	if err != nil {
		t.Fatal(err)
	}
	want := string(source)
	code, err := compile(source)
	if err != nil {
		t.Fatal(err)
	}
	clear(source) // No source bytes are needed after compilation.
	if got, err := execute(code); err != nil || got != want {
		t.Fatalf("got %q, want %q (error %v)", got, want, err)
	}
}

func TestLiteral(t *testing.T) {
	for _, data := range []string{"", "TGA", push + end + mark, printlnOp + swap + dup} {
		code, err := compile([]byte(literal(data) + printlnOp + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := execute(code); err != nil || got != data+"\n" {
			t.Errorf("literal %q: got %q (error %v)", data, got, err)
		}
	}
}

func TestRejectMalformedSource(t *testing.T) {
	for _, src := range []string{
		"", "\n", "AGA", "XGA\n", "AGA\nAGA\n", "AAGA\n", "TTTAGA\n",
		push + mark + "\n", push + mark + end + "\n", push + end + "\n",
		printlnOp + printlnOp + "\n", strings.Repeat(dup, maxBytes) + printlnOp + "\n",
	} {
		if _, err := compile([]byte(src)); err == nil {
			t.Errorf("accepted malformed input of length %d", len(src))
		}
	}
}

func TestRejectStackErrors(t *testing.T) {
	item := literal("TGA")
	for _, body := range []string{
		"", dup, quote, item + swap, item + concat, item + dup,
		item + strings.Repeat(dup, maxDepth), item + strings.Repeat(quote, 10),
	} {
		code, err := compile([]byte(body + printlnOp + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		if output, err := execute(code); err == nil || output != "" {
			t.Errorf("expected stack error for %q", body)
		}
	}
}
