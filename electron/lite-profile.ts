/** Lite is the default on this fork. ALMA_LITE=0 restores upstream behavior for comparison. */
export function liteEnabled(): boolean {
    return process.env.ALMA_LITE !== '0';
}

/** Built-in product skills intentionally absent from automatic Lite discovery. User/project skills remain untouched. */
const excluded = new Set([
    'board',
    'bots',
    'discord',
    'herdr',
    'legion',
    'memory-management',
    'personal-agent',
    'self-management',
    'self-reflection',
    'selfie',
    'team',
    'telegram',
    'travel',
    'voice',
]);

export function liteBundledSkillAllowed(name: string, source: string): boolean {
    return !liteEnabled() || source !== 'bundled' || !excluded.has(name.trim().toLowerCase());
}
