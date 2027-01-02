package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

type sideDiffPageKey struct{ source, page int }

type sideDiffState struct {
	doc             *sideDiffDoc
	reviewScope     reviewScope
	reviewRepo      string
	reviewDoc       *sideDiffDoc
	reviewAnchor    reviewAnchor
	reviewItems     []reviewItem
	records         []sideDiffRecord
	record          int
	recordNext      int
	recordChange    bool
	selectionCached bool
	selectionKey    sideDiffSelection
	selectionValue  sideDiffSelectionData
	ownerThread     string
	selection       sideDiffSelection
	sc              ui.ScrollState
	x               float64
	unified         bool
	wasSingle       bool
	nav             int
	jump            bool
	lastY           float32
	hl              map[sideDiffPageKey][][]ui.Span
	hlDark          bool
	hlGen           int
	built           int // count visible rows, for the virtual-view regression
}

func (a *App) sideDiffOpen(doc *sideDiffDoc) {
	a.tk.qPop.open = false
	a.sideDiff = &sideDiffState{doc: doc, jump: true, ownerThread: a.current, reviewScope: a.reviewScopeFor(a.current)}
	if doc.git {
		s := a.artS()
		if s.threadID == a.current {
			a.sideDiff.reviewRepo = s.gitp.repo
		} else {
			a.sideDiff.reviewScope = reviewScope{}
		}
	}
}

func (a *App) sideDiffClose() { a.sideDiff = nil }

// The inline preview stays compact. Its one action expands precisely the
// same recorded change; nothing is written to disk or applied to Git.
func sideDiffButton(c *ui.Context, p *theme.Palette, key string) bool {
	return artGBtn(c.Key(key), p, artGOutline, 24, 7, false, artIFileDiff, false,
		i18n.T("artifactsUi.compareSideBySide", "Compare"), false).Clicked()
}

// Each side is tokenized separately, by source hunk. Small sources retain
// multiline contexts; giant hunks use a bounded page with a short lookback.
// The viewport never forces highlighting the entire file or all rows.
func (s *sideDiffState) spans(cell sideDiffCell, dark bool, p *theme.Palette) []ui.Span {
	if s.hl == nil || s.hlDark != dark || s.hlGen != x2CodeGen(dark) {
		s.hl, s.hlDark, s.hlGen = map[sideDiffPageKey][][]ui.Span{}, dark, x2CodeGen(dark)
	}
	k := sideDiffPageKey{cell.source, cell.index / sideDiffPage}
	lines := s.doc.sources[cell.source]
	first := max(0, k.page*sideDiffPage-32)
	last := min(len(lines), (k.page+1)*sideDiffPage)
	rows := s.hl[k]
	if rows == nil {
		if len(s.hl) >= 16 {
			clear(s.hl)
		}
		pal := x2CodePal(dark)
		toks := artTokenize(editor.LanguageFor(s.doc.path), strings.Join(lines[first:last], "\n"))
		rows = make([][]ui.Span, last-first)
		for i := range rows {
			if i < len(toks) {
				for _, tok := range toks[i] {
					rows[i] = append(rows[i], ui.Span{Text: tok.text, Color: pal[tok.role], Italic: tok.role == artRComment})
				}
			}
			if len(rows[i]) == 0 {
				rows[i] = []ui.Span{{Text: " ", Color: pal[artRText]}}
			}
		}
		s.hl[k] = rows
	}
	sp := rows[cell.index-first]
	if len(cell.marks) > 0 || cell.markEnd > cell.markStart {
		co := artGRose500.Alpha(.23)
		if cell.kind == artGAdd {
			co = artGEmerald500.Alpha(.25)
		}
		if len(cell.marks) > 0 {
			sp = diffMarkSpans(sp, cell.marks, co)
		} else {
			sp = sideDiffMarkSpans(sp, cell.markStart, cell.markEnd, co)
		}
	}
	if cell.noEOL {
		sp = append(append([]ui.Span(nil), sp...), ui.Span{Text: "  ⏎ no newline", Color: p.MutedForeground, Italic: true})
	}
	return sp
}

// Split syntax runs at rune boundaries, keeping style and highlighting the
// actual changed part only. The original cached spans stay immutable.
func sideDiffMarkSpans(sp []ui.Span, start, end int, bg ui.Color) []ui.Span {
	var out []ui.Span
	pos := 0
	for _, v := range sp {
		n := len(v.Text)
		lo, hi := max(0, start-pos), min(n, end-pos)
		if lo >= hi {
			out = append(out, v)
		} else {
			if lo > 0 {
				x := v
				x.Text = v.Text[:lo]
				out = append(out, x)
			}
			x := v
			x.Text, x.Background = v.Text[lo:hi], bg
			out = append(out, x)
			if hi < n {
				y := v
				y.Text = v.Text[hi:]
				out = append(out, y)
			}
		}
		pos += n
	}
	return out
}

func (a *App) sideDiffOverlay(c *ui.Context, p *theme.Palette) {
	s := a.sideDiff
	if s == nil {
		return
	}
	if s.recordChange {
		s.recordChange = false
		s.selectRecord(s.recordNext)
	}
	a.reviewDiffFrame(s)
	d := s.doc
	ww, wh := c.Size()
	pw, ph := min(float32(1500), max(float32(1), ww-40)), max(float32(1), wh-48)
	if ww < 560 {
		pw = max(1, ww-16)
	}
	if wh < 430 {
		ph = max(1, wh-16)
	}
	narrow := pw < 720
	single := narrow || s.unified
	rows, nav := d.rows, d.changes
	if single {
		rows, nav = d.unified, d.unifiedChanges
	}
	if single != s.wasSingle {
		s.wasSingle, s.jump, s.x = single, true, 0
		s.selection = sideDiffSelection{}
		s.selectionCached = false
	}
	s.nav = min(max(0, s.nav), max(0, len(nav)-1))
	ui.Overlay(c, func() {
		root := ui.Box(c.Key("side-diff-overlay")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Modal()
		if a.review.edit == nil && root.OverlayShortcut(0, ui.KeyEscape) {
			a.sideDiffClose()
			return
		}
		root.Children(func() {
			// Close only explicitly or Escape: avoid losing a comparison
			// from an accidental click outside while reviewing a change.
			ui.Box(c.Key("scrim")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Background(lightScrim(ui.RGBA(0, 0, 0, .42)))
			panel := popShadow(ui.Column(c.Key("side-diff-panel")).Absolute().Left((ww-pw)/2).Top((wh-ph)/2).
				Width(pw).Height(ph).Radius(radiusMd+3).Clip().Background(p.Background).Border(1, p.Border), p)
			panel.Children(func() {
				ui.Row(c.Key("side-diff-title")).FillWidth().Height(42).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, artIFileDiff).Size(17, 17).TextColor(p.MutedForeground).Shrink(0)
					title := d.path
					if title == "" {
						title = "Recorded change (path unavailable)"
					}
					ui.Text(c, title).Font(theme.FontMono).FontWeight(500).FontSize(textSm).MaxLines(1).Ellipsis("…").Tooltip(d.path).
						TextColor(p.Foreground).Grow(1).MinWidth(0).Shrink(1)
					if artGIconBtn(c.Key("close"), p, 27, 27, artGIX, 15, p.Foreground, false, i18n.T("common.close", "Close"), false).Clicked() {
						a.sideDiffClose()
					}
				})
				ui.Row(c.Key("side-diff-meta")).FillWidth().Padding(0, 12, 8, 12).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Text(c, d.scope).FontSize(textXs).TextColor(p.MutedForeground).MaxLines(1).Ellipsis("…").Tooltip(d.scope).
						Grow(1).MinWidth(0).Shrink(1)
					ui.Text(c, "+"+itoa(d.added)).FontSize(textXs).FontWeight(500).TextColor(tone2(p, artGEmerald700, artGEmerald400))
					ui.Text(c, "−"+itoa(d.deleted)).FontSize(textXs).FontWeight(500).TextColor(tone2(p, artGRose600, artGRose400))
				})
				if len(s.records) > 1 {
					ui.Row(c.Key("record-nav")).FillWidth().Height(31).Shrink(0).Padding(0, 12).Gap(7).AlignItems(ui.Center).Children(func() {
						if artGIconBtn(c.Key("record-prev"), p, 26, 26, luChevronLeft, 13, p.Foreground, false, "Previous recorded change", s.record == 0).Clicked() {
							s.recordNext, s.recordChange = s.record-1, true
							c.Services().Invalidate()
						}
						ui.Text(c, fmt.Sprintf("Recorded change %d of %d", s.record+1, len(s.records))).FontSize(textXs).TextColor(p.MutedForeground).Grow(1).MinWidth(0)
						if artGIconBtn(c.Key("record-next"), p, 26, 26, artGIChevronRight, 13, p.Foreground, false, "Next recorded change", s.record+1 >= len(s.records)).Clicked() {
							s.recordNext, s.recordChange = s.record+1, true
							c.Services().Invalidate()
						}
					})
				}
				ui.Row(c.Key("side-diff-tools")).FillWidth().Height(38).Padding(0, 12).Gap(6).AlignItems(ui.Center).Shrink(0).
					Background(p.Muted.Alpha(.35)).BorderWidth(1, 0, 1, 0).BorderColor(p.Border.Alpha(.65)).Children(func() {
					if artGIconBtn(c.Key("prev"), p, 26, 26, artGIArrowUp, 14, p.Foreground, false, "Previous change", s.nav == 0 || len(nav) == 0).Clicked() {
						s.nav, s.jump = max(0, s.nav-1), true
					}
					if artGIconBtn(c.Key("next"), p, 26, 26, artGIArrowDown, 14, p.Foreground, false, "Next change", s.nav+1 >= len(nav)).Clicked() {
						s.nav, s.jump = min(len(nav)-1, s.nav+1), true
					}
					txt := "No text changes"
					if len(nav) > 0 {
						txt = fmt.Sprintf("Change %d of %d", s.nav+1, len(nav))
					}
					ui.Text(c, txt).FontSize(textXs).TextColor(p.MutedForeground).MaxLines(1).Grow(1).MinWidth(0).Shrink(1)
					mode := "Unified"
					if single {
						mode = "Side by side"
					}
					if narrow {
						ui.Text(c, "Unified · narrow").FontSize(textXs).TextColor(p.MutedForeground).Shrink(0)
					} else if artGBtn(c.Key("mode"), p, artGOutline, 26, 8, false, nil, false, mode, false).Clicked() {
						s.unified, s.jump = !s.unified, true
					}
				})
				if d.unavailable != "" || len(rows) == 0 {
					hint := d.unavailable
					if hint == "" {
						hint = "No changes in the supplied snapshot."
					}
					ui.Column(c).FillWidth().Grow(1).AlignItems(ui.Center).Justify(ui.Center).Padding(20).Children(func() {
						ui.Text(c, hint).FontSize(textSm).TextColor(p.MutedForeground).Wrap().TextAlign(ui.Center)
					})
					return
				}
				// The code's width and line number gutters are identical on
				// both sides. Vertical movement belongs to just ONE scroll.
				bothW := pw - 2
				half := (bothW - 1) / 2
				gutter := max(float32(43), float32(len(strconv.Itoa(d.maxLine))+2)*w6DiffAdvance()+7)
				if s.reviewScope.valid() {
					gutter += 18
				}
				ui.Row(c.Key("side-diff-labels")).FillWidth().Height(29).Shrink(0).Background(p.Muted.Alpha(.5)).
					BorderWidth(0, 0, 1, 0).BorderColor(p.Border.Alpha(.7)).Children(func() {
					if single {
						sideDiffPaneTitle(c, p, "Before / After", bothW, false)
					} else {
						sideDiffPaneTitle(c, p, d.before, half, false)
						ui.Box(c.Key("divider")).Width(1).FillHeight().Background(p.Border)
						sideDiffPaneTitle(c, p, d.after, half, true)
					}
				})
				width := half
				numW := gutter
				if single {
					width, numW = bothW, gutter*2
				}
				maxX := max(float64(0), float64(d.maxCols*w6DiffAdvance()+16-(width-numW)))
				s.x = min(max(float64(0), s.x), maxX)
				a.sideDiffBody(c, p, s, rows, nav, single, half, bothW, gutter)
				a.sideDiffSelectionBar(c, p, s, rows)
				if maxX > 0 {
					ui.Row(c.Key("side-diff-horizontal")).FillWidth().Height(29).Shrink(0).Padding(0, 12).Gap(10).AlignItems(ui.Center).Background(p.Muted.Alpha(.3)).
						BorderWidth(1, 0, 0, 0).BorderColor(p.Border.Alpha(.6)).Children(func() {
						horizontalLabel := "Linked horizontal"
						if single {
							horizontalLabel = "Horizontal"
						}
						ui.Text(c, horizontalLabel).FontSize(textXs).TextColor(p.MutedForeground).Shrink(0)
						ui.Box(c).Grow(1).MinWidth(0).Children(func() {
							netSSlider(c, p, "diff-horizontal", "Scroll both code panes horizontally", &s.x, 0, maxX, 1)
						})
					})
				}
				if d.clipped || d.truncated {
					hint := "Very long lines are clipped; the original content is unchanged."
					if d.truncated {
						hint = "Partial display: comparison row limit reached; counts refer to the supplied source."
					}
					ui.Text(c, hint).FontSize(textXs).TextColor(p.MutedForeground).FillWidth().Padding(5, 12).Background(p.Muted.Alpha(.35))
				}
			})
		})
	})
}

func sideDiffPaneTitle(c *ui.Context, p *theme.Palette, label string, w float32, after bool) {
	fg := tone2(p, artGRose600, artGRose400)
	if after {
		fg = tone2(p, artGEmerald700, artGEmerald400)
	}
	ui.Row(c).Width(w).FillHeight().Padding(0, 10).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(fg)
		ui.Text(c, label).FontSize(textXs).FontWeight(500).TextColor(p.Foreground).MaxLines(1).Ellipsis("…")
	})
}

func (a *App) sideDiffBody(c *ui.Context, p *theme.Palette, s *sideDiffState, rows []sideDiffRow, nav []int, single bool, half, bothW, gutter float32) {
	if s.jump {
		y := float32(0)
		if len(nav) > 0 {
			y = max(float32(0), float32(nav[s.nav]-2)*sideDiffRowH)
		}
		if h := s.sc.Bounds(c).H; h > 0 {
			s.sc.Y = min(y, max(float32(0), float32(len(rows))*sideDiffRowH-h))
			s.jump = false
		} else {
			s.sc.Y = y
			c.Services().Invalidate()
		}
		s.lastY = s.sc.Y
	} else if s.sc.Y != s.lastY {
		// Binary search the current change group. Explicit jumps remain
		// selected when the final viewport cannot scroll further.
		idx := sort.Search(len(nav), func(i int) bool { return float32(nav[i])*sideDiffRowH > s.sc.Y+2*sideDiffRowH })
		s.nav = max(0, idx-1)
		s.lastY = s.sc.Y
	}
	sc := ui.Scroll(c.Key("side-diff-scroll")).FillWidth().Grow(1).Shrink(1).MinHeight(0).TrackScroll(&s.sc)
	vp := sc.Bounds()
	h := vp.H
	if h <= 0 {
		h = 800
	}
	lo, hi := sideDiffVisible(len(rows), s.sc.Y, h)
	if c.Accessible() { // keep the accessible viewport bounded too
		lo, hi = sideDiffVisible(len(rows), s.sc.Y, h+sideDiffRowH*20)
	}
	s.built = hi - lo
	sc.Children(func() {
		ui.Box(c.Key("side-diff-body")).FillWidth().Height(float32(len(rows)) * sideDiffRowH).Shrink(0).Children(func() {
			for i := lo; i < hi; i++ {
				r := rows[i]
				lc := c.Key("side-row-" + itoa(i))
				line := ui.Row(lc).Absolute().Top(float32(i) * sideDiffRowH).Left(0).Right(0).Height(sideDiffRowH).AlignItems(ui.Stretch)
				if r.header != "" {
					line.Background(p.Primary.Alpha(.075)).Children(func() {
						ui.Text(lc, r.header).Font(theme.FontMono).FontSize(textXs).LineHeight(1.45).TextColor(p.MutedForeground).
							MaxLines(1).Ellipsis("…").Padding(2, 10).FillWidth()
					})
					continue
				}
				// A shared vertical row means both sides always align,
				// including pure insertions/deletions with an empty peer.
				line.Children(func() {
					if single {
						a.sideDiffUnifiedCell(lc, p, s, r, bothW, gutter, i)
					} else {
						a.sideDiffCell(lc.Key("before"), p, s, r.left, half, gutter, i, true)
						ui.Box(lc.Key("divider")).Width(1).FillHeight().Background(p.Border.Alpha(.75))
						a.sideDiffCell(lc.Key("after"), p, s, r.right, half, gutter, i, false)
					}
				})
			}
		})
	})
}

func sideDiffLook(p *theme.Palette, cell sideDiffCell) (bg, gut, fg ui.Color) {
	if !cell.present {
		return p.Muted.Alpha(.25), p.Muted.Alpha(.3), p.MutedForeground.Alpha(.45)
	}
	switch cell.kind {
	case artGAdd:
		return artGEmerald500.Alpha(.095), artGEmerald500.Alpha(.17), tone2(p, artGEmerald700, artGEmerald400)
	case artGDel:
		return artGRose500.Alpha(.095), artGRose500.Alpha(.17), tone2(p, artGRose600, artGRose400)
	}
	return p.Background, p.Muted.Alpha(.2), p.MutedForeground.Alpha(.8)
}

func (a *App) sideDiffNumber(c *ui.Context, p *theme.Palette, s *sideDiffState, cell sideDiffCell, gutter float32, bg, fg ui.Color, row int, before bool) {
	num := ""
	if cell.present && cell.number > 0 {
		num = strconv.Itoa(cell.number)
	}
	side := "After"
	if before {
		side = "Before"
	}
	review := s.reviewScope.valid() && s.reviewAnchor.Path != "" && s.ownerThread == a.current
	if cell.present && s.selection.contains(row, before) {
		bg = p.Primary.Alpha(.22)
	}
	ui.Row(c).Width(gutter).FillHeight().Shrink(0).Background(bg).AlignItems(ui.Center).Padding(0, 6).Gap(2).Children(func() {
		if review {
			if cell.present && cell.number > 0 {
				anchor := s.reviewAnchor
				anchor.Side = side
				a.reviewMarker(c.Key("review"), p, s.reviewScope, anchor, s.reviewItems, cell.number, func() { a.reviewDiffLine(s, cell, before) })
			} else {
				ui.Box(c).Width(18).Shrink(0).FillHeight()
			}
		}
		var number ui.Element
		if cell.present {
			label := fmt.Sprintf("Select %s line %d", side, cell.number)
			number = ui.ButtonBase(c.Key("select")).Label(label).Tooltip(label + " · Shift-click a range").Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(2)
			if number.Hovered() {
				number.Background(p.Primary.Alpha(.15))
			}
			if number.Clicked() {
				s.selection.pick(row, before, number.ClickModifiers()&ui.Shift != 0)
			}
		} else {
			number = ui.Row(c.Key("select")).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(2)
		}
		number.Children(func() {
			ui.Text(c, num).Font(theme.FontMono).FontSize(textXs).TextColor(fg).TextAlign(ui.End).NoWrap().Grow(1).MinWidth(0).Unselectable()
			sign := " "
			if cell.present && cell.kind == artGAdd {
				sign = "+"
			} else if cell.present && cell.kind == artGDel {
				sign = "−"
			}
			ui.Text(c, sign).Font(theme.FontMono).FontSize(textXs).TextColor(fg).Width(8).TextAlign(ui.Center).Shrink(0).Unselectable()
		})
	})
}

func (a *App) sideDiffCode(c *ui.Context, p *theme.Palette, s *sideDiffState, cell sideDiffCell, w float32) {
	box := ui.Box(c).Width(max(0, w)).FillHeight().Clip().Shrink(0)
	if !cell.present {
		return
	}
	box.Children(func() {
		ui.RichText(c, s.spans(cell, p.Dark, p)...).Font(theme.FontMono).FontSize(textXs).LineHeight(1.45).TextColor(p.Foreground).NoWrap().Selectable().
			Absolute().Left(7 - float32(s.x)).Top(2)
	})
}

func (a *App) sideDiffCell(c *ui.Context, p *theme.Palette, s *sideDiffState, cell sideDiffCell, width, gutter float32, row int, before bool) {
	bg, gut, fg := sideDiffLook(p, cell)
	if cell.present && s.selection.contains(row, before) {
		bg = p.Primary.Alpha(.12).Over(bg)
	}
	ui.Row(c).Width(width).FillHeight().Shrink(0).Background(bg).Clip().Children(func() {
		a.sideDiffNumber(c, p, s, cell, gutter, gut, fg, row, before)
		a.sideDiffCode(c, p, s, cell, width-gutter)
	})
}

func (a *App) sideDiffUnifiedCell(c *ui.Context, p *theme.Palette, s *sideDiffState, r sideDiffRow, width, gutter float32, row int) {
	cell := r.right
	if !cell.present {
		cell = r.left
	}
	bg, gut, fg := sideDiffLook(p, cell)
	if r.left.present && s.selection.contains(row, true) || r.right.present && s.selection.contains(row, false) {
		bg = p.Primary.Alpha(.12).Over(bg)
	}
	ui.Row(c).Width(width).FillHeight().Shrink(0).Background(bg).Clip().Children(func() {
		a.sideDiffNumber(c.Key("old"), p, s, r.left, gutter, gut, fg, row, true)
		a.sideDiffNumber(c.Key("new"), p, s, r.right, gutter, gut, fg, row, false)
		a.sideDiffCode(c, p, s, cell, width-2*gutter)
	})
}
