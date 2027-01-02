import type { RequestHandler } from 'express';
import optionalSkills from '../server-go/internal/liteprofile/optional-skills.json';
import excludedSkills from '../server-go/internal/liteprofile/excluded-skills.json';
import liteOnlySkills from '../server-go/internal/liteprofile/lite-only-skills.json';
import legacyBundledHashes from '../server-go/internal/liteprofile/legacy-bundled-skill-sha256.json';
import { createHash } from 'node:crypto';
import { hostname } from 'node:os';

/** Lite is the default on this fork. ALMA_LITE=0 restores upstream behavior for comparison. */
export function liteEnabled(): boolean {
    return process.env.ALMA_LITE !== '0';
}

/** Built-in product skills intentionally absent from automatic Lite discovery. User/project skills remain untouched. */
const excluded = new Set(excludedSkills);
const liteOnly = new Set(liteOnlySkills);
export const ALMA_MANAGED_SKILL_MARKER = '<!-- alma-managed-skill: Alma keeps this file up to date. Edit a copy under another name to keep your changes. -->';

const legacyHashesByName = legacyBundledHashes as Record<string,string[]>;

/** Known historical fingerprints, not a skill-name denylist for user copies. */
export function liteLegacyBundledSkillDigest(name: string, digest: string): boolean {
    if (!liteEnabled() || !digest) return false;
    return legacyHashesByName[name.trim().toLowerCase()]?.includes(digest) ?? false;
}

export function liteLegacyBundledSkillCopy(name: string, body: string): boolean {
    if (!liteEnabled()) return false;
    const expected = legacyHashesByName[name.trim().toLowerCase()];
    if (!expected) return false;
    const normalized = body.replace(/\r\n/g,'\n').trim().replace(/^always-inject:[^\n]*\n?/m,'').trim();
    return expected.includes(createHash('sha256').update(normalized,'utf8').digest('hex'));
}
export function liteSkillOptional(name:string,source:string):boolean {
    return source==='bundled' && optionalSkills.includes(name.trim().toLowerCase());
}


export function liteBundledSkillAllowed(name: string, source: string): boolean {
    if (source !== 'bundled') return true;
    const key = name.trim().toLowerCase();
    return liteEnabled() ? !excluded.has(key) : !liteOnly.has(key);
}

/** Whole route segments, not a substring. Named desktop Relay and external MCP
 * clients are unrelated to the team listener and must remain reachable. */
export function liteCollaborationPath(path: string): boolean {
    return liteEnabled() && /^\/(?:api\/(?:people|team)|ws\/team)(?:\/|$)/i.test(path);
}

/** Install before idempotency so a reply cached in full mode cannot leak through. */
export const liteProductGate: RequestHandler = (req, res, next) => {
    if (liteEnabled() && req.method === 'GET' && /^\/api\/herdr\/info\/?$/i.test(req.path)) {
        // Remembered-computer pairing uses the boolean and host fields;
        // tell it the computer exists, without probing agent processes.
        res.json({online:false,host:hostname(),offline_reason:'Herdr is unavailable in Lite'});
        return;
    }
    if (liteCollaborationPath(req.path) || liteVoicePath(req.path) || liteChannelPath(req.path) || litePersonalPath(req.path) || liteHerdrPath(req.path) || liteMemoryActivityPath(req.path) || liteComputerUsePath(req.path) || liteBrowserPath(req.path) || litePackagingFeaturePath(req.path)) {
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

/** Product-level personal agent and multi-bot room endpoints only. */
export function litePersonalPath(path: string): boolean {
    return liteEnabled() && /^\/api\/(?:personal|bots|rooms|groups\/(?:bots|targets))(?:\/|$)/i.test(path);
}

/** Saved delegated/proactive jobs stay on disk, but must not run as plain Chat. */
export function litePersonalJob(payload: unknown): boolean {
    if (!liteEnabled() || !payload || typeof payload !== 'object') return false;
    const p = payload as { personalCheckIn?: unknown; viaAgent?: unknown; botId?: unknown };
    const bot = typeof p.botId === 'string' ? p.botId.trim() : '';
    return !!(p.personalCheckIn || p.viaAgent || (bot && !['alma', 'undefined', 'null'].includes(bot)));
}

/** Herdr agent routes only. Legacy shared transport and attachment helpers
 * retain their upstream names; mobile Relay/remote Chat must not be gated. */
export function liteHerdrPath(path: string): boolean {
    if (!liteEnabled()) return false;
    if (/^\/ws\/herdr(?:\/|$)/i.test(path)) return true;
    if (!/^\/api\/herdr(?:\/|$)/i.test(path)) return false;
    return !/^\/api\/herdr\/(?:info|sysinfo|computers|file|image|sent|upload|dirs|put|open-url)(?:\/|$)/i.test(path);
}

/** Only crystallization, built-in long-term memory and screen recorder, not ordinary chat history,
 * model and general MCP configuration, remote screen helpers or push. */
export function liteMemoryActivityPath(path: string): boolean {
    return liteEnabled() && /^\/(?:api\/(?:crystal|memories|activity-recorder|tool-model\/memory)|ws\/memory|__alma_go\/(?:activity|activity-node|crystal-node))(?:\/|$)/i.test(path);
}

export function liteCrystalRefHidden(kind?: string): boolean {
    return (kind === 'crystal' || kind === 'bundle') && liteEnabled();
}

/** Only the bundled stdio launcher; an independently configured MCP with the
 * display name "computer-use" is still an ordinary MCP client. Never rewrite
 * the persisted configuration to implement a runtime profile. */
export function liteManagedComputerUse(config: unknown): boolean {
    if (!liteEnabled() || !config || typeof config !== 'object') return false;
    const { command, args } = config as { command?: unknown; args?: unknown };
    return typeof command === 'string' && Array.isArray(args) &&
        args.some(arg => typeof arg === 'string' && /(?:^|[\\/])alma-computer-use-mcp\.mjs$/.test(arg));
}

export function liteComputerUsePath(path: string): boolean {
    return liteEnabled() && /^\/api\/(?:computer-use|pip\/computer-use-activity)(?:\/|$)/i.test(path);
}

/** Use only on Alma built-ins, never on the names of user-defined MCP tools. */
export function liteBrowserBuiltin(name: string): boolean {
    return liteEnabled() && name.startsWith('Browser');
}

/** Browser automation APIs, not the manual preview host or its HTTP fetcher.
 * Manual navigation, file rendering and the phone's screen transport are shared. */
export function liteBrowserPath(path: string): boolean {
    return liteEnabled() && /^\/api\/iab\/(?:click|type|eval|locator|cdp|cua|dom-click|dom-type|get-visible-dom|read-dom|clipboard|upload)(?:\/|$)/i.test(path);
}

/** Removed Lite runtimes; generic attachments/files and text memory remain available. */
export function litePackagingFeaturePath(path: string): boolean {
    return liteEnabled() && /^\/(?:api\/(?:local-embeddings|presentations)|__alma_go\/local-embeddings)(?:\/|$)/i.test(path);
}

/** Run only against our built-in registry, and not user-provided MCP/ACP tools. */
export function liteDisabledBuiltin(name: string): boolean {
    return liteBrowserBuiltin(name) || (liteEnabled() && name.startsWith('Presentation'));
}

const optionalBundledSkills = new Set(optionalSkills);
export function liteSkillDefaultEnabled(name: string, source: string): boolean {
    return !liteEnabled() || source !== 'bundled' || !optionalBundledSkills.has(name.trim().toLowerCase());
}
