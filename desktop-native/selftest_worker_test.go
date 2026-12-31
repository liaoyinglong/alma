package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSelfTestServerWorkersByProfile(t *testing.T) {
	for _, lite := range []bool{true, false} {
		name := "full"
		expected := selfTestWorkerBundles
		if lite {
			name = "lite"
			expected = selfTestLiteWorkerBundles
		}
		t.Run(name, func(t *testing.T) {
			bundle := t.TempDir()
			lib := filepath.Join(bundle, "lib")
			if err := os.Mkdir(lib, 0700); err != nil {
				t.Fatal(err)
			}
			for _, n := range expected {
				if err := os.WriteFile(filepath.Join(lib, n), []byte("export {};"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var checked []string
			check := func(p string) error { checked = append(checked, filepath.Base(p)); return nil }
			got, err := checkSelfTestServerWorkers(bundle, lite, check)
			if err != nil || !slices.Equal(got, expected) || !slices.Equal(checked, expected) {
				t.Fatalf("want %v, got %v checked %v error %v", expected, got, checked, err)
			}
			// Every required worker is necessary; every omitted worker must stay absent.
			for _, n := range expected {
				path := filepath.Join(lib, n)
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if _, err := checkSelfTestServerWorkers(bundle, lite, check); err == nil || !strings.Contains(err.Error(), n) {
					t.Fatalf("accepted absent worker %s: %v", n, err)
				}
				if err := os.WriteFile(path, []byte("export {};"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if lite {
				for _, n := range selfTestWorkerBundles {
					if slices.Contains(expected, n) {
						continue
					}
					path := filepath.Join(lib, n)
					if err := os.WriteFile(path, []byte("export {};"), 0600); err != nil {
						t.Fatal(err)
					}
					if _, err := checkSelfTestServerWorkers(bundle, lite, check); err == nil || !strings.Contains(err.Error(), n) {
						t.Fatalf("accepted stale worker %s: %v", n, err)
					}
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}
