//go:build !alma_lite

package liteprofile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiteHistoricalBoardFingerprints(t *testing.T) {
	// #23's recorded board fingerprint before upstream 567b9253. The sync
	// modifies its body, but both old and new Alma copies remain recognizable.
	const prior = "abefe7d7ffbbf38e1c90d7c35ea18128b06f8a165460f369b8add06cf07c8b54"
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "electron", "skills", "bundled", "board", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	current := LegacySkillDigest(string(body))
	if current == prior {
		t.Fatal("fixture must exercise two distinct versions")
	}
	t.Setenv("ALMA_LITE", "1")
	if !LegacyBundledSkillCopy("board", prior) || !LegacyBundledSkillCopy("board", current) {
		t.Fatal("old or current upstream copy lost")
	}
	if LegacyBundledSkillCopy("board", LegacySkillDigest(string(body)+"\ncustom edit")) || LegacyBundledSkillCopy("voice", prior) {
		t.Fatal("custom or different skill misclassified")
	}
	t.Setenv("ALMA_LITE", "0")
	if LegacyBundledSkillCopy("board", prior) || LegacyBundledSkillCopy("board", current) {
		t.Fatal("Full profile must not hide the copy")
	}
}
