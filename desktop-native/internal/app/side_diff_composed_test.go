package app

import "testing"

func TestSideDiffComposesSameFileWithoutRetargetingReview(t *testing.T) {
	cs := []hdcChange{
		{old: "one", new: "two", at: diffAt{line: 14}},
		{old: "two", new: "three", at: diffAt{line: 14}},
		{old: "older", new: "newer", at: diffAt{line: 50}},
	}
	doc := sideDiffComposed(sideDiffChanges("src/sample.ts", cs))
	if doc == nil || doc.added != 2 || doc.deleted != 2 || doc.git {
		t.Fatalf("historical net changes: %+v", doc)
	}
	found14, found50, gap := false, false, false
	for _, r := range doc.rows {
		gap = gap || r.header != ""
		if r.left.text == "two" || r.right.text == "two" {
			t.Fatal("intermediate edit leaked")
		}
		found14 = found14 || r.right.number == 14 && r.right.text == "three"
		found50 = found50 || r.right.number == 50 && r.right.text == "newer"
	}
	if !found14 || !found50 || !gap {
		t.Fatalf("lost file lines or gap: %+v", doc.rows)
	}
	cs[0].at = diffAt{}
	if sideDiffComposed(sideDiffChanges("src/sample.ts", cs)) != nil {
		t.Fatal("unplaced excerpt must not be merged")
	}
}
