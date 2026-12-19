//go:build js && wasm

// The browser calls the same compiler, linker and virtual machine as the CLI.
package main

import (
	"encoding/json"
	"fmt"
	"github.com/YesterdaysLemon/triplicate/cell"
	"strings"
	"syscall/js"
)

func main() {
	js.Global().Set("sprig", js.FuncOf(func(_ js.Value, args []js.Value) any {
		data := map[string]string{"dna": "", "listing": "", "output": "", "error": ""}
		if len(args) < 2 {
			data["error"] = "expected action and source"
		} else {
			other := ""
			if len(args) > 2 {
				other = args[2].String()
			}
			if err := execute(data, args[0].String(), args[1].String(), other); err != nil {
				data["error"] = err.Error()
			}
		}
		out, _ := json.Marshal(data)
		return string(out)
	}))
	select {}
}

func execute(data map[string]string, action, src, other string) error {
	if len(src)+len(other) > 1<<20 {
		return fmt.Errorf("playground limit is 1 MiB, try the CLI for larger files")
	}
	switch action {
	case "compile":
		a, err := cell.Compile(src)
		if err != nil {
			return fmt.Errorf("A: %w", err)
		}
		var alt []cell.Program
		if other != "" {
			t, err := cell.Compile(other)
			if err != nil {
				return fmt.Errorf("T: %w", err)
			}
			alt = append(alt, t)
		}
		encoded, err := cell.Encode(a, alt...)
		if err != nil {
			return err
		}
		if len(encoded) > 1<<20 {
			return fmt.Errorf("generated genome exceeds 1 MiB, use the CLI")
		}
		src = string(encoded)
		data["dna"] = src
	case "inspect", "run":
	default:
		return fmt.Errorf("unknown action")
	}
	p, err := cell.Decode([]byte(src))
	if err != nil {
		return err
	}
	data["listing"] = cell.Listing(p)
	if action == "run" {
		var out strings.Builder
		err = cell.Run(p, strings.NewReader(other), &out)
		data["output"] = out.String()
	}
	return err
}
