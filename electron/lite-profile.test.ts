import express from 'express';
import { once } from 'node:events';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { liteEnabled, liteBundledSkillAllowed, liteCollaborationPath, liteProductGate, liteVoicePath, liteChannelPath, litePersonalPath, litePersonalJob, liteHerdrPath } from './lite-profile';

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

    it('isolates only collaboration routes and permits a full-mode comparison', () => {
        for (const mode of ['0', '1']) {
            vi.stubEnv('ALMA_LITE', mode);
            for (const path of ['/api/TEAM/status/', '/api/people', '/api/people/Ada/avatar', '/ws/team']) {
                expect(liteCollaborationPath(path)).toBe(mode === '1');
            }
            for (const path of ['/api/mobile-relay/status', '/api/threads', '/ws', '/api/mcp-servers', '/api/people-search', '/ws/teammate']) {
                expect(liteCollaborationPath(path)).toBe(false);
            }
        }
    });

    it('rejects a saved team route before fallback but passes ordinary requests through Express', async () => {
        const app = express();
        app.use(liteProductGate);
        app.use((_req, res) => res.sendStatus(204));
        const server = app.listen(0, '127.0.0.1');
        try {
            await once(server, 'listening');
            const address = server.address();
            if (!address || typeof address === 'string') throw new Error('No test listener');
            const url = `http://127.0.0.1:${address.port}`;
            vi.stubEnv('ALMA_LITE', '1');
            expect((await fetch(url + '/api/team/host/enable?old=1', { method: 'POST' })).status).toBe(404);
            expect((await fetch(url + '/api/people/Ada/avatar')).status).toBe(404);
            expect((await fetch(url + '/api/mobile-relay/status')).status).toBe(204);
            for (const path of ['/api/tts/generate','/api/voice-notes','/api/speech/transcribe','/api/whisper/models','/api/dictation/polish','/api/threads/id/send-voice','/api/chat/id/send-voice']) {
                expect(liteVoicePath(path)).toBe(true);
                expect((await fetch(url + path, {method: 'POST'})).status).toBe(404);
            }
            for (const path of ['/api/mcp-servers','/api/mcp-client/status','/api/attachments/audio.wav','/api/threads/id/send-document']) {
                expect((await fetch(url + path)).status).toBe(204);
            }
            vi.stubEnv('ALMA_LITE', '0');
            expect((await fetch(url + '/api/team/status')).status).toBe(204);
            expect((await fetch(url + '/api/tts/generate')).status).toBe(204);
            expect((await fetch(url + '/api/channels/telegram')).status).toBe(204);
            expect((await fetch(url + '/api/personal')).status).toBe(204);
            vi.stubEnv('ALMA_LITE','1');
            const info = await fetch(url + '/api/herdr/info');
            expect(info.status).toBe(200);
            expect((await info.json()).online).toBe(false);
            for (const path of ['/api/herdr/launch','/api/herdr/agents','/api/herdr/setup/install','/api/herdr/rpc','/ws/herdr']) {
                expect(liteHerdrPath(path)).toBe(true);
                expect((await fetch(url + path)).status).toBe(404);
            }
            for (const path of ['/api/herdr-remote/token/id/api/health','/api/alma-remote/token/id/api/threads','/api/herdr/computers','/api/herdr/open-url','/api/herdr/file','/ws/screen','/ws/chrome','/api/mobile-relay/status']) expect((await fetch(url + path)).status).toBe(204);
            for (const path of ['/api/personal/dispatch','/api/bots','/api/rooms/id','/api/groups/targets']) expect((await fetch(url + path)).status).toBe(404);
            for (const path of ['/api/channels/telegram','/api/discord/servers','/api/feishu/connect/start','/api/weixin/qrcode','/api/dingtalk/restart','/api/raft/status','/api/settings/test-telegram','/api/settings/test-dingtalk','/api/plugin-channels','/api/chat/id/send-text','/api/bots/id/channels']) {
                expect(liteChannelPath(path)).toBe(true);
                expect((await fetch(url + path, { method:'POST' })).status).toBe(404);
            }
            for (const path of ['/api/chat/completions','/api/mobile-relay/status','/api/threads/id/send-document','/api/mcp-servers','/api/settings','/ws/plugins']) {
                expect((await fetch(url + path)).status).toBe(204);
            }
        } finally {
            await new Promise<void>((resolve, reject) => server.close(err => err ? reject(err) : resolve()));
        }
    });

    it('pauses product-personal jobs without excluding ordinary scheduled chats', () => {
        vi.stubEnv('ALMA_LITE','1');
        for (const payload of [{personalCheckIn:true},{viaAgent:true},{botId:'bot-a'}]) expect(litePersonalJob(payload)).toBe(true);
        for (const payload of [{threadId:'chat'},{botId:'alma',threadId:'chat'},{}]) expect(litePersonalJob(payload)).toBe(false);
        for (const path of ['/api/personal/dispatch','/api/bots','/api/rooms/id','/api/groups/targets']) expect(litePersonalPath(path)).toBe(true);
        for (const path of ['/api/threads/old-bot-thread','/api/cron/jobs','/api/mobile-relay/status','/api/mcp-servers','/api/webhooks']) expect(litePersonalPath(path)).toBe(false);
        vi.stubEnv('ALMA_LITE','0');expect(litePersonalJob({botId:'bot-a'})).toBe(false);
    });

    it('allows an explicit upstream comparison without editing user settings', () => {
        vi.stubEnv('ALMA_LITE', '0');
        expect(liteEnabled()).toBe(false);
        expect(liteBundledSkillAllowed('memory-management', 'bundled')).toBe(true);
    });
});
