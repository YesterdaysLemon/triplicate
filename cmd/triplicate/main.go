// Command triplicate compiles a decision list, displays it or runs it once.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/YesterdaysLemon/triplicate"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("triplicate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("emit", "rules", "rules, run, go or json")
	input := flags.String("bits", "", "six bits, q0 through q5 from left to right (run only)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: triplicate [-emit rules|run|go|json] [-bits 000001] file.dna")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}

	var bits [6]bool
	switch *mode {
	case "run":
		if len(*input) != len(bits) || strings.Trim(*input, "01") != "" {
			fmt.Fprintln(stderr, "triplicate: -emit run requires six bits, e.g. -bits 000001")
			return 2
		}
		for i := range bits {
			bits[i] = (*input)[i] == '1'
		}
	case "rules", "go", "json":
		if *input != "" {
			fmt.Fprintln(stderr, "triplicate: -bits applies only to -emit run")
			return 2
		}
	default:
		fmt.Fprintf(stderr, "triplicate: unknown -emit value %q\n", *mode)
		return 2
	}
	if err := compileFile(flags.Arg(0), *mode, bits, out); err != nil {
		fmt.Fprintln(stderr, "triplicate:", err)
		return 1
	}
	return 0
}

func compileFile(path, mode string, bits [6]bool, out io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, triplicate.MaxBytes+1))
	if err != nil {
		return err
	}
	a, err := triplicate.Compile(data)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	switch mode {
	case "run":
		_, err = fmt.Fprintln(out, a.Run(bits))
	case "go":
		source, err := a.GoSource()
		if err != nil {
			return err
		}
		_, err = out.Write(source)
		return err
	case "json":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(a)
	case "rules":
		for _, rule := range a.Rules {
			if rule.Test == 6 {
				_, err = fmt.Fprintf(out, "else %d\n", rule.Result)
			} else {
				_, err = fmt.Fprintf(out, "if q%d then %d\n", rule.Test, rule.Result)
			}
			if err != nil {
				return err
			}
		}
	}
	return err
}
