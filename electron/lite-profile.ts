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
export const liteProductGate: RequestHandler = (req, res, next) => {
    if (liteCollaborationPath(req.path) || liteVoicePath(req.path) || liteChannelPath(req.path)) {
        res.sendStatus(404);
        return;
    }
    next();
};

/** Interactive voice feature routes, not stored audio or generic attachments. */
export function liteVoicePath(path: string): boolean {
    return liteEnabled() && (
        /^\/api\/(?:tts|whisper|speech|dictation|voice|voice-notes)(?:\/|$)/i.test(path) ||
        /^\/api\/(?:chat|threads)\/[^/]+\/send-voice\/?$/i.test(path)
    );
}

/** External messaging products, not the chat completion API or mobile Relay. */
export function liteChannelPath(path: string): boolean {
    return liteEnabled() && (
        /^\/api\/(?:channels|telegram|discord|feishu|lark|weixin|raft|dingtalk|plugin-channels)(?:\/|$)/i.test(path) ||
        /^\/api\/settings\/(?:test-telegram|detect-telegram-users|test-dingtalk)\/?$/i.test(path) ||
        /^\/api\/bots\/[^/]+\/channels\/?$/i.test(path) ||
        /^\/api\/chat\/[^/]+\/send-(?:audio|document|photo|text|video|voice)\/?$/i.test(path)
    );
}
