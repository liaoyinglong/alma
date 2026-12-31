import { describe, expect, it } from 'vitest';
import { computeThreadDiffStats, lineDiffCounts } from './thread-diff-stats';

const msg = (...parts: any[]) => ({ message: { parts } });
const write = (file_path: string, content: string, state = 'done') => ({ type: 'tool-Write', state, input: { file_path, content } });
const edit = (file_path: string, old_string: string, new_string: string, replace_all?: boolean) => ({
    type: 'tool-Edit',
    state: 'output-available',
    input: { file_path, old_string, new_string, replace_all },
});

describe('computeThreadDiffStats', () => {
    // Discord: tangcuyu — the count kept growing as files were rewritten.
    it('counts a rewritten, edited file once, by its final content', () => {
        const stats = computeThreadDiffStats([
            msg(write('/f', '1\n2\n3'), edit('/g', 'a\nb\nc', 'a\nB\nc')),
            msg(write('/f', '1\n2\n3\n4'), edit('/f', '4', '4\n5'), edit('/f', '\n', '\n\n', true), edit('/g', 'x\ny', 'y\nx')),
        ]);
        expect(stats).toEqual({ additions: 11, deletions: 2, filesChanged: 2 });
    });

    it('matches the Go port fixture', () => {
        const stats = computeThreadDiffStats([
            msg(
                write('/a', '1\n2\n3'),
                write('/z', '1', 'input-available'),
                edit('/b', 'x', 'y\nz'),
                edit('/b', 'a\nb\nc', ''),
                edit('/c', '😀', 'ab'),
                edit('/c', 'ab', 'abc'),
                edit('/c', 'same', 'same'),
            ),
        ]);
        expect(stats).toEqual({ additions: 7, deletions: 6, filesChanged: 3 });
    });

    it('counts the lines an edit changed', () => {
        expect(lineDiffCounts('', '')).toEqual({ added: 0, removed: 0 });
        expect(lineDiffCounts('', 'a')).toEqual({ added: 1, removed: 0 });
        expect(lineDiffCounts('a\nb\nc', 'a\nc')).toEqual({ added: 0, removed: 1 });
        expect(lineDiffCounts('a\nb', 'b\na')).toEqual({ added: 1, removed: 1 });
        expect(lineDiffCounts('x\ny\nz', 'y\nz\nw')).toEqual({ added: 1, removed: 1 });
    });

    it('counts ACP tool-File and agy-fast tool-Run apply_edits parts while ignoring reads', () => {
        const stats = computeThreadDiffStats([
            msg(
                { type: 'tool-File a.go', toolName: 'File a.go', state: 'output-available', input: { Path: '/a.go', StartLine: 1, EndLine: 5 } },
                { type: 'tool-File a.go', toolName: 'File a.go', state: 'output-available', input: { Path: '/a.go', Content: 'line1\nline2\n' } },
                {
                    type: 'tool-File b.go',
                    toolName: 'File b.go',
                    state: 'output-available',
                    input: { Path: '/b.go', Target: 'old', Replacement: 'new1\nnew2' },
                },
                {
                    type: 'tool-File c.go',
                    toolName: 'File c.go',
                    state: 'output-available',
                    input: { Path: '/c.go', Edits: [{ Target: 'x', Replacement: 'y' }] },
                },
                {
                    type: 'tool-Run mcp_agy-fast_fast_apply_edits',
                    toolName: 'Run mcp_agy-fast_fast_apply_edits',
                    state: 'output-available',
                    input: { cwd: '/repo', edits: [{ path: 'd.ts', hunks: [{ target: 'a', replacement: 'b' }] }] },
                }
            ),
        ]);
        expect(stats.filesChanged).toBe(4);
        expect(stats.additions).toBeGreaterThan(0);
    });
});
