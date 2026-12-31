import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { expect, test } from 'vitest';
import { blankChatIds, blankChatSQL } from './blank-chat';

type FixtureDB = {
    exec(sql: string): void;
    prepare(sql: string): { run(...params: unknown[]): unknown; all(...params: unknown[]): unknown[]; get(...params: unknown[]): unknown };
    close(): void;
};
const { DatabaseSync } = createRequire(import.meta.url)('node:sqlite') as { DatabaseSync: new (path: string) => FixtureDB };

// Use exactly the Go route's actual SQLite fixture schema (including all
// persisted message versions), and assert the two runtime predicates agree.
const goTest = readFileSync(new URL('../server-go/internal/threadshttp/threadshttp_test.go', import.meta.url), 'utf8');
const schema = goTest.match(/const schema = `([\s\S]*?)`/)![1];
test('Go and Node use the same opt-in eligibility query', () => {
    const go = readFileSync(new URL('../server-go/internal/threadshttp/blank_chat.go', import.meta.url), 'utf8');
    expect(blankChatSQL).toBe(go.match(/const blankChatSQL = `([\s\S]*?)`/)![1]);
});
test('SQLite proves every persisted message absent, not merely an empty path or title', () => {
    const db = new DatabaseSync(':memory:');
    db.exec(schema);
    const add = (id: string, meta = '{}', title = 'New Chat') => db.prepare('INSERT INTO chat_threads (id,title,metadata,created_at,updated_at) VALUES (?,?,?,?,?)').run(id,title,meta,'a','a');
    try {
        add('blank');
        add('read', '{"activePath":[],"_activePathRebuilt":true,"savedTails":{},"chronology":{"firstUserMessageAt":null,"lastUserMessageAt":null,"coverage":"active-path"}}');
        add('old','{"activePath":[]}');
        add('broken','{"chronology":"non-json"}');
        add('invalid','not-json');
        add('archive','{"gtdStatus":"archived"}');
        add('custom','{"workspacePrompt":"keep"}');
        add('renamed','{}','A new name');
        for (const id of ['pin','busy','changed','linked','parent','child']) add(id);
        db.exec(`UPDATE chat_threads SET sidebar_pin_slot=1 WHERE id='pin';
        UPDATE chat_threads SET is_generating=1 WHERE id='busy';
        UPDATE chat_threads SET updated_at='b' WHERE id='changed';
        UPDATE chat_threads SET parent_thread_id='parent' WHERE id='child';
        INSERT INTO channel_mappings (id,thread_id) VALUES ('c','linked');
        INSERT INTO chat_messages (id,thread_id,message,timestamp,created_at,updated_at) VALUES ('m','old','{}','a','a','a');`);
        expect([...blankChatIds(db)].sort()).toEqual(['blank','read']);
        expect([...blankChatIds(db,'blank')]).toEqual(['blank']);
        expect([...blankChatIds(db,'old')]).toEqual([]);
        db.exec("INSERT INTO chat_messages (id,thread_id,message,timestamp,created_at,updated_at) VALUES ('m2','blank','{}','a','a','a')");
        expect(blankChatIds(db,'blank').size).toBe(0);
        expect(db.prepare('SELECT COUNT(*) AS n FROM chat_threads').get()).toEqual({n:14});
    } finally { db.close(); }
});
