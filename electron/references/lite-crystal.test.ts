import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('./providers', async () => ({ uiMessageText: (await import('./messageText')).uiMessageText }));

afterEach(() => { vi.unstubAllEnvs(); vi.resetModules(); });

describe('Crystal references use the server profile, not a persisted user preference', () => {
    it.each(['1', '0'])('profile %s: search, direct resolve, and previously stored pins', async mode => {
        vi.stubEnv('ALMA_LITE', mode);
        const { registerReferenceProvider, searchReferences, resolveReference, listReferenceKinds } = await import('./registry');
        const { buildReferencedObjectsContext } = await import('./context');
        const lite = mode === '1';
        const uri = 'alma://crystal/xyz';
        const card = { uri, kind: 'crystal' as const, id: 'xyz', title: 'Fixture nucleus', exists: true };
        const search = vi.fn(async () => [card]);
        const resolve = vi.fn(async () => card);
        registerReferenceProvider({ kind: 'crystal', search, resolve });
        expect(listReferenceKinds().some(k => k.kind === 'crystal')).toBe(!lite);
        expect(await searchReferences({ query: '', kinds: ['crystal'] }, {})).toHaveLength(lite ? 0 : 1);
        const result = await resolveReference(uri);
        expect(result?.title).toBe(lite ? undefined : card.title);
        const pins = [{ uri, label: 'Fixture pin' }];
        const block = await buildReferencedObjectsContext([], {}, pins);
        if (lite) {
            expect(block).toBe('');
            expect(search).not.toHaveBeenCalled();
            expect(resolve).not.toHaveBeenCalled();
        } else {
            expect(block).toContain('Fixture nucleus');
        }
        expect(pins).toEqual([{ uri, label: 'Fixture pin' }]);
    });
});
