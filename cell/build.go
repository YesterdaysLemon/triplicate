//go:build !js

package cell

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// One evaluator ships in the CLI and in sealed binaries. Only validated
// instructions become literals. No text from the guest becomes Go syntax.
//
//go:embed model.go
var modelSource string

//go:embed vm.go
var machineSource string

// Build seals a decoded program and the interpreter into a standalone
// executable. The offline build uses only Go's standard library.
func Build(p Program, dest string) error {
	if err := Validate(p); err != nil {
		return err
	}
	out, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(out); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular output file")
	}
	dir, err := os.MkdirTemp("", "sprig-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var main bytes.Buffer
	main.WriteString(`package main
import ("fmt"; "os")
func main() {
    p := `)
	// Text constants are quoted individually. Operands are fixed-width integers.
	main.WriteString("Program{Text:[]string{")
	for _, s := range p.Text {
		fmt.Fprintf(&main, "%q,\n", s)
	}
	main.WriteString("},Funcs:[]Function{")
	for _, f := range p.Funcs {
		fmt.Fprintf(&main, "{%d,%d,[]Instr{\n", f.Arity, f.Slots)
		for _, i := range f.Code {
			fmt.Fprintf(&main, "{%d,%d},\n", i.Op, i.Arg)
		}
		main.WriteString("}},\n")
	}
	main.WriteString(`}}
    if err := Run(p,os.Stdin,os.Stdout); err!=nil {fmt.Fprintln(os.Stderr,err);os.Exit(1)}
}
`)
	for file, src := range map[string]string{"model.go": modelSource, "vm.go": machineSource, "main.go": main.String()} {
		if file != "main.go" {
			src = strings.Replace(src, "package cell\n", "package main\n", 1)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(src), 0600); err != nil {
			return err
		}
	}
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", out, "main.go", "model.go", "vm.go")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off", "CGO_ENABLED=0")
	if log, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build: %w\n%s", err, log)
	}
	return nil
}
