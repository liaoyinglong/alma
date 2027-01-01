package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
)

func reviewDiffSnapshot(d *sideDiffDoc) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s|", d.scope, d.before, d.after)
	// Include original positions and source blocks; paired vs unified is
	// merely a rendering projection and must not alter the anchor ID.
	for _, r := range d.rows {
		if r.header != "" {
			fmt.Fprintf(h, "H:%q;", r.header)
			continue
		}
		fmt.Fprintf(h, "%t:%d,%t:%d;", r.left.present, r.left.number, r.right.present, r.right.number)
	}
	for _, source := range d.rawSources {
		for _, line := range source {
			fmt.Fprintf(h, "%d:%s", len(line), line)
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (a *App) reviewDiffFrame(s *sideDiffState) {
	if !s.reviewScope.valid() || s.ownerThread != a.current {
		s.reviewItems = nil
		return
	}
	if s.reviewDoc != s.doc {
		s.reviewDoc = s.doc
		p := s.doc.path
		if s.doc.git && s.reviewRepo != "" && !c1ArtIsAbs(p) {
			p = path.Join(s.reviewRepo, p)
		}
		s.reviewAnchor = reviewAnchor{
			Path: reviewPath(s.reviewScope, p), Snapshot: reviewDiffSnapshot(s.doc),
			Source: s.doc.scope, Relative: !s.doc.git && s.doc.scope != "Recorded file snapshots" && s.doc.scope != "Recorded new file",
		}
		a.reviewObserve(s.reviewScope, s.reviewAnchor)
	}
	s.reviewItems = a.reviewItems(s.reviewScope)
}

func reviewDiffSelection(s *sideDiffState, rows []sideDiffRow, first, last int, before bool) reviewAnchor {
	anchor := s.reviewAnchor
	anchor.Side = "After"
	if before {
		anchor.Side = "Before"
	}
	var raw []string
	source := -1
	for i := max(0, min(first, last)); i <= min(len(rows)-1, max(first, last)); i++ {
		r := rows[i]
		cell := r.right
		if before {
			cell = r.left
		}
		if !cell.present {
			continue
		}
		// Don't pretend disjoint hunks or an unknown tool-relative location
		// are one contiguous range, and never use the new-side quote anchor.
		if cell.number <= 0 || source >= 0 && (source != cell.source || cell.number != anchor.End+1) {
			return reviewAnchor{}
		}
		if source < 0 {
			anchor.Start = cell.number
			source = cell.source
		}
		anchor.End = cell.number
		raw = append(raw, s.doc.rawSources[cell.source][cell.index])
	}
	anchor.Excerpt, anchor.ExcerptClipped = reviewClip(strings.Join(raw, "\n"))
	return anchor
}

func (a *App) reviewDiffLine(s *sideDiffState, cell sideDiffCell, before bool) {
	anchor := s.reviewAnchor
	anchor.Side = "After"
	if before {
		anchor.Side = "Before"
	}
	anchor.Start, anchor.End = cell.number, cell.number
	anchor.Excerpt, anchor.ExcerptClipped = reviewClip(s.doc.rawSources[cell.source][cell.index])
	a.reviewOpen(s.reviewScope, anchor)
}
