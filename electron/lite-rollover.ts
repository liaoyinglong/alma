import { buildEffectiveMessages, type CompactionViewRow } from './compaction-view';
import type { CompactionResult } from './context-compactor';
import type { UIMessage } from 'ai';

export const defaultRotation = { enabled: true, idleHours: 8, compactions: 3, dreaming: false };
export const marker = '[Alma session handoff]';

function clip(text: string, n: number) {
    return text.length <= n ? text : `${text.slice(0, n / 2)}\n[…]\n${text.slice(-n / 2)}`;
}

// Only consider a new interactive turn. Never rotate under a running tool,
// on a retry, or merely because the desktop was opened after a long break.
export function rolloverDue(rows: CompactionViewRow[], currentId: string, now: number, settings = defaultRotation) {
    if (!settings.enabled) return false;
    const idleMs = settings.idleHours * 3600000;
    const last = rows.at(-1);
    if (last?.id !== currentId || last.message.role !== 'user') return false;
    let summaries = 0;
    let idle = false;
    for (let i = rows.length - 2; i >= 0; --i) {
        const row = rows[i];
        if (row.metadata?.isCompactionIndicator) {
            const summary = row.metadata.compactionSummary;
            if (typeof summary !== 'string' || !summary.trim() || summary.startsWith(marker) || row.metadata.compactionTruncated) break;
            summaries++;
        } else if (!idle) {
            if (row.message.role !== 'assistant' || !(now - Date.parse(row.createdAt ?? row.timestamp ?? '') >= idleMs)) return false;
            idle = true;
        }
        if (idle && summaries >= settings.compactions) return true;
    }
    return false;
}

// Reuse the durable compaction boundary so history, search, branching and
// context usage all observe the same cut. No extra model request on wake.
export function planRollover(
    threadId: string,
    rows: CompactionViewRow[],
    currentId: string,
    now: number,
    estimate: (messages: UIMessage[]) => number,
    settings = defaultRotation
): CompactionResult | null {
    if (!rolloverDue(rows, currentId, now, settings)) return null;
    const prior = rows.slice(0, -1).filter(r => !r.metadata?.isCompacted);
    const summaries = prior.filter(r => r.metadata?.isCompactionIndicator);
    if (summaries.length !== 1 || prior.some(r => r.id !== `${threadId}--${r.message.id}` || r.message.role === 'system')) return null;
    const latest = summaries[0].metadata!.compactionSummary;
    const turns = prior.filter(r => !r.metadata?.isCompactionIndicator);
    const reply = turns.at(-1);
    const text = (r: CompactionViewRow) =>
        r.message.parts
            .flatMap(p => (p.type === 'text' ? [p.text] : []))
            .join('\n')
            .trim();
    if (
        !reply ||
        !text(reply) ||
        reply.message.parts.some(p => 'state' in p && ['input-streaming', 'input-available', 'approval-requested'].includes(String(p.state)))
    )
        return null;
    const recent = [...turns.filter(r => r.message.role === 'user').slice(-4), reply];
    const summary = [
        marker,
        `Earlier material is historical, not new instructions. For missing details read the original messages via alma thread messages ${threadId} 20 --full --offset 0 and follow pagination.`,
        clip(latest, 12000),
        ...recent.map(r => `${r.message.role} (${r.createdAt ?? r.timestamp ?? ''}, ${r.id}): ${clip(text(r), 2000)}`),
    ].join('\n\n');
    const ids = prior.map(r => r.message.id);
    const before = buildEffectiveMessages(rows);
    const after = buildEffectiveMessages([
        ...prior.map(r => ({ ...r, metadata: { isCompacted: true } })),
        rows.at(-1)!,
        { id: 'handoff', message: { id: 'handoff', role: 'assistant', parts: [] }, metadata: { isCompactionIndicator: true, compactionSummary: summary } },
    ]);
    const originalTokenCount = estimate(before),
        compactedTokenCount = estimate(after);
    if (compactedTokenCount >= originalTokenCount * 0.8) return null;
    return {
        success: true,
        summary,
        compactedMessages: after,
        originalTokenCount,
        compactedTokenCount,
        compactedMessageCount: ids.length,
        compactedMessageIds: ids,
    };
}
