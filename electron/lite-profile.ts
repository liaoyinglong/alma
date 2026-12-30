import type { RequestHandler } from 'express';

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

/** Whole route segments, not a substring. Named desktop Relay and external MCP
 * clients are unrelated to the team listener and must remain reachable. */
export function liteCollaborationPath(path: string): boolean {
    return liteEnabled() && /^\/(?:api\/(?:people|team)|ws\/team)(?:\/|$)/i.test(path);
}

/** Install before idempotency so a reply cached in full mode cannot leak through. */
export const liteCollaborationGate: RequestHandler = (req, res, next) => {
    if (liteCollaborationPath(req.path)) {
        res.sendStatus(404);
        return;
    }
    next();
};
