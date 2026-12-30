//go:build ignore

// Inspect Linux packaged servers, not source, go.mod entries or unstripped
// developer symbols. Go retains its function table in stripped binaries.
package main

import (
	"debug/elf"
	"debug/gosym"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

const internal = "github.com/yetone/alma/server-go/internal/"

func functions(file string) (map[string]bool, error) {
	f, err := elf.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	text, pcln := f.Section(".text"), f.Section(".gopclntab")
	if text == nil || pcln == nil {
		return nil, fmt.Errorf("%s: missing Go ELF sections", file)
	}
	raw, err := pcln.Data()
	if err != nil {
		return nil, err
	}
	tab, err := gosym.NewTable(nil, gosym.NewLineTable(raw, text.Addr))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, fn := range tab.Funcs {
		if strings.HasPrefix(fn.Name, internal) {
			out[strings.TrimPrefix(fn.Name, internal)] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no Alma function entries", file)
	}
	return out, nil
}
func run() error {
	if len(os.Args) != 3 {
		return fmt.Errorf("usage: go run scripts/audit-go-profile.go FULL_GO_SERVER LITE_GO_SERVER")
	}
	full, err := functions(os.Args[1])
	if err != nil {
		return err
	}
	lite, err := functions(os.Args[2])
	if err != nil {
		return err
	}
	removed := []string{}
	for n := range full {
		if !lite[n] {
			removed = append(removed, n)
		}
	}
	sort.Strings(removed)
	// Check actual machine-code entry points, not just substrings anywhere in a binary.
	for _, n := range []string{"chromerelay.Register", "people.(*Service).Register", "computeruse.(*Service).Register"} {
		if !full[n] || lite[n] {
			return fmt.Errorf("dedicated registration %s: Full=%t Lite=%t", n, full[n], lite[n])
		}
	}
	for _, n := range []string{"mcpclient.(*Manager).Initialize", "iabhost.Register", "herdrremote.(*Service).Register", "server.(*Server).startScreenLive"} {
		if !full[n] || !lite[n] {
			return fmt.Errorf("shared function %s: Full=%t Lite=%t", n, full[n], lite[n])
		}
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"full_internal_functions": len(full), "lite_internal_functions": len(lite), "full_only": removed})
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
