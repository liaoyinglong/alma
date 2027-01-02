package app

import "strings"

// Project upstream's composed change onto the split viewer, without
// pretending a historical excerpt is the current Git working tree.
// No source reads. If locations don't fit, retain individual records.
func sideDiffComposed(rs []sideDiffRecord) *sideDiffDoc {
	if len(rs) == 0 || len(rs) > 1024 {
		return nil
	}
	cs := make([]hdcChange, len(rs))
	size, lines := 0, 0
	for i, r := range rs {
		if !r.recorded || r.path != rs[0].path {
			return nil
		}
		size += len(r.old) + len(r.next) + len(r.at.near) + len(r.at.patch)
		lines += strings.Count(r.old, "\n") + strings.Count(r.next, "\n") + strings.Count(r.at.near, "\n") + strings.Count(r.at.patch, "\n")
		if size > sideDiffMaxBytes || lines > 2*sideDiffMaxRows {
			return nil
		}
		cs[i] = hdcChange{old: r.old, new: r.next, at: r.at}
	}
	f, ok := diffCompose(cs)
	if !ok {
		return nil
	}
	doc := sideDiffNew(rs[0].path, "Recorded edits · historical file lines", "Before", "After")
	rows := f.rows(true)
	// All omitted lines are unchanged. Their count changes neither the
	// before/after offset nor the edit totals.
	delta := 0
	for i := 0; i < len(rows); {
		if rows[i].op == '@' {
			doc.header("⋯", false)
			i++
			continue
		}
		first := rows[i]
		oldN, newN := first.num-delta, first.num
		if first.op == '-' {
			oldN, newN = first.num, first.num+delta
		}
		j := i
		var lines []artGLine
		for j < len(rows) && rows[j].op != '@' {
			k := artGCtx
			switch rows[j].op {
			case '-':
				k = artGDel
				doc.deleted++
				delta--
			case '+':
				k = artGAdd
				doc.added++
				delta++
			}
			lines = append(lines, artGLine{k, rows[j].text})
			j++
		}
		doc.appendHunk(lines, oldN, newN, nil)
		i = j
	}
	return doc
}
