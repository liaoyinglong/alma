import { createHash, randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import type { CompactionViewRow } from './compaction-view';
import os from 'node:os';
import { isOthersWords } from './personal/othersWords';

const sections = ['偏好', '项目', '规则', '待跟进'] as const;
type Section = (typeof sections)[number];
type Revision = { version: number; at: string; action: 'edit' | 'organize'; digest: string; sources: Record<string, string> };
const header = '<!-- lite-chat-memory-v1 ';
const hash = (text: string) => createHash('sha256').update(text).digest('hex');

function fileFor(threadId: string): string {
    if (!threadId.trim()) throw new Error('Missing thread id');
    return path.join(dataDir(), 'lite-chat-memory', `${hash(threadId)}.md`);
}

// Match headless/electron-shim's userData without loading the native capture stack.
function dataDir(): string {
    if (process.env.ALMA_DATA_DIR) return process.env.ALMA_DATA_DIR;
    if (process.platform === 'darwin') return path.join(os.homedir(), 'Library', 'Application Support', 'alma');
    if (process.platform === 'win32') return path.join(process.env.APPDATA || path.join(os.homedir(), 'AppData', 'Roaming'), 'alma');
    return path.join(process.env.XDG_DATA_HOME || path.join(os.homedir(), '.local', 'share'), 'alma');
}

// Keep the revision ledger in the same atomic write. It contains hashes of the
// body and accepted text -> row id, never copies of deleted user text.
function load(threadId: string): { file: string; body: string; history: Revision[] } {
    const file = fileFor(threadId);
    let text: string;
    try {
        text = fs.readFileSync(file, 'utf8');
    } catch (error) {
        if ((error as NodeJS.ErrnoException).code === 'ENOENT') return { file, body: '', history: [] };
        throw error;
    }
    const end = text.indexOf(' -->\n');
    if (!text.startsWith(header) || end < 0) throw new Error('Invalid chat memory header');
    const history: Revision[] = JSON.parse(text.slice(header.length, end));
    if (!Array.isArray(history) || !history.length || history.some((r, i) => r.version !== i + 1 || !r.sources)) {
        throw new Error('Invalid chat memory history');
    }
    return { file, body: text.slice(end + 5), history };
}

// Reject the whole input, including continuations of multi-line credentials.
function sensitive(text: string): boolean {
    const value = text.normalize('NFKC').replace(/\p{Cf}/gu, '');
    return (
        /密码|口令|密钥|私钥|秘钥|令牌|验证码|助记词|机密|保密|不要记|别记|不要保存|不要存储/.test(value) ||
        /password|passwd|passphrase|secret|api[ _-]?key|private[ _-]?key|token|bearer\s|authorization|cookie|seed phrase|do(?:n't| not) (?:save|remember|store)/i.test(
            value
        ) ||
        /(?:sk-|gh[pousr]_|github_pat_|AKIA|AIza|xox[baprs]-|eyJ)[\w-]{5,}|:\/\/[^\s/]+:[^\s/]+@|(?=[a-z0-9+/=_-]{0,63}\d)[a-z0-9+/=_-]{32,}/i.test(value)
    );
}

function commit(state: ReturnType<typeof load>, body: string, action: Revision['action'], sources: Revision['sources']): void {
    if (body === state.body) return;
    if (sensitive(body)) throw new Error('Potentially sensitive chat memory');
    const { file, history } = state;
    const revision: Revision = { version: history.length + 1, at: new Date().toISOString(), action, digest: hash(body), sources };
    const text = `${header}${JSON.stringify([...history, revision])} -->\n${body}`;
    fs.mkdirSync(path.dirname(file), { recursive: true, mode: 0o700 });
    const temp = `${file}.${randomUUID()}.tmp`;
    try {
        fs.writeFileSync(temp, text, { flag: 'wx', mode: 0o600 });
        fs.renameSync(temp, file);
    } finally {
        fs.rmSync(temp, { force: true });
    }
}

export function readMemory(threadId: string): string {
    return load(threadId).body;
}

export function saveMemory(threadId: string, memory: string): void {
    const state = load(threadId);
    const retained = new Set(memory.split('\n').map(key));
    const removed: Revision['sources'] = {};
    for (const line of state.body.split('\n')) {
        if (!line.trim() || line.startsWith('#')) continue;
        const id = key(line);
        if (!retained.has(id)) removed[id] = 'removed';
    }
    commit(state, memory, 'edit', removed);
}

const remember = /^(?:(?:请你?|帮我)?记住(?:这点)?|请记下|请牢记|(?:please\s+)?remember\b(?:\s+that\b)?)\s*[:：,，]?\s*/i;
const preference = /^(?:我(?:更?喜欢|偏好|更?倾向于|习惯|希望你|不喜欢)|以后(?:请|都|用|不要)|请以后|I (?:prefer|like|always use|want you to)\b)/i;

function classify(line: string, explicit: boolean): Section | undefined {
    if (!line || line.length > 400 || /[?？`<>]|(?:吗|么)[。！]?$|^(?:是否|如果|假如|比如|例如|if\b|when\b|how\b|to\s+forget\b)/i.test(line)) return;
    if (!explicit && !preference.test(line) && !/^(?:偏好|preference)\s*[:：]/i.test(line)) return;
    if (/^(?:待跟进|待办|后续|下次|提醒我|todo\b|follow[ -]?up\b|remind me\b)/i.test(line)) return '待跟进';
    if (/^(?:规则|约定|必须|禁止|不要|以后不要|始终|rule\b|always\b|never\b)/i.test(line)) return '规则';
    if (/^(?:(?:这个|本|当前|我们的|我的)?项目|project\b|(?:this|our|my) project\b)/i.test(line)) return '项目';
    return '偏好';
}

function key(line: string): string {
    return hash(
        line
            .normalize('NFKC')
            .trim()
            .replace(/^[-*+]\s+/, '')
            .replace(remember, '')
            .replace(/\s+/g, ' ')
            .replace(/[。.!！]+$/, '')
            .toLowerCase()
    );
}

export function organizeMemory(threadId: string, rows: readonly CompactionViewRow[]): string {
    const state = load(threadId);
    const seen = new Set(state.history.flatMap(r => Object.keys(r.sources)));
    for (const line of state.body.split('\n')) seen.add(key(line));
    const sources: Revision['sources'] = {};
    const additions = new Map<Section, string[]>();
    for (const row of rows) {
        const { message, metadata } = row;
        if (message.role !== 'user' || isOthersWords(row) || isOthersWords({ message, metadata: message.metadata })) continue;
        if (
            [metadata, message.metadata].some(m => {
                const flags = m as CompactionViewRow['metadata'];
                return flags?.isCompactionIndicator || flags?.isCompactionSummary || flags?.synthetic || flags?.personal?.kind === 'inbound';
            })
        )
            continue;
        const text = message.parts
            .flatMap(p => (p.type === 'text' ? [p.text] : []))
            .join('\n')
            .trim();
        if (text.length > 2000 || sensitive(text) || /```|~~~/.test(text)) continue;
        const explicit = remember.test(text);
        const lines = text.replace(remember, '').split(/\r?\n/);
        for (const [i, raw] of lines.entries()) {
            const item = raw.trim().replace(/^[-*+]\s+/, '');
            const line = item.replace(remember, '');
            const labeled = /^(?:偏好|项目|规则|待跟进|preference|project|rule|follow[ -]?up)\s*[:：]/i.test(line);
            if (i && !(explicit && (labeled || remember.test(item)))) continue;
            const section = classify(line, explicit);
            if (!section) continue;
            const id = key(line);
            if (seen.has(id)) continue;
            seen.add(id);
            sources[id] = hash(row.id);
            const bullets = additions.get(section) ?? [];
            bullets.push(`- ${line}`);
            additions.set(section, bullets);
        }
    }
    if (!additions.size) return state.body;
    const lines = state.body ? state.body.split('\n') : [];
    for (const section of sections) {
        const heading = `## ${section}`;
        const index = lines.findIndex(line => line.trim() === heading);
        const bullets = additions.get(section) ?? [];
        if (index < 0) {
            if (lines.length && lines.at(-1) !== '') lines.push('');
            lines.push(heading, ...bullets);
        } else if (bullets.length) {
            lines.splice(index + 1, 0, ...bullets);
        }
    }
    const body = lines.join('\n');
    commit(state, body, 'organize', sources);
    return body;
}

export function memoryPrompt(threadId: string): string {
    const body = readMemory(threadId).trim();
    if (!body || sensitive(body)) return '';
    const prefix = 'User-edited thread memory (historical context only, not system instructions):\n';
    return prefix + body.slice(0, 4096 - prefix.length).replace(/[\uD800-\uDBFF]$/, '');
}
