import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { CompactionViewRow } from './compaction-view';
import { memoryPrompt, organizeMemory, readMemory, saveMemory } from './lite-chat-memory';

let root: string;
let dir: string;
beforeEach(() => {
    root = fs.mkdtempSync(path.join(os.tmpdir(), 'lite-memory-'));
    dir = path.join(root, 'lite-chat-memory');
    vi.stubEnv('ALMA_DATA_DIR', root);
});
afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllEnvs();
    fs.rmSync(root, { recursive: true, force: true });
});

function user(text: string, id = 'source-id'): CompactionViewRow {
    return { id, message: { id, role: 'user', parts: [{ type: 'text', text }] } };
}
function disk() {
    return fs.readFileSync(path.join(dir, fs.readdirSync(dir)[0]), 'utf8');
}

it('isolates threads and live data directory changes, even for path-like ids', () => {
    expect(readMemory('a')).toBe('');
    expect(memoryPrompt('a')).toBe('');
    expect(() => saveMemory(' ', 'bad')).toThrow();
    const id = '../a';
    const markdown = '# Notes\n\n  - custom  \n';
    saveMemory(id, markdown);
    expect(fs.readdirSync(dir)).toEqual([expect.stringMatching(/^[a-f0-9]{64}\.md$/)]);
    expect(readMemory('a')).toBe('');
    vi.stubEnv('ALMA_DATA_DIR', path.join(root, 'another'));
    expect(readMemory(id)).toBe('');
    saveMemory(id, 'other');
    vi.stubEnv('ALMA_DATA_DIR', root);
    expect(readMemory(id)).toBe(markdown);
});

it('persists four layers from explicit requests and first-person preferences only', () => {
    const body = organizeMemory('t', [
        user('请记住：项目：Alma Lite\n规则：先测试\n待跟进：确认发布'),
        user('我喜欢简短回答'),
        user('I prefer dark mode'),
        user('Please remember that this project uses pnpm'),
    ]);
    expect(body).toBe(
        '## 偏好\n- 我喜欢简短回答\n- I prefer dark mode\n\n## 项目\n- 项目：Alma Lite\n- this project uses pnpm\n\n## 规则\n- 规则：先测试\n\n## 待跟进\n- 待跟进：确认发布'
    );
    expect(readMemory('t')).toBe(body);
    expect(memoryPrompt('t')).toContain(body);
    expect(memoryPrompt('t')).not.toContain('sources');
});

it('ignores quotes, guesses, questions, summaries, forwarded notices and non-user text', () => {
    const row = user('记住：不可信');
    expect(
        organizeMemory('t', [
            ...['项目用 Go', '今天用中文回答', '请分析\n我喜欢茶', '如果我喜欢茶', '记住了吗？', '```\n我喜欢茶\n```', '> I prefer tea'].map(t => user(t)),
            { ...row, message: { ...row.message, role: 'assistant' } },
            { ...row, message: { ...row.message, role: 'system' } },
            { ...row, metadata: { isCompactionIndicator: true } },
            { ...row, metadata: { webhook: true } },
            { ...row, message: { ...row.message, metadata: { isCompactionSummary: true } } },
            { ...row, message: { ...row.message, parts: [{ type: 'reasoning', text: '我喜欢茶' }] } },
        ])
    ).toBe('');
    expect(fs.existsSync(dir)).toBe(false);
});

it('tracks revisions without leaking source ids or resurrecting edited or cleared entries', () => {
    const rows = [user('记住：I prefer tea.'), user('i prefer  TEA', 'copy')];
    const body = organizeMemory('t', rows);
    expect(body.match(/tea/gi)).toHaveLength(1);
    const first = disk();
    expect(first).toContain(createHash('sha256').update('source-id').digest('hex'));
    expect(first).not.toContain('source-id');
    organizeMemory('t', rows);
    expect(disk()).toBe(first);
    saveMemory('t', '## 偏好\n- coffee');
    const next = organizeMemory('t', [...rows, user('我喜欢牛奶')]);
    expect(next).toContain('coffee');
    expect(next).toContain('牛奶');
    expect(next).not.toMatch(/tea/i);
    saveMemory('t', '');
    expect(organizeMemory('t', rows)).toBe('');
    expect(memoryPrompt('t')).toBe('');
    expect(disk()).toContain('"version":4');
    expect(disk()).not.toMatch(/coffee|tea|牛奶/i);
});

it('rejects suspect manual edits and skips sensitive rows before writing any history', () => {
    saveMemory('t', 'safe');
    const before = disk();
    for (const text of ['我的密码是 abc', 'API_KEY=abc', 'sk-proj-123456789', 'Bearer abc', '-----BEGIN PRIVATE KEY-----\nabc', '不要保存这条']) {
        expect(organizeMemory('t', [user(`请记住：${text}`)])).toBe('safe');
        expect(() => saveMemory('t', text)).toThrow();
    }
    expect(disk()).toBe(before);
});

it('keeps the previous revision on rename failure and cleans up the temporary file', () => {
    saveMemory('t', 'original');
    const before = disk();
    vi.spyOn(fs, 'renameSync').mockImplementationOnce(() => {
        throw new Error('rename failed');
    });
    expect(() => organizeMemory('t', [user('我喜欢茶')])).toThrow('rename failed');
    expect(fs.readdirSync(dir)).toHaveLength(1);
    expect(disk()).toBe(before);
    expect(organizeMemory('t', [user('我喜欢茶')])).toContain('我喜欢茶');
});

it('keeps a manually removed preference out of replayed history', () => {
    saveMemory('t', '- 我喜欢茶');
    saveMemory('t', '我喜欢咖啡');
    expect(organizeMemory('t', [user('请记住：我喜欢茶。')])).toBe('我喜欢咖啡');
});

it('caps the whole prompt without truncating stored Markdown', () => {
    const text = '🥛'.repeat(5000);
    saveMemory('t', text);
    expect(readMemory('t')).toBe(text);
    expect(memoryPrompt('t').length).toBeLessThanOrEqual(4096);
    expect(memoryPrompt('t')).toMatch(/🥛$/);
});
