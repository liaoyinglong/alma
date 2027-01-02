package app

import (
	"strings"
	"unicode"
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
	newAnchor          int // new-side location for a removed line or old context
	source             int // source side/hunk, index into that side's lines
	index              int
	noEOL              bool
	markStart, markEnd int
	marks              []diffMark
}

type sideDiffRow struct {
	left, right sideDiffCell
	header      string
}

type sideDiffDoc struct {
	path, scope, before, after string
	rows, unified              []sideDiffRow
	changes, unifiedChanges    []int
	sources, rawSources        [][]string
	git                        bool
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
	d.rawSources = append(d.rawSources, lines)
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
// Each contiguous edit run is aligned in source order, with extra peers
// kept absent when a nearby line is a more plausible replacement.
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
		for _, pair := range sideDiffPairs(dels, adds) {
			if len(d.rows) >= sideDiffMaxRows {
				d.truncated = true
				break
			}
			r := sideDiffRow{}
			if pair.old >= 0 && pair.new >= 0 {
				a, b := artExpandTabs(dels[pair.old].text), artExpandTabs(adds[pair.new].text)
				dels[pair.old].markStart, dels[pair.old].markEnd, adds[pair.new].markStart, adds[pair.new].markEnd = sideDiffChangedRange(a, b)
				// Compare individual words within an already-paired line.
				// Avoid the token-level LCS for bulk/giant replacements.
				if len(lines) <= diffPairMost {
					left, right := w6DiffLine{text: a}, w6DiffLine{text: b}
					diffMarkPair(&left, &right)
					dels[pair.old].marks, adds[pair.new].marks = left.mark, right.mark
				}
			}
			if pair.old >= 0 {
				r.left = dels[pair.old]
			}
			if pair.new >= 0 {
				r.right = adds[pair.new]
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
			cell := d.cell(os, oi, oldN, artGDel, noEOL[li])
			cell.newAnchor = newN
			dels = append(dels, cell)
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
			r.left.newAnchor = newN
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
	d.git = true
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

// The line-level Myers script is authoritative. This optional second pass
// aligns *within* an existing replacement run: similar statements across
// inserted lines stay together, as in a split editor. It never changes
// the original patch order/counts. Bounded dynamic programming applies
// only to small runs; a generated/unrelated large block remains positional.
const sideDiffAlignCells = 4096

type sideDiffPair struct{ old, new int } // -1 denotes a missing peer
type sideDiffShape struct {
	text   []rune
	tokens map[string]int
	n      int
}

func sideDiffShapeOf(s string) sideDiffShape {
	s = strings.TrimSpace(s)
	v := sideDiffShape{text: []rune(s), tokens: map[string]int{}}
	for _, token := range strings.FieldsFunc(s, func(r rune) bool { return !(unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_') }) {
		v.tokens[token]++
		v.n++
	}
	return v
}
func sideDiffSimilarity(a, b sideDiffShape) float32 {
	p, q := 0, 0
	for p < min(len(a.text), len(b.text)) && a.text[p] == b.text[p] {
		p++
	}
	for q < min(len(a.text)-p, len(b.text)-p) && a.text[len(a.text)-q-1] == b.text[len(b.text)-q-1] {
		q++
	}
	if len(a.text) == 0 && len(b.text) == 0 {
		return 1
	}
	edge := float32(p+q) / float32(max(1, max(len(a.text), len(b.text))))
	common := 0
	for k, n := range a.tokens {
		common += min(n, b.tokens[k])
	}
	word := float32(common) / float32(max(1, max(a.n, b.n)))
	return max(edge, word*.82)
}
func sideDiffPairs(before, after []sideDiffCell) []sideDiffPair {
	n, m := len(before), len(after)
	if n == 0 || m == 0 || n > sideDiffAlignCells/max(1, m) || n+m > 512 {
		out := make([]sideDiffPair, 0, max(n, m))
		for i := 0; i < max(n, m); i++ {
			p := sideDiffPair{-1, -1}
			if i < n {
				p.old = i
			}
			if i < m {
				p.new = i
			}
			out = append(out, p)
		}
		return out
	}
	left, right := make([]sideDiffShape, n), make([]sideDiffShape, m)
	for i, c := range before {
		left[i] = sideDiffShapeOf(c.text)
	}
	for i, c := range after {
		right[i] = sideDiffShapeOf(c.text)
	}
	stride := m + 1
	cost := make([]float32, (n+1)*(m+1))
	step := make([]byte, n*m)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			// A low positive baseline pairs otherwise unrelated individual
			// replacements, but lets strong similarities win over gaps.
			pair := 1 + 6*sideDiffSimilarity(left[i], right[j]) + cost[(i+1)*stride+j+1]
			del, add := cost[(i+1)*stride+j], cost[i*stride+j+1]
			at := i*stride + j
			switch {
			case pair >= del && pair >= add:
				cost[at] = pair
				step[i*m+j] = 'p'
			case del >= add:
				cost[at] = del
				step[i*m+j] = 'd'
			default:
				cost[at] = add
				step[i*m+j] = 'a'
			}
		}
	}
	out := make([]sideDiffPair, 0, max(n, m))
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i == n:
			out = append(out, sideDiffPair{-1, j})
			j++
		case j == m:
			out = append(out, sideDiffPair{i, -1})
			i++
		default:
			switch step[i*m+j] {
			case 'p':
				out = append(out, sideDiffPair{i, j})
				i++
				j++
			case 'd':
				out = append(out, sideDiffPair{i, -1})
				i++
			default:
				out = append(out, sideDiffPair{-1, j})
				j++
			}
		}
	}
	return out
}
