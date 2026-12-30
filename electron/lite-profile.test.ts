import { afterEach, describe, expect, it, vi } from 'vitest';
import { liteEnabled, liteBundledSkillAllowed } from './lite-profile';

afterEach(() => vi.unstubAllEnvs());

describe('Lite runtime profile', () => {
    it('defaults to Lite and keeps core, user and project skills available', () => {
        vi.stubEnv('ALMA_LITE', undefined);
        expect(liteEnabled()).toBe(true);
        for (const name of ['voice', 'herdr', 'memory-management', 'personal-agent', 'bots', 'telegram', 'team']) {
            expect(liteBundledSkillAllowed(name, 'bundled')).toBe(false);
            expect(liteBundledSkillAllowed(name, 'project')).toBe(true);
        }
        for (const name of ['thread-management', 'relay-setup', 'artifact-sidebar', 'send-file', 'web-search']) {
            expect(liteBundledSkillAllowed(name, 'bundled')).toBe(true);
        }
    });

    it('allows an explicit upstream comparison without editing user settings', () => {
        vi.stubEnv('ALMA_LITE', '0');
        expect(liteEnabled()).toBe(false);
        expect(liteBundledSkillAllowed('memory-management', 'bundled')).toBe(true);
    });
});
