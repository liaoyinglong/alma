package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestSharedPackageNames(t *testing.T) {
	for _, v := range []struct{ profile, goos, want string }{
		{"lite", "linux", "d-alma"}, {"lite", "windows", "D-Alma.exe"}, {"lite", "darwin", "D-Alma"},
		{"full", "linux", "alma"}, {"full", "windows", "Alma.exe"}, {"full", "darwin", "Alma"},
	} {
		p := packer{profile: v.profile, goos: v.goos}
		if got := filepath.Base(p.exeIn("root")); got != v.want {
			t.Fatalf("%s/%s: %s", v.profile, v.goos, got)
		}
	}
}

func TestSharedPackageIdentity(t *testing.T) {
	for _, goos := range []string{"darwin", "windows", "linux"} {
		p := packer{profile: "lite", goos: goos, z1: z1Opts{takeover: true}, k2: k2Opts{winInstallDir: "Alma"}}
		cfg := map[string]any{"name": "Alma", "slug": "alma", "identifier": "com.yetone.alma", "urlSchemes": []string{"alma"}}
		p.applyClientIdentity(cfg)
		p.k2Config(cfg)
		if cfg["name"] != "D-Alma" || cfg["slug"] != "d-alma" || cfg["identifier"] != "com.liaoyinglong.dalma" || !reflect.DeepEqual(cfg["urlSchemes"], []string{"d-alma"}) || p.z1.takeover || p.k2.winInstallDir != "D-Alma" || cfg["windows"].(map[string]any)["installDirName"] != "D-Alma" {
			t.Fatal(cfg, p.z1, p.k2)
		}
		if !reflect.DeepEqual(cfg["linux"].(map[string]any)["command"], []string{"d-alma"}) {
			t.Fatal(cfg)
		}
	}
}
