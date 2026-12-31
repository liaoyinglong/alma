import { createHash } from 'node:crypto';
import type { Application } from 'express';
import { databaseService, type DatabaseService } from './database-sqlite';
import { isLiteMainChat } from './lite-main-chat';
import { defaultRotation, marker } from './lite-rollover';
import { readMemory, saveMemory, organizeMemory } from './lite-chat-memory';
import { buildEffectiveMessages, type CompactionViewRow } from './compaction-view';
import type { CompactionResult } from './context-compactor';
import { liteEnabled } from './lite-profile';

type Rows = ReturnType<DatabaseService['getActivePathMessages']>;
type Settings = typeof defaultRotation;
type Host = {
    lock(id: string): Promise<{ release(): void }>;
    busy(id: string): boolean;
    estimate(messages: CompactionResult['compactedMessages']): number;
    persist(id: string, result: CompactionResult, rows: Rows): Promise<void>;
};
const key = (id: string) => `lite-main-settings:${id}`;
function valid(s: Settings) {
    return (
        s &&
        typeof s.enabled === 'boolean' &&
        typeof s.dreaming === 'boolean' &&
        [s.compactions, s.idleHours].every(n => Number.isSafeInteger(n) && n >= 1 && n <= 10000)
    );
}
export function liteSettings(id: string, db = databaseService): Settings {
    const row = db.getSqlite()!.prepare('SELECT settings_data FROM app_settings WHERE id=?').get(key(id)) as { settings_data: string } | undefined;
    const value = row && JSON.parse(row.settings_data);
    return valid(value) ? value : defaultRotation;
}

// Use the active branch's persistent dividers as the history. No second counter
// that could drift when a user switches branches or restores a backup.
function snapshot(id: string, rows: Rows, db: DatabaseService) {
    const memory = readMemory(id);
    const settings = liteSettings(id, db);
    const history: { at: string; summary: string }[] = [];
    const digest = createHash('sha256').update(JSON.stringify([id, memory, settings]));
    let compactions = 0;
    let latest = '';
    const prompts: string[] = [];
    let reply = '';
    for (const r of rows) {
        const m: CompactionViewRow['metadata'] = r.metadata;
        digest.update(JSON.stringify([r.id, m?.isCompacted, m?.compactedPartsBefore, m?.compactionSummary]));
        if (m?.isCompactionIndicator) {
            const summary = String(m.compactionSummary || '');
            if (summary.startsWith(marker)) {
                history.push({ at: r.createdAt, summary: summary.slice(marker.length).trim() });
                compactions = 0;
            } else if (summary.trim() && !m.compactionTruncated) compactions++;
            else compactions = 0;
            if (!m.isCompacted) latest = summary.replace(marker, '').trim().slice(0, 12000);
        } else if (!m?.isCompacted) {
            const text = r.message.parts
                .flatMap(p => (p.type === 'text' ? [p.text] : []))
                .join('\n')
                .trim();
            digest.update(text);
            if (!text) continue;
            if (r.message.role === 'user') prompts.push(`user: ${text.slice(0, 2000)}`);
            if (r.message.role === 'assistant') reply = `assistant: ${text.slice(0, 2000)}`;
        }
    }
    const preview = [latest, ...prompts.slice(-4), reply].filter(Boolean).join('\n\n');
    return { threadId: id, session: history.length + 1, compactions, history: history.reverse(), memory, settings, preview, revision: digest.digest('hex') };
}

function manual(id: string, rows: Rows, draft: string, host: Host): CompactionResult | null {
    const active = rows.filter(r => !r.metadata?.isCompacted);
    if (!active.some(r => !r.metadata?.isCompactionIndicator) || active.some(r => r.id !== `${id}--${r.message.id}` || r.message.role === 'system'))
        return null;
    const summary = `${marker}\n${draft.trim()}`;
    const indicator: CompactionViewRow = {
        id: 'handoff',
        message: { id: 'handoff', role: 'assistant', parts: [] },
        metadata: { isCompactionIndicator: true, compactionSummary: summary },
    };
    const compactedMessages = buildEffectiveMessages([indicator]);
    return {
        success: true,
        summary,
        compactedMessages,
        compactedMessageCount: active.length,
        compactedMessageIds: active.map(r => r.message.id),
        originalTokenCount: host.estimate(buildEffectiveMessages(rows)),
        compactedTokenCount: host.estimate(compactedMessages),
    };
}

export function registerLiteManagement(app: Application, host: Host, db = databaseService) {
    if (!liteEnabled()) return;
    app.get('/api/lite/main-chat/manage', (req, res) => {
        const id = req.query.threadId;
        if (typeof id !== 'string' || !isLiteMainChat(id, db)) return res.sendStatus(404);
        return res.json(snapshot(id, db.getActivePathMessages(id), db));
    });
    app.post('/api/lite/main-chat/manage', async (req, res, next) => {
        const { threadId: id, action, revision, settings, summary, memory } = req.body ?? {};
        if (typeof id !== 'string' || !isLiteMainChat(id, db)) return res.sendStatus(404);
        try {
            const lock = await host.lock(id);
            try {
                if (!isLiteMainChat(id, db) || host.busy(id)) return res.sendStatus(409);
                const rows = db.getActivePathMessages(id);
                if (snapshot(id, rows, db).revision !== revision) return res.sendStatus(409);
                switch (action) {
                    case 'settings': {
                        if (!valid(settings)) return res.sendStatus(400);
                        const { enabled, dreaming, idleHours, compactions } = settings;
                        const now = new Date().toISOString();
                        db.getSqlite()!
                            .prepare(
                                `INSERT INTO app_settings(id,settings_data,created_at,updated_at) VALUES (?,?,?,?)
                            ON CONFLICT(id) DO UPDATE SET settings_data=excluded.settings_data,updated_at=excluded.updated_at`
                            )
                            .run(key(id), JSON.stringify({ enabled, dreaming, idleHours, compactions }), now, now);
                        break;
                    }
                    case 'dream':
                        organizeMemory(id, rows);
                        break;
                    case 'memory':
                        if (typeof memory !== 'string' || memory.length > 64000) return res.sendStatus(400);
                        saveMemory(id, memory);
                        break;
                    case 'rotate': {
                        if (typeof summary !== 'string' || !summary.trim() || summary.length > 24000) return res.sendStatus(400);
                        const result = manual(id, rows, summary, host);
                        if (!result) return res.sendStatus(409);
                        await host.persist(id, result, rows);
                        break;
                    }
                    default:
                        return res.sendStatus(400);
                }
                return res.json(snapshot(id, db.getActivePathMessages(id), db));
            } finally {
                lock.release();
            }
        } catch (err) {
            if (err instanceof Error && err.message === 'Potentially sensitive chat memory') return res.sendStatus(422);
            next(err);
        }
    });
}
