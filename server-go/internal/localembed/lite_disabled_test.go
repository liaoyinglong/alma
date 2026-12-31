package localembed

import (
	"context"
	"testing"
)

func TestDisabledRunnerDoesNotLoad(t *testing.T) {
	r := &Runner{Disabled: true, CacheDir: t.TempDir()}
	if r.Runs("") || r.Loaded("") || r.Ready() {
		t.Fatal("disabled model available")
	}
	r.Warm("")
	if _, err := r.Embed(context.Background(), "", "ordinary user message"); err == nil || err.Error() != "local embeddings unavailable in Lite" {
		t.Fatalf("wrong disabled result: %v", err)
	}
}
