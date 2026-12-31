package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLitePackagedRuntime(t *testing.T) {
	repo := almaRepo(t)
	for _, mode := range []string{"full", "lite"} {
		p := &packer{repo: repo, profile: mode}
		workers, deps := p.serverWorkers(), p.runtimePackages()
		if mode == "lite" && !slices.Equal(workers, liteServerWorkers) {
			t.Fatalf("Lite worker inventory %v != fallback %v", workers, liteServerWorkers)
		}
		for _, name := range []string{"embedding.worker.js", "presentationCompiler.worker.js", "presentationRenderer.worker.js", "presentationMaterialExtractor.worker.js"} {
			if slices.Contains(workers, name) != (mode == "full") {
				t.Fatalf("%s worker %s", mode, name)
			}
		}
		if slices.Contains(deps, "@huggingface/transformers") != (mode == "full") {
			t.Fatalf("%s transformer dependency %v", mode, deps)
		}
		if slices.Contains(workers, "whisper.worker.js") != (mode == "full") || slices.Contains(deps, "discord.js") != (mode == "full") {
			t.Fatalf("%s workers=%v dependencies=%v", mode, workers, deps)
		}
		for _, want := range []string{"messageScan.worker.js", "jpegEncoder.worker.js"} {
			if !slices.Contains(workers, want) {
				t.Fatalf("%s missing shared worker %s", mode, want)
			}
		}
		for _, want := range []string{"ws", "node-pty", "@napi-rs/canvas", "sqlite-vec", "@mozilla/readability"} {
			if !slices.Contains(deps, want) {
				t.Fatalf("%s missing shared dependency %s", mode, want)
			}
		}
	}
	// Never change Full's fallback slice by filtering Lite in-place.
	lite := &packer{repo: t.TempDir(), profile: "lite"}
	full := &packer{repo: lite.repo, profile: "full"}
	_ = lite.serverWorkers()
	_ = lite.runtimePackages()
	if !slices.Contains(full.serverWorkers(), "whisper.worker.js") || !slices.Contains(full.runtimePackages(), "discord.js") {
		t.Fatal("fallback profile contaminated")
	}

	// Stage bundles by the production path, including a stale existing Full
	// compiled worker in bin/. Test files are sentinels, not real binaries.
	repo = t.TempDir()
	bin := filepath.Join(repo, "bin")
	if err := os.Mkdir(bin, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range defaultServerWorkers {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"full", "lite"} {
		p := &packer{repo: repo, profile: mode}
		lib := t.TempDir()
		if err := p.stageServerWorkers(lib); err != nil {
			t.Fatal(err)
		}
		for _, name := range defaultServerWorkers {
			b, err := os.ReadFile(filepath.Join(lib, name))
			if mode == "lite" && !slices.Contains(liteServerWorkers, name) {
				if !os.IsNotExist(err) {
					t.Fatalf("stale worker shipped: %v", err)
				}
				continue
			}
			if err != nil || string(b) != name {
				t.Fatalf("%s %s: %v", mode, name, err)
			}
		}
	}
}

func TestLiteSkipsFullOnlyMacHelpers(t *testing.T) {
	full := (&packer{profile: "full"}).x4Helpers()
	if len(full) != 4 {
		t.Fatalf("full helpers = %+v, want 4", full)
	}
	lite := (&packer{profile: "lite"}).x4Helpers()
	if len(lite) != 1 || lite[0].app != "Alma Computer Use.app" {
		t.Fatalf("lite helpers = %+v, want only Alma Computer Use.app", lite)
	}
}

// The native packager must not build standalone clients or copy stale Full
// outputs, even when vendor=fetch would ordinarily build missing bundles.
func TestLiteOptionalClients(t *testing.T) {
	repo := t.TempDir()
	bin := filepath.Join(repo, "bin")
	if err := os.Mkdir(bin, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "package.json"), []byte(`{"scripts":{"build:tui":"fixture","build:computer-use-mcp":"fixture"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	lite := &packer{repo: repo, profile: "lite"}
	lite.k2.vendor = "fetch"
	t.Setenv("PATH", t.TempDir()) // prove it does not try pnpm
	if err := lite.k2EnsureCLI(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "tui.mjs"), []byte("stale Full TUI"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"full", "lite"} {
		p := &packer{repo: repo, profile: profile, wt: repo, version: "1.0"}
		dir := t.TempDir()
		if err := p.stageTUI(dir); err != nil {
			t.Fatal(err)
		}
		built := false
		if err := p.stageWeb(dir, func(wt, out, version string) error {
			if wt != repo || out != filepath.Join(dir, "web") || version != "1.0" {
				t.Fatal("wrong Web build invocation")
			}
			built = true
			return os.MkdirAll(out, 0755)
		}); err != nil {
			t.Fatal(err)
		}
		full := profile == "full"
		if exists(filepath.Join(dir, "tui.mjs")) != full || exists(filepath.Join(dir, "web")) != full || built != full {
			t.Fatal("wrong optional clients for", profile)
		}
	}
}

func TestLiteVendorTools(t *testing.T) {
	for _, profile := range []string{"lite", "full"} {
		p := &packer{profile: profile}
		tools := p.profileVendorTools()
		if !slices.Contains(tools, "bun") || !slices.Contains(tools, "rtk") {
			t.Fatal("shared runtime tools lost", tools)
		}
		for _, excluded := range []string{"uv", "lark-cli"} {
			if slices.Contains(tools, excluded) != (profile == "full") {
				t.Fatalf("%s wrong vendor list %v", profile, tools)
			}
		}
	}
}
