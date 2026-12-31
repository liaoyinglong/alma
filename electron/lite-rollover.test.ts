import { expect, it } from 'vitest';
import { buildEffectiveMessages, planCompactionMarks, type CompactionViewRow } from './compaction-view';
import { planRollover, rolloverDue } from './lite-rollover';

const now = Date.parse('2026-12-31T12:00:00Z');
function row(id: string, role: 'assistant' | 'user', text: string, metadata = {}): CompactionViewRow {
    return { id: `t--${id}`, createdAt: '2026-12-31T04:00:00Z', metadata, message: { id, role, parts: [{ type: 'text', text }] } };
}
function history() {
    return [1, 2, 3]
        .map(i => row(`s${i}`, 'assistant', 'divider', { isCompactionIndicator: true, isCompacted: i < 3, compactionSummary: `summary ${i}` }))
        .concat([
            row('old', 'assistant', 'large output'.repeat(5000)),
            ...[1, 2, 3, 4, 5].map(i => row(`u${i}`, 'user', `question ${i}`)),
            row('answer', 'assistant', 'latest answer'),
            row('new', 'user', 'continue'),
        ]);
}
const estimate = (messages: unknown) => JSON.stringify(messages).length;
it('keeps the new prompt intact, marks only prior active rows and supports history replay', () => {
    const rows = history();
    rows.at(-1)!.message.parts.push({ type: 'file', mediaType: 'image/png', url: 'file:///image.png' });
    const snapshot = structuredClone(rows);
    const plan = planRollover('t', rows, 't--new', now, estimate)!;
    expect(rows).toEqual(snapshot);
    expect(plan.summary).toContain('summary 3');
    expect(plan.summary).toContain('latest answer');
    expect(plan.summary).not.toContain('question 1');
    expect(plan.summary).toContain('question 2');
    const marks = planCompactionMarks('t', plan, rows);
    expect(marks.compacted).toEqual(rows.slice(2, -1).map(r => r.id));
    for (const r of rows) if (marks.compacted.includes(r.id)) r.metadata!.isCompacted = true;
    rows.push(row('marker', 'assistant', 'divider', { isCompactionIndicator: true, compactionSummary: plan.summary }));
    const effective = buildEffectiveMessages(rows);
    expect(effective.map(m => m.id)).toEqual(['marker', 'new']);
    expect(effective[1].parts.at(-1)).toEqual(snapshot.at(-1)!.message.parts.at(-1));
    rows.push(row('a', 'assistant', 'response'), row('next', 'user', 'hello'));
    expect(rolloverDue(rows, 't--next', now)).toBe(false);
});
it('skips hot sessions, insufficient summaries, stale paths, empty replies and low savings', () => {
    const rows = history();
    expect(rolloverDue(rows, 't--new', now - 1)).toBe(false);
    expect(rolloverDue(rows.slice(1), 't--new', now)).toBe(false);
    expect(rolloverDue(rows, 't--other', now)).toBe(false);
    expect(planRollover('t', rows, 't--new', now, () => 100)).toBeNull();
    rows.at(-2)!.message.parts = [];
    expect(planRollover('t', rows, 't--new', now, estimate)).toBeNull();
});
