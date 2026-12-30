//go:build alma_lite

package liteprofile

import "testing"

func TestCompiledLiteCannotRestoreRemovedModules(t *testing.T) {
	t.Setenv("ALMA_LITE", "0")
	if !Enabled() || !BrowserPath("/api/chrome-relay/status") || !VoicePath("/api/voice") || !ChannelPath("/api/telegram") || !CollaborationPath("/api/people") {
		t.Fatal("physical Lite gates were reopened")
	}
	if BrowserPath("/api/iab/open") || ChannelPath("/api/threads") || CollaborationPath("/api/mobile-relay/status") || HerdrPath("/api/herdr/info") {
		t.Fatal("shared user functions must not be gated")
	}
}
