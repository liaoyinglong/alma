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

const { ALMA_MANAGED_SKILL_MARKER, liteLegacyBundledSkillDigest, liteLegacyBundledSkillCopy } = await import('../lite-profile');
const { skillsManager, compactSkillPath } = await import('./skillsManager');
const { skillTool } = await import('../tools/skill');
const runSkill = (skill: string) => (skillTool as unknown as { execute: (a: { skill: string }, b: unknown) => Promise<string> }).execute({ skill }, { toolCallId: 'fixture', messages: [] });
const removed = ['browser','computer-use','google-drive','image-gen','inbox','notebook','plan-mode','relay-setup','skill-hub','skill-search'];

afterAll(() => {
    vi.unstubAllEnvs();
    fs.rmSync(home, { recursive: true, force: true });
});

it('uses exact POSIX roots, Windows drives and UNC shares independent of the local host OS', () => {
    expect(compactSkillPath('/remote/a b/folder')).toEqual({root:'/remote/a b',relative:'folder/SKILL.md'});
    expect(compactSkillPath(String.raw`C:\Users\a b\folder`)).toEqual({root:String.raw`C:\Users\a b`,relative:String.raw`folder\SKILL.md`});
    expect(compactSkillPath(String.raw`\\server\share\a b`)).toEqual({root:String.raw`\\server\share`+String.fromCharCode(92),relative:String.raw`a b\SKILL.md`});
});

describe('Lite bundled skill catalog and execution', () => {
    it('does not expose disabled bundled bodies or let them shadow independently installed skills', async () => {
        vi.stubEnv('ALMA_LITE','0');
        const full = await skillsManager.loadSkills();
        const fullBundled = full.filter(s => s.source === 'bundled');
        expect(fullBundled).toHaveLength(53);
        const oldIds = new Map(fullBundled.map(s => [s.name,s.id]));
        expect(oldIds.has('chrome-relay')).toBe(false);
        for (const name of removed) expect(oldIds.has(name)).toBe(true);
        expect(skillsManager.getAlwaysInjectSkills().map(s => s.name)).toContain('image-gen');
        expect(await runSkill('image-gen')).toContain('# Skill: image-gen');

        vi.stubEnv('ALMA_LITE','1');
        // Profile is part of the cache key; no manual refresh is needed.
        const lite = await skillsManager.loadSkills();
        expect(lite.filter(s => s.source === 'bundled')).toHaveLength(13);
        expect(lite.some(s => s.name === 'chrome-relay' && s.source === 'bundled')).toBe(true);
        expect(skillsManager.getAlwaysInjectSkills().map(s => s.name)).not.toContain('image-gen');
        for (const name of removed) {
            expect(lite.some(s => s.name === name && s.source === 'bundled')).toBe(false);
            expect(await runSkill(name)).toContain('not found');
            expect(await runSkill(oldIds.get(name)!)).toContain('not found');
        }
        // Former Alma installations copied the bundled skills into ACP
        // agents' folders. The display name may differ from the folder.
        const oldLead=path.join(home,'.claude','skills','alma-lead','SKILL.md');
        const oldMemory=path.join(home,'.agents','skills','memory-management','SKILL.md');
        const legacyVoice=path.join(home,'.config','alma','skills','voice','SKILL.md');
        const independent=path.join(home,'.codex','skills','reactions','SKILL.md');
        const put=(file:string,body:string)=>{fs.mkdirSync(path.dirname(file),{recursive:true});fs.writeFileSync(file,body)};
        put(oldLead,`---\nname: lead\ndescription: old managed export\n---\n${ALMA_MANAGED_SKILL_MARKER}\nLEAD FIXTURE\n`);
        put(oldMemory,`---\nname: memory-management\ndescription: old managed export\n---\n${ALMA_MANAGED_SKILL_MARKER}\nMEMORY FIXTURE\n`);
        const voice=fullBundled.find(s=>s.name==='voice')!;
        const board=fullBundled.find(s=>s.name==='board')!;
        const legacyBoard=path.join(home,'.config','alma','skills','board','SKILL.md');
        const priorBoardHash='abefe7d7ffbbf38e1c90d7c35ea18128b06f8a165460f369b8add06cf07c8b54';
        expect(liteLegacyBundledSkillDigest('board',priorBoardHash)).toBe(true);
        expect(liteLegacyBundledSkillCopy('board',board.fullContent)).toBe(true);
        expect(liteLegacyBundledSkillCopy('board',board.fullContent+'\ncustom edit')).toBe(false);
        expect(liteLegacyBundledSkillDigest('voice',priorBoardHash)).toBe(false);
        put(legacyVoice,voice.fullContent);
        put(legacyBoard,board.fullContent);
        put(independent,'---\nname: reactions\ndescription: my own independent skill\n---\nUSER REACTIONS\n');
        await skillsManager.goSkillsEnv(); // old migration must not delete
        const imported=await skillsManager.refresh();
        expect(imported.some(s=>['lead','memory-management','voice','board'].includes(s.name))).toBe(false);
        expect(await runSkill('lead')).toContain('not found');
        expect(await runSkill('voice')).toContain('not found');
        expect(await runSkill('reactions')).toContain('USER REACTIONS');
        for(const file of [oldLead,oldMemory,legacyVoice,legacyBoard,independent]) expect(fs.existsSync(file)).toBe(true);
        const defaults = skillsManager.getEnabledSkills().filter(s => s.source === 'bundled').map(s => s.name).sort();
        expect(defaults).toEqual(['alma-guide','chrome-relay','programmatic-tools','references','system-info','todo','web-fetch','web-search']);
        const optional = lite.find(s => s.name === 'scheduler')!;
        const saved = new Map<string,any>();
        skillsManager.setDBCallbacks(async()=>Array.from(saved.values()),async state=>{saved.set(state.id,state)});
        await skillsManager.refresh();
        expect(saved.size).toBe(0);
        expect(optional.enabled).toBe(false);
        expect(optional.enabledExplicit).toBe(false);
        await skillsManager.updateSkillEnabled(optional.id,true);
        expect(skillsManager.buildSkillsContext()).toContain('"scheduler"');
        await skillsManager.refresh();
        expect(skillsManager.getSkillByName("scheduler")?.enabled).toBe(true);
        expect(skillsManager.getSkillByName("scheduler")?.enabledExplicit).toBe(true);
        await skillsManager.updateSkillEnabled(optional.id,false);
        const text = skillsManager.buildSkillsContext();
        expect(text).toContain('"web-search"');
        expect(text).toContain('"web-fetch"');
        expect(text).not.toMatch(/^- "image-gen":/m);
        const acpText = skillsManager.buildSkillsContext(undefined,{withPaths:true,brief:true});
        expect(acpText).toContain('Root (bundled): ');
        expect(acpText.match(/Root \(bundled\):/g)).toHaveLength(1);
        expect(acpText).toContain(JSON.stringify(path.join('references','SKILL.md')));
        expect(acpText).not.toContain('artifact-sidebar');
        expect(acpText).not.toContain('scheduler');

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
        const paths = skillsManager.buildSkillsContext(undefined,{withPaths:true,brief:true});
        expect(paths).toContain('Root (personal): '+JSON.stringify(path.dirname(path.dirname(copy))));
        expect(paths).toContain('Root (project): '+JSON.stringify(path.dirname(path.dirname(project))));
        expect(paths).toContain(JSON.stringify(path.join('browser','SKILL.md')));
        expect(paths).toContain(JSON.stringify(path.join('plan-mode','SKILL.md')));
        expect(await runSkill(oldIds.get('browser')!)).toContain('not found');

        vi.stubEnv('ALMA_LITE','0');
        await skillsManager.loadSkills();
        expect(skillsManager.getSkillByName('image-gen')?.source).toBe('bundled');
        expect(fs.readFileSync(copy,'utf8')).toContain('USER BROWSER BODY');
        expect(fs.readFileSync(project,'utf8')).toContain('PROJECT PLAN BODY');
    });
});
