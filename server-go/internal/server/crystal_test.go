package server

import (
	"reflect"
	"testing"

	"github.com/yetone/alma/server-go/internal/liteprofile"
	"github.com/yetone/alma/server-go/internal/router"
)

func TestCrystalChildEnv(t *testing.T) {
	env := []string{"A=1", "ALMA_GO_CRYSTAL_URL=http://stale"}
	t.Setenv("ALMA_LITE", "1")
	if got := crystalChildEnv(env, router.New(""), 23001); !reflect.DeepEqual(got, []string{"A=1"}) {
		t.Fatal("Lite advertised an extractor", got)
	}
	t.Setenv("ALMA_LITE", "0")
	want := []string{"A=1"}
	if !liteprofile.Compiled {
		want = append(want, "ALMA_GO_CRYSTAL_URL=http://127.0.0.1:23001")
	}
	if got := crystalChildEnv(env, router.New(""), 23001); !reflect.DeepEqual(got, want) {
		t.Fatalf("on: %v", got)
	}
	if got := crystalChildEnv(env, router.New("-crystal"), 23001); !reflect.DeepEqual(got, []string{"A=1"}) {
		t.Fatalf("off: %v", got)
	}
}

func TestRefsChildEnv(t *testing.T) {
	env := []string{"A=1", "ALMA_GO_REFS_URL=http://stale"}
	if got := refsChildEnv(env, router.New(""), 23001); !reflect.DeepEqual(got, []string{"A=1", "ALMA_GO_REFS_URL=http://127.0.0.1:23001"}) {
		t.Fatalf("on: %v", got)
	}
	if got := refsChildEnv(env, router.New("-refs"), 23001); !reflect.DeepEqual(got, []string{"A=1"}) {
		t.Fatalf("off: %v", got)
	}
}
