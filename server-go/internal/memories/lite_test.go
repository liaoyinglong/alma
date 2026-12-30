package memories

import (
	"context"
	"testing"
)

// Lite must skip even when the host has no DB, MCP connection, or model.
// No message is incorrectly recorded as extracted.
func TestLiteSkipsAutomaticMemory(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	s := &Service{}
	r, err := s.retrieve(context.Background(), retrieveRequest{}, nil)
	if err != nil || len(r.used) != 0 {
		t.Fatalf("retrieval: %+v %v", r, err)
	}
	patch, err := s.AfterTurn(context.Background(), TurnMemory{})
	if err != nil || patch != nil {
		t.Fatalf("extraction: %+v %v", patch, err)
	}
}
