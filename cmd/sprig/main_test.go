package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func invoke(t *testing.T, code int, input string, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	got := run(args, strings.NewReader(input), &out, &stderr)
	if got != code || (code == 0 && stderr.Len() != 0) || (code != 0 && stderr.Len() == 0) {
		t.Fatalf("%q: exit %d, want %d, stdout %q, stderr %q", args, got, code, &out, &stderr)
	}
	return out.String()
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCompileAndRun(t *testing.T) {
	dir := t.TempDir()
	src := write(t, filepath.Join(dir, "a.sprig"), `fn main() { print("Hello " + input()) }`)
	alt := write(t, filepath.Join(dir, "b.sprig"), `fn main() { print(7*6) }`)
	dna := filepath.Join(dir, "both.dna")
	if out := invoke(t, 0, "", "compile", "-alt", alt, "-o", dna, src); out != "" {
		t.Fatalf("unexpected stdout %q", out)
	}
	if got := invoke(t, 0, "", "compile", "-alt", alt, src); got != read(t, dna) {
		t.Fatal("stdout and file output differ")
	}
	if got := invoke(t, 0, "", "check", dna); got != "ok\n" {
		t.Fatalf("check: %q", got)
	}
	if got := invoke(t, 0, "", "inspect", dna); !strings.Contains(got, "input") || !strings.Contains(got, "print") {
		t.Fatalf("inspect: %q", got)
	}
	if got := invoke(t, 0, "world\n", "run", dna); got != "Hello world\n" {
		t.Fatalf("run: %q", got)
	}
	write(t, dna, strings.Replace(read(t, dna), "CGA", "CGT", 1))
	if got := invoke(t, 0, "", "run", dna); got != "42\n" {
		t.Fatalf("run after selector edit: %q", got)
	}
}

func TestBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a native executable")
	}
	dir := t.TempDir()
	src := write(t, filepath.Join(dir, "main.sprig"), `fn main() { print(num(input())+1) }`)
	dna := write(t, filepath.Join(dir, "main.dna"), invoke(t, 0, "", "compile", src))
	exe := filepath.Join(dir, "native")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	invoke(t, 0, "", "build", "-o", exe, dna)
	cmd := exec.Command(exe)
	cmd.Stdin = strings.NewReader("41\n")
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "42\n" {
		t.Fatalf("native: %q, error %v", out, err)
	}
}

func TestBadInputs(t *testing.T) {
	dir := t.TempDir()
	src := write(t, filepath.Join(dir, "main.sprig"), "fn main() { print(3) }")
	bad := write(t, filepath.Join(dir, "bad.sprig"), "fn main(")
	large := write(t, filepath.Join(dir, "large.sprig"), read(t, src)+strings.Repeat(" ", 1<<20))
	dest := write(t, filepath.Join(dir, "out"), "keep")
	for _, args := range [][]string{
		{"compile", "-o", dest, bad},
		{"compile", "-alt", bad, "-o", dest, src},
		{"compile", large},
		{"check", src}, {"run", src}, {"inspect", src}, {"build", "-o", dest, src},
	} {
		if got := invoke(t, 1, "", args...); got != "" || read(t, dest) != "keep" {
			t.Fatalf("%q: generated output on failure", args)
		}
	}
}

func TestProtectInputs(t *testing.T) {
	dir := t.TempDir()
	src := write(t, filepath.Join(dir, "main.sprig"), "fn main() {}")
	alt := write(t, filepath.Join(dir, "alt.sprig"), "fn main() { print(1) }")
	dna := write(t, filepath.Join(dir, "main.dna"), invoke(t, 0, "", "compile", src))
	invoke(t, 1, "", "compile", "-o", src, src)
	invoke(t, 1, "", "compile", "-alt", alt, "-o", alt, src)
	invoke(t, 1, "", "build", "-o", dna, dna)
	invoke(t, 1, "", "build", "-o", dir+"/missing/../main.dna", dna)
	invoke(t, 0, "", "check", dna)
	alias := filepath.Join(dir, "alias")
	if err := os.Link(alt, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	invoke(t, 1, "", "compile", "-alt", alt, "-o", alias, src)
	if read(t, alt) != "fn main() { print(1) }" {
		t.Fatal("alternate source changed")
	}
}

func TestUsage(t *testing.T) {
	if !strings.Contains(invoke(t, 0, "", "--help"), "sprig compile") {
		t.Fatal("missing help")
	}
	for _, args := range [][]string{
		nil, {"unknown"}, {"compile"}, {"run", "a", "b"}, {"build", "a"},
		{"check", "-o", "b", "a"}, {"build", "-alt", "a", "-o", "b", "c"},
	} {
		if got := invoke(t, 2, "", args...); got != "" {
			t.Fatalf("%q: unexpected stdout %q", args, got)
		}
	}
}
