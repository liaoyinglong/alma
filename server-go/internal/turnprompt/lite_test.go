package turnprompt

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestLitePromptReduction(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string
		Facts Facts
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if !strings.HasPrefix(c.Name, "lite-") {
			continue
		}
		f := c.Facts
		f.Lite = false
		full := Assemble(&f)
		f.Lite = true
		light := Assemble(&f)
		t.Run(c.Name, func(t *testing.T) {
			if light.FileMemoryContext != "" {
				t.Fatal("memory or companion context still injected")
			}
			for _, b := range light.Once {
				if !strings.HasPrefix(b, "<thread_identity>") {
					t.Fatal(b)
				}
			}
			for _, marker := range []string{"PERSONALITY EVOLUTION", "EMOTION SYSTEM", "SETUP NEEDED", "FILE-BASED MEMORY", "PEOPLE PROFILE FORMAT", "alma memory search", "LIVE CODING MUSIC", "CHRISTMAS EASTER EGG"} {
				if strings.Contains(light.SystemPrompt+light.DynamicContext, marker) {
					t.Errorf("still injected: %s", marker)
				}
			}
			if !strings.Contains(light.SystemPrompt, f.Persona.SecurityContext) || !strings.Contains(light.DynamicContext, "[Now:") {
				t.Fatal("lost security or date context")
			}
			if !f.ACP && !f.PlainChat && !strings.Contains(light.SystemPrompt, "<notification_protocol>") {
				t.Fatal("lost notification protocol")
			}
			size := func(p Prompt) int { return len(utf16.Encode([]rune(p.SystemPrompt + p.DynamicContext))) }
			t.Logf("base system + dynamic: %d -> %d UTF-16 code units", size(full), size(light))
			if size(light) >= size(full) {
				t.Fatal("Lite did not reduce prompt")
			}
		})
	}
}
