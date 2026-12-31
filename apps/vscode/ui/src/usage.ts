import type { Row } from './types';

export interface UsageStats {
    inputTokens?: number;
    outputTokens?: number;
    cachedInputTokens?: number;
    cacheWriteInputTokens?: number;
    totalTokens?: number;
    timeToFirstTokenMs?: number;
    streamingDurationMs?: number;
    tokensPerSecond?: number;
    peakTokensPerSecond?: number;
}

export interface UsageRow {
    label: string;
    value: string;
}

function validNonNeg(v: unknown): v is number {
    return typeof v === 'number' && Number.isFinite(v) && v >= 0;
}

function validPos(v: unknown): v is number {
    return typeof v === 'number' && Number.isFinite(v) && v > 0;
}

function metaField<T>(row: Row, key: string): T | undefined {
    const m1 = row.message?.metadata;
    if (m1 && Object.prototype.hasOwnProperty.call(m1, key) && m1[key] !== undefined && m1[key] !== null) {
        return m1[key] as T;
    }
    const m2 = row.metadata;
    if (m2 && Object.prototype.hasOwnProperty.call(m2, key) && m2[key] !== undefined && m2[key] !== null) {
        return m2[key] as T;
    }
    return undefined;
}

export function getUsage(row: Row): UsageStats | null {
    const u = metaField<UsageStats>(row, 'usage');
    return u && typeof u === 'object' ? u : null;
}

export function usageTotalMs(u: UsageStats): number | null {
    const hasTTFT = validNonNeg(u.timeToFirstTokenMs);
    const hasStream = validNonNeg(u.streamingDurationMs);
    let total = 0;
    if (hasTTFT && hasStream) total = u.timeToFirstTokenMs! + u.streamingDurationMs!;
    else if (hasStream) total = u.streamingDurationMs!;
    else if (hasTTFT) total = u.timeToFirstTokenMs!;
    else return null;
    return Number.isFinite(total) && Math.round(total) > 0 ? total : null;
}

export function formatDuration(ms: number): string {
    if (!Number.isFinite(ms) || ms < 0) ms = 0;
    ms = Math.round(ms);
    if (ms < 1000) return `${ms} ms`;
    const tenths = Math.round(ms / 100);
    if (tenths < 100) return `${(tenths / 10).toFixed(1)} s`;
    const sec = Math.round(ms / 1000);
    if (sec < 60) return `${sec} s`;
    if (sec < 3600) {
        const m = Math.floor(sec / 60);
        const s = sec % 60;
        return s === 0 ? `${m}m` : `${m}m ${String(s).padStart(2, '0')}s`;
    }
    const h = Math.floor(sec / 3600);
    const m = Math.floor((sec % 3600) / 60);
    return m === 0 ? `${h}h` : `${h}h ${m}m`;
}

function formatWorkedDuration(ms: number): string {
    const sec = Math.max(1, Math.round(ms / 1000));
    if (sec < 60) return `${sec}s`;
    if (sec < 3600) {
        const m = Math.floor(sec / 60);
        const s = sec % 60;
        return s === 0 ? `${m}m` : `${m}m ${String(s).padStart(2, '0')}s`;
    }
    const h = Math.floor(sec / 3600);
    const m = Math.floor((sec % 3600) / 60);
    return m === 0 ? `${h}h` : `${h}h ${m}m`;
}

function formatTPS(v: number): string {
    return v >= 10 ? v.toFixed(1) : v.toFixed(2);
}

function formatInt(v: number): string {
    return Math.round(v).toLocaleString('en-US');
}

export function usageSummary(row: Row): string {
    const u = getUsage(row);
    if (!u) return '';
    const parts: string[] = [];
    const totalMs = usageTotalMs(u);
    if (totalMs !== null) parts.push(formatDuration(totalMs));
    let hasAvg = false;
    if (validPos(u.tokensPerSecond)) {
        hasAvg = true;
        parts.push(`${formatTPS(u.tokensPerSecond)} tok/s`);
    }
    if (validPos(u.peakTokensPerSecond)) {
        parts.push(hasAvg ? `peak ${formatTPS(u.peakTokensPerSecond)}` : `peak ${formatTPS(u.peakTokensPerSecond)} tok/s`);
    }
    if (parts.length > 0) return parts.join(' · ');
    let totalTokens = validNonNeg(u.totalTokens) ? Math.round(u.totalTokens) : 0;
    if (totalTokens <= 0) {
        const sum = (validNonNeg(u.inputTokens) ? u.inputTokens : 0) + (validNonNeg(u.outputTokens) ? u.outputTokens : 0);
        totalTokens = Math.round(sum);
    }
    return totalTokens > 0 ? `${formatInt(totalTokens)} tokens` : '';
}

export function usageRows(row: Row): UsageRow[] {
    const u = getUsage(row);
    if (!u) return [];
    const rows: UsageRow[] = [];
    if (validNonNeg(u.inputTokens)) rows.push({ label: 'Input tokens', value: formatInt(u.inputTokens) });
    if (validNonNeg(u.outputTokens)) rows.push({ label: 'Output tokens', value: formatInt(u.outputTokens) });
    if (validNonNeg(u.cachedInputTokens)) rows.push({ label: 'Cache read', value: formatInt(u.cachedInputTokens) });
    if (validNonNeg(u.cachedInputTokens) && validPos(u.inputTokens)) {
        rows.push({ label: 'Cache hit rate', value: `${((u.cachedInputTokens / u.inputTokens) * 100).toFixed(1)}%` });
    }
    if (validNonNeg(u.cacheWriteInputTokens)) rows.push({ label: 'Cache write', value: formatInt(u.cacheWriteInputTokens) });
    if (validNonNeg(u.totalTokens)) rows.push({ label: 'Total tokens', value: formatInt(u.totalTokens) });
    if (validNonNeg(u.timeToFirstTokenMs)) rows.push({ label: 'Time to first token', value: formatDuration(u.timeToFirstTokenMs) });
    const totalMs = usageTotalMs(u);
    if (totalMs !== null) rows.push({ label: 'Total duration', value: formatDuration(totalMs) });
    if (validPos(u.tokensPerSecond)) rows.push({ label: 'Tokens / second', value: formatTPS(u.tokensPerSecond) });
    if (validPos(u.peakTokensPerSecond)) rows.push({ label: 'Peak tokens / second', value: formatTPS(u.peakTokensPerSecond) });
    return rows;
}

export function workedForLabel(row: Row, generating: boolean, last: boolean): string {
    if (generating && last) return '';
    const hasTool = row.message.parts.some(p => p.type === 'dynamic-tool' || p.type.startsWith('tool-'));
    if (!hasTool) return '';
    const u = getUsage(row);
    let ms = u ? usageTotalMs(u) ?? 0 : 0;
    const wall = metaField<number>(row, 'retryWallMs');
    if (validPos(wall) && wall > ms) ms = wall;
    if (ms < 1000) return '';
    return `Worked for ${formatWorkedDuration(ms)}`;
}

export function formatMessageTime(row: Row): string {
    const raw = metaField<string | number>(row, 'createdAt') ?? metaField<string | number>(row, 'timestamp') ?? metaField<string | number>(row, 'sentAt');
    if (raw === undefined) return '';
    const d = new Date(raw);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
}
