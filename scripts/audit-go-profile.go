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
const desktopInternal = "github.com/yetone/alma/desktop-native/internal/"

func functions(file, prefix string) (map[string]bool, error) {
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
		if strings.HasPrefix(fn.Name, prefix) {
			out[strings.TrimPrefix(fn.Name, prefix)] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no Alma function entries", file)
	}
	return out, nil
}
func run() error {
	if len(os.Args) != 3 && len(os.Args) != 5 {
		return fmt.Errorf("usage: go run scripts/audit-go-profile.go FULL_GO_SERVER LITE_GO_SERVER [FULL_DESKTOP LITE_DESKTOP]")
	}
	full, err := functions(os.Args[1], internal)
	if err != nil {
		return err
	}
	lite, err := functions(os.Args[2], internal)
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
	for _, n := range []string{"people.(*Service).Register", "computeruse.(*Service).Register", "localembed.(*Service).Register", "presentations.(*Service).Register", "embedrun.Load"} {
		if !full[n] || lite[n] {
			return fmt.Errorf("dedicated registration %s: Full=%t Lite=%t", n, full[n], lite[n])
		}
	}
	for _, n := range []string{"chromerelay.Register", "mcpclient.(*Manager).Initialize", "iabhost.Register", "herdrremote.(*Service).Register", "server.(*Server).startScreenLive"} {
		if !full[n] || !lite[n] {
			return fmt.Errorf("shared function %s: Full=%t Lite=%t", n, full[n], lite[n])
		}
	}
	report := map[string]any{"full_internal_functions": len(full), "lite_internal_functions": len(lite), "full_only": removed}
	if len(os.Args) == 5 {
		desktopFull, err := functions(os.Args[3], desktopInternal)
		if err != nil {
			return err
		}
		desktopLite, err := functions(os.Args[4], desktopInternal)
		if err != nil {
			return err
		}
		// Actual compiled native page entry points, not just hidden UI.
		omitted := []string{"settingsMemory", "settingsWhisper", "settingsTeam", "settingsActivity", "settingsPeople", "settingsComputerUse", "settingsBots", "settingsChannels", "d6Settings"}
		for _, fn := range omitted {
			name := "app.(*App)." + fn
			if !desktopFull[name] || desktopLite[name] {
				return fmt.Errorf("dedicated Desktop setting %s: Full=%t Lite=%t", name, desktopFull[name], desktopLite[name])
			}
		}
		for _, fn := range []string{"settingsChromeRelay", "settingsChat", "settingsMCP", "settingsAgents", "settingsProviders", "settingsGeneral"} {
			name := "app.(*App)." + fn
			if !desktopFull[name] || !desktopLite[name] {
				return fmt.Errorf("shared Desktop setting %s: Full=%t Lite=%t", name, desktopFull[name], desktopLite[name])
			}
		}
		fb, err := os.Stat(os.Args[3])
		if err != nil {
			return err
		}
		lb, err := os.Stat(os.Args[4])
		if err != nil {
			return err
		}
		report["desktop_full_internal_functions"] = len(desktopFull)
		report["desktop_lite_internal_functions"] = len(desktopLite)
		report["desktop_full_bytes"] = fb.Size()
		report["desktop_lite_bytes"] = lb.Size()
	}
	return json.NewEncoder(os.Stdout).Encode(report)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
