package app

// Lite uses one compare viewer at every file-change surface. Full mode is
// the explicit upstream comparator; its original in-place previews remain.
import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

func sideDiffLite() bool { return desktopLiteEnabled() }

type sideDiffRecord struct {
	path, scope, old, next string
	start                  int
	cached                 *artDiffResult
	at                     diffAt
	recorded               bool
}

func sideDiffChanges(path string, changes []hdcChange) []sideDiffRecord {
	rs := make([]sideDiffRecord, len(changes))
	for i, ch := range changes {
		rs[i] = sideDiffRecord{path: path, scope: "Recorded excerpt · relative line numbers", old: ch.old, next: ch.new, start: 1, at: ch.at, recorded: true}
	}
	return rs
}
func (r sideDiffRecord) doc() *sideDiffDoc {
	if doc := sideDiffComposed([]sideDiffRecord{r}); doc != nil {
		return doc
	}
	return sideDiffSnapshot(r.path, r.scope, r.old, r.next, r.start, r.cached)
}
func (a *App) sideDiffOpenRecords(rs []sideDiffRecord) {
	if len(rs) == 0 {
		return
	}
	r := rs[0]
	if len(rs) > 1 {
		if doc := sideDiffComposed(rs); doc != nil {
			a.sideDiffOpen(doc)
			return
		}
	}
	a.sideDiffOpen(r.doc())
	a.sideDiff.records = append([]sideDiffRecord(nil), rs...)
}
func (s *sideDiffState) selectRecord(i int) {
	if i < 0 || i >= len(s.records) || i == s.record {
		return
	}
	r := s.records[i]
	doc := r.doc()
	s.doc, s.record = doc, i
	s.sc = ui.ScrollState{}
	s.x, s.nav, s.jump, s.lastY = 0, 0, true, 0
	s.hl = nil
	s.selection = sideDiffSelection{}
	s.selectionCached = false
}

// Per mounted summary only: compare the actual tool text once, never build
// a retained line/highlight tree or compute a large diff just by scrolling.
type sideDiffStatsKey struct{}
type sideDiffStats struct {
	old, next string
	add, del  int
	ok, large bool
}

func sideDiffStatsFor(e ui.Element, old, next string) *sideDiffStats {
	s := ui.Local(e, sideDiffStatsKey{}, func() sideDiffStats { return sideDiffStats{} })
	if s.ok && s.old == old && s.next == next {
		return s
	}
	s.old, s.next, s.ok = old, next, true
	s.large = len(old)+len(next) > sideDiffMaxBytes || strings.Count(old, "\n")+strings.Count(next, "\n") > sideDiffMaxRows*2
	s.add, s.del = 0, 0
	if !s.large {
		d := artDiffLines(old, next)
		s.add, s.del = d.added, d.removed
	}
	return s
}

// The entire row is the action, not a collapsed code block. Its path and
// exact available counts remain useful in the narrow activity rail.
func (a *App) sideDiffSummary(c *ui.Context, p *theme.Palette, key, path, scope, old, next string, start int) {
	a.sideDiffSummaryRecord(c, p, key, sideDiffRecord{path: path, scope: scope, old: old, next: next, start: start})
}
func (a *App) sideDiffSummaryRecord(c *ui.Context, p *theme.Palette, key string, r sideDiffRecord) {
	path, old, next := r.path, r.old, r.next
	name := path
	if name == "" {
		name = "Recorded change"
	}
	b := ui.ButtonBase(c.Key("compare-summary-"+key)).FillWidth().MinWidth(0).Height(32).Padding(0, 8).Gap(6).
		Radius(radiusMd).Border(1, p.Border.Alpha(.6)).AlignItems(ui.Center).Justify(ui.Start).
		Label("Compare " + name).Tooltip("Open comparison: " + name)
	if b.Hovered() {
		b.Background(rowHover(p))
	}
	st := sideDiffStatsFor(b, old, next)
	if b.Clicked() {
		a.sideDiffOpenRecords([]sideDiffRecord{r})
	}
	b.Children(func() {
		ui.Icon(c, artIFileDiff).Size(14, 14).TextColor(p.MutedForeground).Shrink(0)
		ui.Text(c, name).Font(theme.FontMono).FontSize(textXs).TextColor(p.Foreground).MaxLines(1).Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
		if st.large {
			ui.Text(c, "Large snapshot").FontSize(textXs).TextColor(p.MutedForeground).Shrink(0)
		} else {
			sideDiffStatsText(c, p, st.add, st.del)
		}
		ui.Icon(c, msgIcArrowUpRight).Size(12, 12).TextColor(p.MutedForeground).Shrink(0)
	})
}
func sideDiffStatsText(c *ui.Context, p *theme.Palette, add, del int) {
	ui.Row(c).Gap(5).Shrink(0).Children(func() {
		ui.Text(c, fmt.Sprintf("+%d", add)).FontSize(textXs).TextColor(tone2(p, artGEmerald700, artGEmerald400))
		ui.Text(c, fmt.Sprintf("−%d", del)).FontSize(textXs).TextColor(tone2(p, artGRose600, artGRose400))
	})
}

// Compose only on click. Unplaced or inconsistent excerpts stay independently navigable.
func (a *App) sideDiffSummaryRecords(c *ui.Context, p *theme.Palette, key, path string, add, del int, rs []sideDiffRecord) {
	b := ui.ButtonBase(c.Key("compare-records-"+key)).FillWidth().MinWidth(0).Height(32).Padding(0, 8).Gap(6).
		Radius(radiusMd).Border(1, p.Border.Alpha(.6)).AlignItems(ui.Center).Justify(ui.Start).Label("Compare " + path).Tooltip("Open recorded changes: " + path)
	if b.Hovered() {
		b.Background(rowHover(p))
	}
	if b.Clicked() {
		a.sideDiffOpenRecords(rs)
	}
	b.Children(func() {
		ui.Icon(c, artIFileDiff).Size(14, 14).TextColor(p.MutedForeground).Shrink(0)
		ui.Text(c, path).Font(theme.FontMono).FontSize(textXs).TextColor(p.Foreground).MaxLines(1).Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
		if add < 0 || del < 0 {
			ui.Text(c, fmt.Sprintf("%d edits", len(rs))).FontSize(textXs).TextColor(p.MutedForeground).Shrink(0)
		} else {
			sideDiffStatsText(c, p, add, del)
		}
		ui.Icon(c, msgIcArrowUpRight).Size(12, 12).TextColor(p.MutedForeground).Shrink(0)
	})
}
