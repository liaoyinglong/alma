package main

import "testing"

func TestLiteDesktopProfileEnv(t *testing.T) {
	for input, want := range map[string]string{"": "-tags=alma_lite", "-overlay=/tmp/overlay.json": "-overlay=/tmp/overlay.json -tags=alma_lite", "-tags=custom -overlay=/tmp/overlay.json": "-tags=custom,alma_lite -overlay=/tmp/overlay.json", "-tags=custom,alma_lite": "-tags=custom,alma_lite"} {
		if got := withLiteDesktopTag(input); got != want {
			t.Fatalf("%q -> %q want %q", input, got, want)
		}
	}
	env := []string{"GOROOT=/tmp/go", "GOFLAGS=-overlay=/tmp/overlay.json"}
	full := (&packer{profile: "full"}).desktopProfileEnv(env)
	if full[1] != env[1] {
		t.Fatal("Full environment changed")
	}
	lite := (&packer{profile: "lite"}).desktopProfileEnv(append([]string(nil), env...))
	if lite[1] != "GOFLAGS=-overlay=/tmp/overlay.json -tags=alma_lite" {
		t.Fatal(lite)
	}
}
