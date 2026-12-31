package app

import "testing"

func TestAboutBuildMetaAndCopy(t *testing.T) {
	oldC, oldT, oldV := buildCommit, buildTime, aboutVersion
	defer func() { buildCommit, buildTime, aboutVersion = oldC, oldT, oldV }()
	aboutVersion = func() string { return "0.4.3227" }

	buildCommit, buildTime = "", ""
	if got := aboutBuildMeta(); got != "" {
		t.Fatalf("unstamped meta = %q", got)
	}
	if got := aboutVersionCopy(); got != "0.4.3227" {
		t.Fatalf("unstamped copy = %q", got)
	}

	buildCommit, buildTime = "98947d97", "2026-12-31T15:55:34Z"
	if got := aboutBuildMeta(); got != "98947d97 · 2026-12-31T15:55:34Z" {
		t.Fatalf("meta = %q", got)
	}
	if got := aboutVersionCopy(); got != "0.4.3227 (98947d97 · 2026-12-31T15:55:34Z)" {
		t.Fatalf("copy = %q", got)
	}
}
