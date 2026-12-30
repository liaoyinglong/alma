import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { afterAll, describe, expect, it, vi } from 'vitest';

const home = fs.mkdtempSync(path.join(os.tmpdir(), 'alma-lite-skills-'));
vi.mock('../headless/electron-shim', () => ({ app: { getPath: () => home, getAppPath: () => home, isPackaged: false } }));
vi.mock('../remote/remoteHostService', () => ({ resolveHostIdForPath: () => undefined }));
// Exercise the real skill loader and real tool execute function. These
// boundaries require no live workspace or database/provider.
vi.mock('../projectCard', () => ({ checkSkillAgainstBoundary: () => null }));
vi.mock('../tools/toolHooks', () => ({ toolHooksContext: { getContext: () => ({ threadId: 'fixture' }) } }));
vi.mock('../tools/utils', () => ({ getWorkspaceHostId: () => undefined }));
vi.mock('../skills/manualSkills', () => ({ userNamedSkill: () => false }));
vi.mock('../tools/nativeTool', () => ({ tagNativeTool: () => {} }));

const { skillsManager } = await import('./skillsManager');
const { skillTool } = await import('../tools/skill');
const runSkill = (skill: string) => (skillTool as unknown as { execute: (a: { skill: string }, b: unknown) => Promise<string> }).execute({ skill }, { toolCallId: 'fixture', messages: [] });
const removed = ['browser','computer-use','google-drive','image-gen','notebook','plan-mode','relay-setup','skill-hub','skill-search'];

afterAll(() => {
    vi.unstubAllEnvs();
    fs.rmSync(home, { recursive: true, force: true });
});

describe('Lite bundled skill catalog and execution', () => {
    it('does not expose disabled bundled bodies or let them shadow independently installed skills', async () => {
        vi.stubEnv('ALMA_LITE','0');
        const full = await skillsManager.loadSkills();
        const fullBundled = full.filter(s => s.source === 'bundled');
        expect(fullBundled).toHaveLength(52);
        const oldIds = new Map(fullBundled.map(s => [s.name,s.id]));
        for (const name of removed) expect(oldIds.has(name)).toBe(true);
        expect(skillsManager.getAlwaysInjectSkills().map(s => s.name)).toContain('image-gen');
        expect(await runSkill('image-gen')).toContain('# Skill: image-gen');

        vi.stubEnv('ALMA_LITE','1');
        // Profile is part of the cache key; no manual refresh is needed.
        const lite = await skillsManager.loadSkills();
        expect(lite.filter(s => s.source === 'bundled')).toHaveLength(29);
        expect(skillsManager.getAlwaysInjectSkills().map(s => s.name)).not.toContain('image-gen');
        for (const name of removed) {
            expect(lite.some(s => s.name === name && s.source === 'bundled')).toBe(false);
            expect(await runSkill(name)).toContain('not found');
            expect(await runSkill(oldIds.get(name)!)).toContain('not found');
        }
        const text = skillsManager.buildSkillsContext();
        expect(text).toContain('"web-search"');
        expect(text).toContain('"web-fetch"');
        expect(text).not.toMatch(/^- "image-gen":/m);

        const copy = path.join(home,'.config','alma','skills','browser','SKILL.md');
        const project = path.join(home,'workspace','.alma','skills','plan-mode','SKILL.md');
        for (const [file,name,body] of [[copy,'browser','USER BROWSER BODY'],[project,'plan-mode','PROJECT PLAN BODY']]) {
            fs.mkdirSync(path.dirname(file), { recursive: true });
            fs.writeFileSync(file, `---\nname: ${name}\ndescription: locally authored\n---\n${body}\n`);
        }
        await skillsManager.refresh(path.join(home,'workspace'));
        expect(skillsManager.getSkillByName('browser')?.source).toBe('personal');
        expect(skillsManager.getSkillByName('plan-mode')?.source).toBe('project');
        expect(await runSkill('browser')).toContain('USER BROWSER BODY');
        expect(await runSkill('plan-mode')).toContain('PROJECT PLAN BODY');
        expect(await runSkill(oldIds.get('browser')!)).toContain('not found');

        vi.stubEnv('ALMA_LITE','0');
        await skillsManager.loadSkills();
        expect(skillsManager.getSkillByName('image-gen')?.source).toBe('bundled');
        expect(fs.readFileSync(copy,'utf8')).toContain('USER BROWSER BODY');
        expect(fs.readFileSync(project,'utf8')).toContain('PROJECT PLAN BODY');
    });
});
