package triplicate

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStandaloneGo(t *testing.T) {
	// An asymmetric order exposes both bit reversal and priority changes.
	a := Assembly{Rules: []Rule{
		{Test: 3, Result: 1}, {Test: 5, Result: 4}, {Test: 0, Result: 2},
		{Test: 2, Result: 5}, {Test: 1, Result: 6}, {Test: 4, Result: 3},
		{Test: 6, Result: 0},
	}}
	source, err := a.GoSource()
	if err != nil {
		t.Fatal(err)
	}
	if formatted, err := format.Source(source); err != nil || !bytes.Equal(formatted, source) {
		t.Fatalf("expected gofmt output, got %s (error %v)", source, err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), source, 0600); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "judge.exe")
	build := exec.Command("go", "build", "-o", program, "main.go")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building generated program: %v\n%s", err, output)
	}

	for n := range 64 {
		arg := fmt.Sprintf("%06b", n)
		var bits [6]bool
		for i := range bits {
			bits[i] = arg[i] == '1'
		}
		want := fmt.Sprintln(a.Run(bits))
		if got, err := exec.Command(program, arg).CombinedOutput(); err != nil || string(got) != want {
			t.Fatalf("%s: got %q (error %v), want %q", arg, got, err, want)
		}
	}
	for _, args := range [][]string{nil, {""}, {"10101"}, {"0000001"}, {"10000x"}, {"000000", "111111"}} {
		if output, err := exec.Command(program, args...).Output(); err == nil || len(output) != 0 {
			t.Errorf("%q: expected failure without a result, got %q (error %v)", args, output, err)
		}
	}
}

func TestGoSourceChecksRules(t *testing.T) {
	for _, rules := range [][]Rule{
		nil,
		{{Test: 0}},
		{{Test: 6}, {Test: 6}},
		{{Test: -1}, {Test: 6}},
		{{Test: 1}, {Test: 6, Result: 7}},
		{{Test: 0}, {Test: 0}, {Test: 6}},
	} {
		if _, err := (&Assembly{Rules: rules}).GoSource(); err == nil {
			t.Errorf("accepted invalid rules %+v", rules)
		}
	}
}
