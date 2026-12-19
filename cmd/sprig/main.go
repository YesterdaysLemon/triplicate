// Command sprig compiles Sprig source and works with digital .dna programs.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/YesterdaysLemon/triplicate/cell"
)

const usage = `Usage:
  sprig compile [-alt other.sprig] [-o out.dna] in.sprig
  sprig check file.dna
  sprig inspect file.dna
  sprig run file.dna
  sprig build -o executable file.dna

compile writes to stdout by default. Use -alt to include a second program.
check validates the file, inspect lists instructions, and run uses stdin and stdout.
build creates a native executable with the Go toolchain.`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}

	cmd := args[0]
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, usage) }
	var dest, alt string
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprintln(out, usage)
		return 0
	case "compile":
		flags.StringVar(&alt, "alt", "", "second Sprig source")
		flags.StringVar(&dest, "o", "", "output .dna file")
	case "build":
		flags.StringVar(&dest, "o", "", "output executable")
	case "check", "inspect", "run":
	default:
		fmt.Fprintf(stderr, "sprig: unknown command %q\n", cmd)
		flags.Usage()
		return 2
	}
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 || (cmd == "build" && dest == "") {
		flags.Usage()
		return 2
	}

	if err := execute(cmd, flags.Arg(0), alt, dest, in, out); err != nil {
		fmt.Fprintln(stderr, "sprig:", err)
		return 1
	}
	return 0
}

// Compare file identities so hard links and symlinks cannot hide an input.
func checkOutput(dest string, inputs ...string) error {
	target, err := os.Stat(dest)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !target.Mode().IsRegular() {
		return fmt.Errorf("%s: output must be a regular file", dest)
	}
	for _, path := range inputs {
		if path == "" {
			continue
		}
		input, err := os.Stat(path)
		if err != nil {
			return err
		}
		if os.SameFile(target, input) {
			return fmt.Errorf("refusing to overwrite input %s", path)
		}
	}
	return nil
}

func readFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: exceeds %d bytes", path, limit)
	}
	return data, nil
}

func compileSource(path string) (cell.Program, error) {
	src, err := readFile(path, 1<<20)
	if err != nil {
		return cell.Program{}, err
	}
	p, err := cell.Compile(string(src))
	if err != nil {
		return cell.Program{}, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

func compileFile(path, alt, dest string, out io.Writer) error {
	p, err := compileSource(path)
	if err != nil {
		return err
	}
	var extra []cell.Program
	if alt != "" {
		q, err := compileSource(alt)
		if err != nil {
			return err
		}
		extra = append(extra, q)
	}
	data, err := cell.Encode(p, extra...)
	if err != nil {
		return err
	}
	if _, err := cell.Decode(data); err != nil {
		return fmt.Errorf("checking encoded program: %w", err)
	}
	if dest != "" {
		return os.WriteFile(dest, data, 0o644)
	}
	_, err = out.Write(data)
	return err
}

func execute(cmd, path, alt, dest string, in io.Reader, out io.Writer) error {
	if cmd == "build" {
		// Check the same cleaned path that Build passes to the Go tool.
		abs, err := filepath.Abs(dest)
		if err != nil {
			return err
		}
		dest = abs
	}
	if dest != "" {
		if err := checkOutput(dest, path, alt); err != nil {
			return err
		}
	}
	if cmd == "compile" {
		return compileFile(path, alt, dest, out)
	}

	data, err := readFile(path, cell.MaxGenomeBytes)
	if err != nil {
		return err
	}
	p, err := cell.Decode(data)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	switch cmd {
	case "check":
		_, err = fmt.Fprintln(out, "ok")
	case "inspect":
		_, err = io.WriteString(out, cell.Listing(p))
	case "run":
		err = cell.Run(p, in, out)
	case "build":
		err = cell.Build(p, dest)
	}
	return err
}
