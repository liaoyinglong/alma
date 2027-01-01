package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Explicit line-range selection works across virtualized/replaced rows.
// A single gutter click selects that side and Shift-click extends it.
// The saved original strings, not clipped highlighted text, are copied.
type sideDiffSelection struct {
	active, before bool
	anchor, end    int
}

func (s *sideDiffSelection) pick(row int, before, extend bool) {
	if !s.active || s.before != before || !extend {
		*s = sideDiffSelection{active: true, before: before, anchor: row, end: row}
		return
	}
	s.end = row
}
func (s sideDiffSelection) contains(row int, before bool) bool {
	return s.active && s.before == before && row >= min(s.anchor, s.end) && row <= max(s.anchor, s.end)
}

type sideDiffSelectionData struct {
	text, quote              string
	n, start, end            int
	diff, contiguous, actual bool
}

func (d *sideDiffDoc) selected(rows []sideDiffRow, sel sideDiffSelection) sideDiffSelectionData {
	out := sideDiffSelectionData{contiguous: true, actual: d.git}
	if !sel.active {
		return out
	}
	var text, quote []string
	lastSource := -1
	for i := max(0, min(sel.anchor, sel.end)); i <= min(len(rows)-1, max(sel.anchor, sel.end)); i++ {
		r := rows[i]
		cell := r.right
		if sel.before {
			cell = r.left
		}
		if !cell.present {
			continue
		}
		if lastSource >= 0 && lastSource != cell.source {
			out.contiguous = false
			text = append(text, "⋯ (lines not supplied in patch)")
			quote = append(quote, "⋯ (lines not supplied in patch)")
		}
		lastSource = cell.source
		raw := d.rawSources[cell.source][cell.index]
		text = append(text, raw)
		sign := " "
		if cell.kind == artGDel {
			sign = "-"
			out.diff = true
		}
		if cell.kind == artGAdd {
			sign = "+"
		}
		quote = append(quote, sign+raw)
		n := cell.number
		// A before-side Git line is quoted at its real corresponding
		// new-side anchor, not a pretend current file line.
		if sel.before && d.git {
			n = cell.newAnchor
		}
		if n <= 0 {
			out.actual = false
		}
		if out.n == 0 {
			out.start = n
		}
		out.end = max(out.end, n)
		out.n++
	}
	out.text = strings.Join(text, "\n")
	if out.diff {
		out.quote = strings.Join(quote, "\n")
	} else {
		out.quote = out.text
	}
	out.actual = out.actual && out.contiguous && out.n > 0 && out.start > 0 && out.end >= out.start
	return out
}
func (a *App) sideDiffSelectionBar(c *ui.Context, p *theme.Palette, s *sideDiffState, rows []sideDiffRow) {
	if !s.selectionCached || s.selectionKey != s.selection {
		s.selectionValue = s.doc.selected(rows, s.selection)
		s.selectionKey, s.selectionCached = s.selection, true
	}
	selected := s.selectionValue
	ui.Row(c.Key("diff-selection")).FillWidth().Height(32).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
		Background(p.Muted.Alpha(.35)).BorderWidth(1, 0, 0, 0).BorderColor(p.Border.Alpha(.65)).Children(func() {
		label := "Click a line number · Shift-click to select a range"
		if selected.n > 0 {
			side := "After"
			if s.selection.before {
				side = "Before"
			}
			label = fmt.Sprintf("%s · %d selected", side, selected.n)
		}
		ui.Text(c, label).FontSize(textXs).TextColor(p.MutedForeground).MaxLines(1).Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
		if selected.n == 0 {
			return
		}
		if artGBtn(c.Key("copy"), p, artGOutline, 26, 8, false, nil, false, "Copy selection", false).Clicked() {
			c.WriteClipboard(selected.text)
		}
		if s.reviewScope.valid() && s.ownerThread == a.current && selected.contiguous &&
			artGBtn(c.Key("review"), p, artGOutline, 26, 8, false, nil, false, "Review", false).Clicked() {
			anchor := reviewDiffSelection(s, rows, s.selection.anchor, s.selection.end, s.selection.before)
			if anchor.valid() {
				a.reviewOpen(s.reviewScope, anchor)
			} else {
				a.showToast("Select a contiguous supplied line range")
			}
		}
		composer := s.ownerThread == a.current && (a.current != "" || a.hdQuoteDraft() != nil)
		if composer && selected.actual && artGBtn(c.Key("quote"), p, artGGhost, 26, 8, false, nil, false, "Quote selection", false).Clicked() {
			q := &tkQuote{filePath: s.doc.path, content: selected.quote, start: selected.start, end: selected.end, diff: selected.diff}
			a.sideDiffClose()
			c.ClearTextSelection()
			a.tkSetQuote(q)
		}
		if composer && artGBtn(c.Key("reference"), p, artGGhost, 26, 8, false, nil, false, "Reference", false).Clicked() {
			// An excerpt may have only relative line numbers and a Git
			// selection spanning hunks isn't a contiguous file range.
			// Include exact content and source context, never fabricate
			// a current-file path/range reference.
			side := "After"
			if s.selection.before {
				side = "Before"
			}
			text := s.doc.path + " · " + s.doc.scope + " · " + side + "\n" + selected.text
			a.sideDiffClose()
			c.ClearTextSelection()
			a.msgScratchText(text, a.current)
		}
	})
}
