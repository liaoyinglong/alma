import type { Application } from 'express';
import fs from 'node:fs';
import path from 'node:path';
import { isAgentSideChat } from './agent-side-chat';
import { isBotLaneThread } from './bot-lane';
import { databaseService, type DatabaseService } from './database-sqlite';
import { liteEnabled } from './lite-profile';
import { personalStateDir } from './personal/personalAgent';

// A separate row survives a settings save and never enables Personal or changes its routing.
const bindingKey = 'lite-main-chat';
const almaBot = 'alma'; // server-go/internal/bots.DefaultBotID

function sqlite(db: DatabaseService) {
    const sql = db.getSqlite();
    if (!sql) throw new Error('Database not initialized');
    return sql;
}

function eligible(db: DatabaseService, id: unknown): id is string {
    if (typeof id !== 'string' || !id.trim()) return false;
    const thread = db.getThreadById(id);
    if (!thread || thread.isIncognito || thread.promptAppId || isBotLaneThread(thread) || isAgentSideChat(thread)) return false;
    const m = thread.metadata ?? {};
    if (
        m.isCron ||
        m.personalRun ||
        m.headless ||
        m.isolated ||
        m.teamChannel ||
        m.side ||
        m.leadParentId ||
        m.botRoom ||
        m.botRoutine ||
        m.botChat ||
        m.gtdStatus === 'archived' ||
        (m.botDm && m.botDm.botId !== almaBot)
    )
        return false;
    return !sqlite(db)
        .prepare(
            `SELECT 1 FROM channel_mappings WHERE thread_id = ? AND is_active = 1 AND coalesce(attached, 0) = 0
        UNION ALL SELECT 1 FROM bots WHERE dm_thread_id = ? AND id != ? LIMIT 1`
        )
        .get(id, id, almaBot);
}

function savedId(db: DatabaseService): unknown {
    const row = sqlite(db).prepare('SELECT settings_data FROM app_settings WHERE id = ?').get(bindingKey) as { settings_data: string } | undefined;
    return row && JSON.parse(row.settings_data)?.threadId;
}

function current(db: DatabaseService): string | null {
    const id = savedId(db);
    return eligible(db, id) ? id : null;
}

export function isLiteMainChat(threadId: string, db = databaseService): boolean {
    return liteEnabled() && savedId(db) === threadId && eligible(db, threadId);
}

function legacyMain(db: DatabaseService): string | null {
    // Personal is off in Lite. Read only its saved pointer, without attaching the agent.
    const file = path.join(personalStateDir(process.env.ALMA_USER_DATA_DIR), 'state.json');
    try {
        const id = JSON.parse(fs.readFileSync(file, 'utf8'))?.settings?.threadId;
        if (eligible(db, id)) return id;
    } catch (error) {
        if (!(error instanceof SyntaxError) && (error as NodeJS.ErrnoException).code !== 'ENOENT') throw error;
    }
    const bot = sqlite(db).prepare('SELECT dm_thread_id FROM bots WHERE id = ?').get(almaBot) as { dm_thread_id: string | null } | undefined;
    return eligible(db, bot?.dm_thread_id) ? bot.dm_thread_id : null;
}

function reuseOrCreate(db: DatabaseService): string {
    const previous = current(db) ?? legacyMain(db);
    if (previous) return previous;
    const workspace = db.getOrCreateDefaultWorkspace();
    const rows = sqlite(db).prepare(`SELECT id FROM chat_threads WHERE workspace_id = ? AND title = 'Alma' AND parent_thread_id IS NULL`).all(workspace.id) as {
        id: string;
    }[];
    const candidates = rows.filter(row => eligible(db, row.id));
    return candidates.length === 1 ? candidates[0].id : db.createThread('Alma', undefined, workspace.id).id;
}

export function registerLiteMainChat(app: Application, db = databaseService) {
    if (!liteEnabled()) return;
    app.get('/api/lite/main-chat', (_req, res) => res.json({ threadId: current(db) }));
    app.post('/api/lite/main-chat', (req, res) => {
        const body = req.body;
        if (
            !body ||
            typeof body !== 'object' ||
            Array.isArray(body) ||
            Object.keys(body).some(key => key !== 'threadId') ||
            ('threadId' in body && (typeof body.threadId !== 'string' || !body.threadId.trim()))
        ) {
            return res.status(400).json({ error: 'Invalid main chat request' });
        }
        const sql = sqlite(db);
        const threadId = sql
            .transaction(() => {
                const id = body.threadId ?? reuseOrCreate(db);
                if (!eligible(db, id)) return null;
                const now = new Date().toISOString();
                sql.prepare(
                    `INSERT INTO app_settings (id, settings_data, created_at, updated_at) VALUES (?, ?, ?, ?)
                ON CONFLICT(id) DO UPDATE SET settings_data = excluded.settings_data, updated_at = excluded.updated_at`
                ).run(bindingKey, JSON.stringify({ threadId: id }), now, now);
                return id;
            })
            .immediate();
        if (!threadId) return res.status(404).json({ error: 'Thread not found' });
        return res.json({ threadId });
    });
}
