package clientidentity

import (
	"path/filepath"
	"testing"
)

func TestSharedIdentity(t *testing.T) {
	Activate(true)
	defer Activate(false)
	if DisplayName() != "D-Alma" || OSID() != "com.liaoyinglong.dalma" || URLScheme() != "d-alma" || filepath.Base(LocalDir()) != "d-alma" {
		t.Fatal("client identity not isolated")
	}
	for _, raw := range []string{"d-alma://thread/t1", "alma://thread/t1"} {
		if ProtocolLink(raw) != "alma://thread/t1" {
			t.Fatal(raw)
		}
	}
	Activate(false)
	if DisplayName() != "Alma" || URLScheme() != "alma" || LocalDir() != "" || ProtocolLink("d-alma://thread/t1") != "d-alma://thread/t1" {
		t.Fatal("upstream comparator mutated")
	}
}
