package app

import "testing"

func TestCompiledProductSettingsRegistration(t *testing.T) {
	t.Setenv("ALMA_LITE", "0")
	for _, id := range []string{"team", "people", "whisper", "channels", "personal", "bots", "memory", "activity", "computer-use"} {
		if dest, anchor := compiledSettingsDestination(id, "old-anchor"); desktopCompiledLite && (dest != "general" || anchor != "") || !desktopCompiledLite && (dest != id || anchor != "old-anchor") {
			t.Fatalf("wrong deep-link destination: %s -> %s %s", id, dest, anchor)
		}
		if (settingsPages[id] != nil) == desktopCompiledLite || liteSectionAvailable(id) == desktopCompiledLite {
			t.Fatalf("wrong profile registration for %s: compiled Lite=%v", id, desktopCompiledLite)
		}
	}
	if (a2Leave["whisper"] != nil) == desktopCompiledLite || (a2Enter["team"] != nil) == desktopCompiledLite {
		t.Fatal("wrong profile-only page effect")
	}
	for _, id := range []string{"general", "chat", "agents", "mcp", "providers", "chromeRelay"} {
		if !liteSectionAvailable(id) || settingsPages[id] == nil {
			t.Fatalf("ordinary page hidden: %s", id)
		}
	}
}
