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
		if slices.Contains(workers, "whisper.worker.js") != (mode == "full") || slices.Contains(deps, "discord.js") != (mode == "full") {
			t.Fatalf("%s workers=%v dependencies=%v", mode, workers, deps)
		}
		for _, want := range []string{"messageScan.worker.js", "embedding.worker.js", "jpegEncoder.worker.js", "presentationCompiler.worker.js", "presentationRenderer.worker.js"} {
			if !slices.Contains(workers, want) {
				t.Fatalf("%s missing shared worker %s", mode, want)
			}
		}
		for _, want := range []string{"ws", "node-pty", "@napi-rs/canvas", "@huggingface/transformers", "sqlite-vec", "@mozilla/readability"} {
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
			if mode == "lite" && name == "whisper.worker.js" {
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
