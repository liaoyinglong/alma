package app

import (
	"strings"
)

// The split viewer is a projection of Alma's recorded edits or the exact
// Git patch. It never re-reads the current file to manufacture a "before".
const (
	sideDiffMaxRows  = 120_000
	sideDiffMaxBytes = 24 << 20
	sideDiffPage     = 256
	sideDiffRowH     = float32(20)
)

type sideDiffCell struct {
	present            bool
	number             int // zero means the source did not supply a line number
	kind               artGLineKind
	text               string
	source             int // source side/hunk, index into that side's lines
	index              int
	noEOL              bool
	markStart, markEnd int
}

type sideDiffRow struct {
	left, right sideDiffCell
	header      string
}

type sideDiffDoc struct {
	path, scope, before, after string
	rows, unified              []sideDiffRow
	changes, unifiedChanges    []int
	sources                    [][]string
	added, deleted             int
	maxCols                    float32
	maxLine                    int
	clipped, truncated         bool
	unavailable                string
}

func sideDiffNew(path, scope, before, after string) *sideDiffDoc {
	return &sideDiffDoc{path: path, scope: scope, before: before, after: after}
}

// addSource stores safe, bounded display strings once. Original data and
// inline previews remain untouched, including files with control characters.
func (d *sideDiffDoc) addSource(lines []string) int {
	idx := len(d.sources)
	safe := make([]string, len(lines))
	for i, l := range lines {
		d.clipped = d.clipped || len(l) > artGLineMax
		safe[i] = artGClipLine(l)
		d.clipped = d.clipped || len(safe[i]) > artGLineMax
		d.maxCols = max(d.maxCols, artGCells(artExpandTabs(safe[i])))
	}
	d.sources = append(d.sources, safe)
	return idx
}

func (d *sideDiffDoc) cell(source, index, number int, kind artGLineKind, noEOL bool) sideDiffCell {
	d.maxLine = max(d.maxLine, number)
	text := d.sources[source][index]
	if noEOL {
		d.maxCols = max(d.maxCols, artGCells(artExpandTabs(text))+16)
	}
	return sideDiffCell{present: true, number: number, kind: kind, text: text, source: source, index: index, noEOL: noEOL}
}

func (d *sideDiffDoc) push(paired, unified sideDiffRow, both bool) {
	if len(d.rows) >= sideDiffMaxRows || len(d.unified) >= sideDiffMaxRows {
		d.truncated = true
		return
	}
	if both {
		d.rows = append(d.rows, paired)
	}
	d.unified = append(d.unified, unified)
}

func (d *sideDiffDoc) header(text string, change bool) {
	if len(d.rows) >= sideDiffMaxRows || len(d.unified) >= sideDiffMaxRows {
		d.truncated = true
		return
	}
	if change {
		d.changes = append(d.changes, len(d.rows))
		d.unifiedChanges = append(d.unifiedChanges, len(d.unified))
	}
	r := sideDiffRow{header: text}
	d.push(r, r, true)
}

// appendHunk converts the unified edit script into two display sequences.
// Each contiguous edit run is paired, in source order, to max(D,A) rows.
// Missing sides remain absent, not blank lines or invented numbers. In
// unified mode removals precede additions, as in the original patch.
func (d *sideDiffDoc) appendHunk(lines []artGLine, oldN, newN int, noEOL map[int]bool) {
	if d.truncated {
		return
	}
	// A single huge hunk must not allocate unbounded display strings.
	// Record the authoritative full counts before projecting its prefix.
	if len(lines) > sideDiffMaxRows {
		lines = lines[:sideDiffMaxRows]
		d.truncated = true
	}
	var before, after []string
	for _, l := range lines {
		if l.kind != artGAdd {
			before = append(before, l.text)
		}
		if l.kind != artGDel {
			after = append(after, l.text)
		}
	}
	oi, ni := 0, 0
	os, ns := d.addSource(before), d.addSource(after)
	var dels, adds []sideDiffCell
	flush := func() {
		if len(dels)+len(adds) == 0 {
			return
		}
		if len(d.rows) < sideDiffMaxRows && len(d.unified) < sideDiffMaxRows {
			d.changes = append(d.changes, len(d.rows))
			d.unifiedChanges = append(d.unifiedChanges, len(d.unified))
		}
		for i := 0; i < min(len(dels), len(adds)); i++ {
			a, b := artExpandTabs(dels[i].text), artExpandTabs(adds[i].text)
			dels[i].markStart, dels[i].markEnd, adds[i].markStart, adds[i].markEnd = sideDiffChangedRange(a, b)
		}
		for j := 0; j < max(len(dels), len(adds)) && len(d.rows) < sideDiffMaxRows; j++ {
			r := sideDiffRow{}
			if j < len(dels) {
				r.left = dels[j]
			}
			if j < len(adds) {
				r.right = adds[j]
			}
			d.rows = append(d.rows, r)
		}
		for _, cell := range dels {
			if len(d.unified) >= sideDiffMaxRows {
				d.truncated = true
				break
			}
			d.unified = append(d.unified, sideDiffRow{left: cell})
		}
		for _, cell := range adds {
			if len(d.unified) >= sideDiffMaxRows {
				d.truncated = true
				break
			}
			d.unified = append(d.unified, sideDiffRow{right: cell})
		}
		dels, adds = dels[:0], adds[:0]
	}
	for li, l := range lines {
		if len(d.rows) >= sideDiffMaxRows || len(d.unified) >= sideDiffMaxRows {
			d.truncated = true
			break
		}
		switch l.kind {
		case artGDel:
			dels = append(dels, d.cell(os, oi, oldN, artGDel, noEOL[li]))
			oi++
			if oldN > 0 {
				oldN++
			}
		case artGAdd:
			adds = append(adds, d.cell(ns, ni, newN, artGAdd, noEOL[li]))
			ni++
			if newN > 0 {
				newN++
			}
		default:
			flush()
			r := sideDiffRow{left: d.cell(os, oi, oldN, artGCtx, noEOL[li]), right: d.cell(ns, ni, newN, artGCtx, noEOL[li])}
			d.push(r, r, true)
			oi++
			ni++
			if oldN > 0 {
				oldN++
			}
			if newN > 0 {
				newN++
			}
		}
	}
	flush()
}

func sideDiffEOL(s string) string {
	n := strings.Count(s, "\n")
	crlf := strings.Count(s, "\r\n")
	switch {
	case n == 0:
		return ""
	case crlf == n:
		return "CRLF"
	case crlf == 0:
		return "LF"
	default:
		return "mixed"
	}
}

func sideDiffCacheMatches(d *artDiffResult, old, next string) bool {
	a, b := artDiffSplit(old), artDiffSplit(next)
	i, j := 0, 0
	for _, l := range d.lines {
		if l.kind != artGAdd {
			if i >= len(a) || a[i] != l.text {
				return false
			}
			i++
		}
		if l.kind != artGDel {
			if j >= len(b) || b[j] != l.text {
				return false
			}
			j++
		}
	}
	return i == len(a) && j == len(b)
}

func sideDiffSnapshot(path, scope, old, next string, start int, cached *artDiffResult) *sideDiffDoc {
	d := sideDiffNew(path, scope, "Before", "After")
	if len(old)+len(next) > sideDiffMaxBytes || strings.Count(old, "\n")+strings.Count(next, "\n") > sideDiffMaxRows*2 {
		d.unavailable = "Recorded snapshot is too large to compare safely. The original change is not modified."
		return d
	}
	// Inline previews can reuse a cached tool-call ID while the actual
	// recorded edit is still growing. Validate the source before reuse.
	if cached == nil || !sideDiffCacheMatches(cached, old, next) {
		diff := artDiffLines(old, next)
		cached = &diff
	}
	d.added, d.deleted = cached.added, cached.removed
	lines := make([]artGLine, len(cached.lines))
	lastOld, lastNew := -1, -1
	for i, l := range cached.lines {
		lines[i] = artGLine{l.kind, l.text}
		if l.kind != artGAdd {
			lastOld = i
		}
		if l.kind != artGDel {
			lastNew = i
		}
	}
	// A normalized line diff alone cannot show a final-newline or CRLF/LF
	// change, so say it explicitly instead of reporting "no changes".
	oldNo := old != "" && !strings.HasSuffix(old, "\n")
	newNo := next != "" && !strings.HasSuffix(next, "\n")
	if old != "" && next != "" {
		if oldNo != newNo {
			b, a := "present", "present"
			if oldNo {
				b = "absent"
			}
			if newNo {
				a = "absent"
			}
			d.header("Final newline: "+b+" → "+a, true)
		}
		if b, a := sideDiffEOL(old), sideDiffEOL(next); b != "" && a != "" && b != a {
			d.header("Line endings: "+b+" → "+a, true)
		}
	}
	// Terminal newline markers are assigned independently below, because
	// the same context row could have a newline on just one side.
	d.appendHunk(lines, max(1, start), max(1, start), nil)
	if oldNo || newNo {
		oldLast, newLast := len(artDiffSplit(old))-1, len(artDiffSplit(next))-1
		for _, rs := range [][]sideDiffRow{d.rows, d.unified} {
			for i := len(rs) - 1; i >= 0; i-- {
				if oldNo && lastOld >= 0 && rs[i].left.present && rs[i].left.index == oldLast {
					rs[i].left.noEOL = true
					d.maxCols = max(d.maxCols, artGCells(artExpandTabs(rs[i].left.text))+16)
				}
				if newNo && lastNew >= 0 && rs[i].right.present && rs[i].right.index == newLast {
					rs[i].right.noEOL = true
					d.maxCols = max(d.maxCols, artGCells(artExpandTabs(rs[i].right.text))+16)
				}
			}
		}
	}
	return d
}

func sideDiffGit(path, scope, before, after string, f *artGDiffFile) *sideDiffDoc {
	d := sideDiffNew(path, scope, "Before · "+before, "After · "+after)
	d.added, d.deleted = f.add, f.del
	for i, h := range f.chunks {
		if d.truncated {
			break
		}
		o, n := dqHunkStart(h.header)
		head := artGClipLine(h.header)
		if i > 0 {
			head = "⋯  " + head
		}
		d.header(head, false)
		d.appendHunk(h.lines, o, n, h.noNewline)
	}
	return d
}

func sideDiffVisible(n int, top, height float32) (lo, hi int) {
	lo = min(n, max(0, int(top/sideDiffRowH)-12))
	hi = min(n, max(lo, int((top+height)/sideDiffRowH)+13))
	return
}

// sideDiffChangedRange is a bounded, Unicode-safe intraline emphasis. It
// marks the middle between the longest common prefix and suffix, not the
// unchanged prefix/suffix; unrelated lines remain a whole replacement.
func sideDiffChangedRange(a, b string) (as, ae, bs, be int) {
	x, y := []rune(a), []rune(b)
	p := 0
	for p < min(len(x), len(y)) && x[p] == y[p] {
		p++
	}
	q := 0
	for q < min(len(x)-p, len(y)-p) && x[len(x)-q-1] == y[len(y)-q-1] {
		q++
	}
	return len(string(x[:p])), len(string(x[:len(x)-q])), len(string(y[:p])), len(string(y[:len(y)-q]))
}
