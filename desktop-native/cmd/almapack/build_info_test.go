package main

import (
	"strings"
	"testing"
)

func TestBuildInfoLDFlagsAndMerge(t *testing.T) {
	t.Setenv("MYGO_LDFLAGS", "")
	flags := buildInfoLDFlags(buildInfo{commit: "98947d97-dirty", builtAt: "2026-12-31T15:55:34Z"})
	wantCommit := "-X " + gb1AppPkg + ".buildCommit=98947d97-dirty"
	wantTime := "-X " + gb1AppPkg + ".buildTime=2026-12-31T15:55:34Z"
	if !strings.Contains(flags, wantCommit) || !strings.Contains(flags, wantTime) {
		t.Fatalf("flags = %q", flags)
	}
	if bad := buildInfoLDFlags(buildInfo{commit: "bad hash", builtAt: "bad\"time"}); bad != "" {
		t.Fatalf("expected unsafe values to be dropped, got %q", bad)
	}

	merged := mergeMyGoLDFlags([]string{"MYGO_LDFLAGS=-X foo.bar=1"}, flags)
	if len(merged) != 1 || !strings.HasPrefix(merged[0], "MYGO_LDFLAGS=-X foo.bar=1 "+wantCommit) {
		t.Fatalf("merged = %v", merged)
	}
}
