import excludedSkills from '../server-go/internal/liteprofile/excluded-skills.json';
import express from 'express';
import { once } from 'node:events';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { liteEnabled, liteBrowserPath, liteManagedComputerUse, liteComputerUsePath, liteBundledSkillAllowed, liteCollaborationPath, liteProductGate, liteVoicePath, liteChannelPath, litePersonalPath, litePersonalJob, liteHerdrPath, liteMemoryActivityPath, litePackagingFeaturePath, liteDisabledBuiltin } from './lite-profile';

afterEach(() => vi.unstubAllEnvs());

describe('Lite runtime profile', () => {
    it('gates removed physical runtimes without affecting generic files or Relay', () => {
        for (const mode of ['0','1']) {
            vi.stubEnv('ALMA_LITE',mode);
            for (const p of ['/api/local-embeddings/models','/api/presentations/preview','/__alma_go/local-embeddings']) expect(litePackagingFeaturePath(p)).toBe(mode==='1');
            for (const p of ['/api/threads','/api/attachments','/api/files','/api/presentations-other','/ws/screen']) expect(litePackagingFeaturePath(p)).toBe(false);
            expect(liteDisabledBuiltin('PresentationRender')).toBe(mode==='1');
            expect(liteDisabledBuiltin('Read')).toBe(false);
        }
    });
    it('defaults to Lite and keeps core, user and project skills available', () => {
        vi.stubEnv('ALMA_LITE', undefined);
        expect(liteEnabled()).toBe(true);
        for (const name of excludedSkills) {
            expect(liteBundledSkillAllowed(name, 'bundled')).toBe(false);
            expect(liteBundledSkillAllowed(name, 'project')).toBe(true);
            expect(liteBundledSkillAllowed(name, 'personal')).toBe(true);
        }
        for (const name of ['alma-guide','programmatic-tools','references','system-info','todo','web-fetch','web-search','scheduler']) {
            expect(liteBundledSkillAllowed(name, 'bundled')).toBe(true);
        }
    });

    it('separates agent browser automation from ordinary WebFetch, previews and phone screen', () => {
        for (const mode of ['0', '1']) {
            vi.stubEnv('ALMA_LITE', mode);
            for (const p of ['/api/iab/cua','/api/iab/eval']) expect(liteBrowserPath(p)).toBe(mode === '1');
            expect(liteDisabledBuiltin('BrowserOpen')).toBe(mode === '1');
            expect(liteDisabledBuiltin('ChromeRelayReadDom')).toBe(false);
            expect(liteBundledSkillAllowed('chrome-relay','bundled')).toBe(mode === '1');
            expect(liteBundledSkillAllowed('chrome-relay','personal')).toBe(true);
            for (const p of ['/api/chrome-relay/guide','/ws/browser-relay','/ws/chrome','/api/browser-relay/config','/__alma_go/chrome-relay-node','/ws/screen','/api/iab/fetch','/api/iab/navigate','/api/iab/rebuild','/api/herdr/open-url','/api/mobile-relay/status']) expect(liteBrowserPath(p)).toBe(false);
        }
    });

    it('recognizes only the shipped stdio helper, independent of its configured name', () => {
        for (const mode of ['1', '0']) {
            vi.stubEnv('ALMA_LITE', mode);
            for (const file of ['/old/app/cli/alma-computer-use-mcp.mjs', String.raw`C:\Alma\cli\alma-computer-use-mcp.mjs`]) {
                expect(liteManagedComputerUse({command: 'node', args: [file]})).toBe(mode === '1');
            }
            expect(liteManagedComputerUse({command: 'node', args: ['my-alma-computer-use-mcp.mjs']})).toBe(false);
            expect(liteManagedComputerUse({url: 'https://example.invalid/mcp'})).toBe(false);
            expect(liteComputerUsePath('/api/pip/computer-use-activity')).toBe(mode === '1');
            expect(liteComputerUsePath('/ws/screen')).toBe(false);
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
            expect((await fetch(url + '/api/computer-use/ping')).status).toBe(404);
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
            for (const path of ['/api/herdr/launch','/api/herdr/agents','/api/herdr/setup/install','/api/herdr/rpc','/api/herdr/handoff','/api/herdr/failover-candidates','/ws/herdr']) {
                expect(liteHerdrPath(path)).toBe(true);
                expect((await fetch(url + path)).status).toBe(404);
            }
            for (const path of ['/api/herdr-remote/token/id/api/health','/api/alma-remote/token/id/api/threads','/api/herdr/computers','/api/herdr/open-url','/api/herdr/file','/ws/screen','/ws/iab/example','/api/mobile-relay/status']) expect((await fetch(url + path)).status).toBe(204);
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

    it('blocks memory and screen recorder APIs without fencing normal chat or MCP clients', async () => {
        const app = express();
        app.use(liteProductGate);
        app.use((_req, res) => res.status(204).end());
        const server = app.listen(0, '127.0.0.1');
        await new Promise<void>(resolve => server.once('listening', resolve));
        try {
            const url = 'http://127.0.0.1:' + (server.address() as import('node:net').AddressInfo).port;
            for (const mode of ['0','1']) {
                vi.stubEnv('ALMA_LITE',mode);
                for(const path of ['/api/memories','/api/memories/sleep/run','/api/activity-recorder/config','/api/tool-model/memory','/ws/memory','/__alma_go/activity/control','/__alma_go/activity-node']) {
                    expect(liteMemoryActivityPath(path)).toBe(mode === '1');
                    expect((await fetch(url+path,{method:'POST'})).status).toBe(mode === '1' ? 404 : 204);
                }
                for(const path of ['/api/threads','/api/mcp-servers','/api/mobile-relay/status','/ws/screen','/api/herdr/file','/api/tool-model','/api/references/search']) {
                    expect(liteMemoryActivityPath(path)).toBe(false);
                    expect((await fetch(url+path)).status).toBe(204);
                }
            }
        } finally { await new Promise<void>((resolve,reject) => server.close(err => err ? reject(err) : resolve())); }
    });

    it('allows an explicit upstream comparison without editing user settings', () => {
        vi.stubEnv('ALMA_LITE', '0');
        expect(liteEnabled()).toBe(false);
        expect(liteBundledSkillAllowed('memory-management', 'bundled')).toBe(true);
    });
});
