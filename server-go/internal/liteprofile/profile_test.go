//go:build !alma_lite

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
	for _, name := range []string{"web-search"} {
		if !BundledSkillAllowed(name, "bundled") {
			t.Fatalf("core skill lost: %s", name)
		}
	}
	t.Setenv("ALMA_LITE", "0")
	if Enabled() || !BundledSkillAllowed("memory-management", "bundled") {
		t.Fatal("upstream comparison unavailable")
	}
}

func TestCollaborationPath(t *testing.T) {
	for _, tc := range []struct {
		path string
		lite bool
	}{
		{"/api/team", true}, {"/api/Team/status", true}, {"/api/people/a/avatar/", true}, {"/ws/team", true},
		{"/api/teamwork", false}, {"/api/mobile-relay/status", false}, {"/ws/threads", false},
		{"/api/mcp-servers", false}, {"/api/threads/x", false}, {"/api/acp/session", false},
	} {
		t.Setenv("ALMA_LITE", "1")
		if got := CollaborationPath(tc.path); got != tc.lite {
			t.Errorf("lite %s = %v", tc.path, got)
		}
		t.Setenv("ALMA_LITE", "0")
		if CollaborationPath(tc.path) {
			t.Errorf("full %s blocked", tc.path)
		}
	}
}

func TestLitePackagingFeature(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("ALMA_LITE", mode)
		for _, path := range []string{"/api/local-embeddings/models", "/api/presentations/preview", "/__alma_go/local-embeddings"} {
			if PackagingFeaturePath(path) != Enabled() {
				t.Fatalf("%s wrong gate on %s", mode, path)
			}
		}
		for _, path := range []string{"/api/threads", "/api/attachments", "/api/files", "/api/presentations-other", "/ws/screen"} {
			if PackagingFeaturePath(path) {
				t.Fatalf("shared route %s", path)
			}
		}
		if DisabledBuiltin("PresentationRender") != Enabled() || DisabledBuiltin("Read") {
			t.Fatal("wrong builtin gate")
		}
	}
}
