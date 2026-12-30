package liteprofile

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// The original (read-only) body fingerprints are generated from the same
// excluded-skills.json list. Packaged Lite no longer contains those bodies.
var (
	//go:embed legacy-bundled-skill-sha256.json
	legacyJSON []byte
	legacySHA  = func() map[string][]string {
		out := map[string][]string{}
		if err := json.Unmarshal(legacyJSON, &out); err != nil {
			panic(err)
		}
		return out
	}()
	legacyAlwaysLine = regexp.MustCompile(`(?m)^always-inject:[^\n]*\n?`)
)

// LegacySkillDigest matches the old migration's duplicate-body comparison
// (normalizing line endings and the always-inject line). It is used only
// to hide an unchanged legacy copy in Alma's personal directory, never to
// delete or modify any file or infer ownership of an external user skill.
func LegacySkillDigest(body string) string {
	normalized := strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if m := legacyAlwaysLine.FindStringIndex(normalized); m != nil {
		normalized = strings.TrimSpace(normalized[:m[0]] + normalized[m[1]:])
	}
	hash := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(hash[:])
}

func LegacyBundledSkillCopy(name, digest string) bool {
	want := legacySHA[strings.ToLower(strings.TrimSpace(name))]
	return Enabled() && digest != "" && slices.Contains(want, digest)
}

func SkillOptional(name, source string) bool {
	return source == "bundled" && optional[strings.ToLower(strings.TrimSpace(name))]
}
