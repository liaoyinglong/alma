package liteprofile

import "testing"

func TestLiteProfile(t *testing.T) {
	t.Setenv("ALMA_LITE", "")
	if !Enabled() {
		t.Fatal("Lite must be the default")
	}
	for _, name := range []string{"voice", "herdr", "memory-management", "personal-agent", "bots", "telegram", "team"} {
		if BundledSkillAllowed(name, "bundled") || !BundledSkillAllowed(name, "project") {
			t.Fatalf("wrong source gate: %s", name)
		}
	}
	for _, name := range []string{"thread-management", "relay-setup", "artifact-sidebar", "send-file", "web-search"} {
		if !BundledSkillAllowed(name, "bundled") {
			t.Fatalf("core skill lost: %s", name)
		}
	}
	t.Setenv("ALMA_LITE", "0")
	if Enabled() || !BundledSkillAllowed("memory-management", "bundled") {
		t.Fatal("upstream comparison unavailable")
	}
}
