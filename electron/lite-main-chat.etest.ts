import express from 'express';
import { registerLiteManagement } from './lite-manage';
import { buildEffectiveMessages, planCompactionMarks } from './compaction-view';
import { memoryPrompt } from './lite-chat-memory';
import fs from 'node:fs';
import type { Server } from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { DatabaseService } from './database-sqlite';
import { isLiteMainChat, registerLiteMainChat } from './lite-main-chat';

vi.mock('./memory-sleep-service', () => ({ memorySleepService: { start: vi.fn() } }));

let dir: string;
let db: DatabaseService;
let server: Server;
let url: string;

beforeEach(async () => {
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lite-main-chat-'));
    vi.stubEnv('ALMA_DATA_DIR', dir);
    vi.stubEnv('ALMA_USER_DATA_DIR', dir);
    vi.stubEnv('ALMA_LITE', '1');
    db = new DatabaseService();
    await db.initialize();
    const app = express();
    app.use(express.json());
    registerLiteMainChat(app, db);
    registerLiteManagement(
        app,
        {
            lock: async () => ({ release: () => {} }),
            busy: () => false,
            estimate: ms => JSON.stringify(ms).length,
            persist: async (id, result, rows) => {
                const marks = planCompactionMarks(id, result, rows);
                db.writeTransaction(() => {
                    for (const key of marks.compacted) db.updateMessageMetadata(key, { isCompacted: true });
                    db.addMessage(
                        id,
                        { id: 'handoff', role: 'assistant', parts: [{ type: 'text', text: 'divider' }] },
                        { appendToActivePath: true, metadata: { isCompactionIndicator: true, compactionSummary: result.summary } }
                    );
                });
            },
        },
        db
    );
    server = app.listen(0, '127.0.0.1');
    await new Promise(resolve => server.once('listening', resolve));
    const addr = server.address();
    if (!addr || typeof addr === 'string') throw new Error('No test port');
    url = `http://127.0.0.1:${addr.port}/api/lite/main-chat`;
});

afterEach(async () => {
    await new Promise(resolve => server.close(resolve));
    db.close();
    vi.unstubAllEnvs();
    fs.rmSync(dir, { recursive: true, force: true });
});

async function request(body?: unknown, status = 200) {
    const res = await fetch(
        url,
        body === undefined
            ? {}
            : {
                  method: 'POST',
                  headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify(body),
              }
    );
    expect(res.status).toBe(status);
    return res.json();
}

it('only POST creates, serializes first use, and persists across reopening the database', async () => {
    expect(await request()).toEqual({ threadId: null });
    expect(db.getThreadListItems()).toHaveLength(0);
    const [a, b] = await Promise.all([request({}), request({})]);
    expect(a).toEqual(b);
    expect(db.getThreadListItems()).toHaveLength(1);
    expect(db.getThreadById(a.threadId)?.workspaceId).toBe(db.getOrCreateDefaultWorkspace().id);
    db.saveSettings('{"general":{}}');
    db.close();
    await db.initialize();
    expect(await request()).toEqual(a);
    expect(isLiteMainChat(a.threadId, db)).toBe(true);
    db.deleteThread(a.threadId);
    expect(isLiteMainChat(a.threadId, db)).toBe(false);
    expect(await request()).toEqual({ threadId: null });
    expect(await request({})).not.toEqual(a);
});

it('prefers the saved Personal main, then the built-in DM, and preserves explicit overrides', async () => {
    const main = db.createThread('Renamed');
    const dm = db.createThread('Alma', undefined, db.getOrCreateDefaultWorkspace().id);
    db.updateThread(dm.id, { metadata: { botDm: { botId: 'alma', slug: 'alma' } } });
    db.addMessage(dm.id, { id: 'report', role: 'assistant', parts: [{ type: 'text', text: 'Daily report' }] });
    const sql = db.getSqlite()!;
    sql.prepare(`INSERT INTO bots (id,slug,name,soul_path,dm_thread_id,created_at,updated_at) VALUES ('alma','alma','Alma','',?,'','')`).run(dm.id);
    db.createThread('Alma', undefined, dm.workspaceId!);
    fs.mkdirSync(path.join(dir, 'personal'), { recursive: true });
    const file = path.join(dir, 'personal/state.json');
    const state = JSON.stringify({ settings: { threadId: main.id } });
    fs.writeFileSync(file, state);
    const history = () => [db.getThreadById(dm.id), sql.prepare('SELECT * FROM chat_messages WHERE thread_id = ?').all(dm.id)];
    const before = history();
    expect(await request()).toEqual({ threadId: null });
    expect(isLiteMainChat(main.id, db)).toBe(false);
    expect(await request({})).toEqual({ threadId: main.id });
    db.deleteThread(main.id);
    expect(await request({})).toEqual({ threadId: dm.id });
    const other = db.createThread('Explicit');
    expect(await request({ threadId: other.id })).toEqual({ threadId: other.id });
    expect(await request({})).toEqual({ threadId: other.id });
    expect(isLiteMainChat(dm.id, db)).toBe(false);
    expect(history()).toEqual(before);
    expect(fs.readFileSync(file, 'utf8')).toBe(state);
});

it('reuses only a unique eligible Alma in the default workspace', async () => {
    const ws = db.getOrCreateDefaultWorkspace();
    const other = db.createWorkspace({ name: 'Other', path: path.join(dir, 'other') });
    db.createThread('Alma', undefined, other.id);
    db.createThread('Alma notes', undefined, ws.id);
    const target = db.createThread('Alma', undefined, ws.id);
    for (const metadata of [{ isCron: true }, { personalRun: true }, { botDm: { botId: 'other' } }, { sideChat: {} }, { gtdStatus: 'archived' }]) {
        const hidden = db.createThread('Alma', undefined, ws.id);
        db.updateThread(hidden.id, { metadata });
        await request({ threadId: hidden.id }, 404);
    }
    expect(await request({})).toEqual({ threadId: target.id });
    for (const body of [{ threadId: null }, { threadId: ' ' }, { threadId: 2 }, { threadID: 'typo' }, []]) await request(body, 400);
    await request({ threadId: 'missing' }, 404);
    expect(await request()).toEqual({ threadId: target.id });
});

it('edits settings and memory, rejects stale writes and rotates without losing historical rows', async () => {
    const { threadId } = await request({});
    db.addMessage(threadId, { id: 'q', role: 'user', parts: [{ type: 'text', text: '我喜欢简短回答' }] }, { appendToActivePath: true });
    db.addMessage(threadId, { id: 'a', role: 'assistant', parts: [{ type: 'text', text: 'OK' }] }, { appendToActivePath: true });
    const get = async () => (await fetch(`${url}/manage?threadId=${threadId}`)).json();
    const post = async (action: string, revision: string, data = {}, code = 200) => {
        const res = await fetch(`${url}/manage`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ threadId, action, revision, ...data }),
        });
        expect(res.status).toBe(code);
        return code === 200 ? res.json() : null;
    };
    const first = await get();
    expect(first.preview).toContain('简短回答');
    const settings = { ...first.settings, dreaming: true, idleHours: 2 };
    const changed = await post('settings', first.revision, { settings });
    expect(changed.settings).toEqual(settings);
    await post('rotate', first.revision, { summary: 'stale' }, 409);
    const organized = await post('dream', changed.revision);
    expect(memoryPrompt(threadId)).toContain('简短回答');
    const cleared = await post('memory', organized.revision, { memory: '' });
    expect(memoryPrompt(threadId)).toBe('');
    const result = await post('rotate', cleared.revision, { summary: 'carry this forward' });
    expect(result.session).toBe(2);
    expect(result.history[0].summary).toBe('carry this forward');
    const rows = db.getActivePathMessages(threadId);
    expect(rows).toHaveLength(3);
    expect(buildEffectiveMessages(rows).map(m => m.id)).toEqual(['handoff']);
    expect((await get()).revision).toBe(result.revision);
});

it('creates a fresh chat instead of guessing between duplicate names', async () => {
    const ws = db.getOrCreateDefaultWorkspace();
    const ids = [db.createThread('Alma', undefined, ws.id).id, db.createThread('Alma', undefined, ws.id).id];
    const { threadId } = await request({});
    expect(ids).not.toContain(threadId);
    expect(db.getThreadListItems()).toHaveLength(3);
    expect(await request({})).toEqual({ threadId });
});
