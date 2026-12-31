import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { spawnSync } from 'node:child_process';
import { packageProfile, stageProfileResources } from './stage-profile-resources.mjs';
const repo = fileURLToPath(new URL('..', import.meta.url));
const excluded = JSON.parse(fs.readFileSync(path.join(repo, 'server-go/internal/liteprofile/excluded-skills.json')));
const list = p => fs.readdirSync(p).sort();
const all = list(path.join(repo, 'electron/skills/bundled'));
const optional = JSON.parse(fs.readFileSync(path.join(repo, 'server-go/internal/liteprofile/optional-skills.json')));
const liteOnly = JSON.parse(fs.readFileSync(path.join(repo, 'server-go/internal/liteprofile/lite-only-skills.json')));
const core = ['alma-guide','chrome-relay','programmatic-tools','references','system-info','todo','web-fetch','web-search'];
const fullNames = all.filter(n => !liteOnly.includes(n));
const retained = [...core, ...optional].sort();
assert.deepEqual([...retained,...excluded].sort(), all);
for (const product of ['server', 'desktop']) test(product + ' stages the real resources for both physical profiles', t => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'alma-pack-resource-'));
    t.after(() => fs.rmSync(root, { recursive: true, force: true }));
    for (const profile of ['full', 'lite']) {
        const dest = path.join(root, profile);
        stageProfileResources(repo, dest, product, profile);
        const has = p => fs.existsSync(path.join(dest, p));
        const full = profile === 'full';
        assert.equal(fs.readFileSync(path.join(dest, 'ALMA_BUILD_PROFILE'), 'utf8').trim(), profile);
        assert.deepEqual(list(path.join(dest, 'bundled-skills')), full ? fullNames : retained);
        for (const name of excluded) assert.ok(all.includes(name), 'obsolete exclusion ' + name);
        for (const name of full ? fullNames : retained) {
            assert.deepEqual(fs.readFileSync(path.join(dest, 'bundled-skills', name, 'SKILL.md')), fs.readFileSync(path.join(repo, 'electron/skills/bundled', name, 'SKILL.md')));
        }
        assert.ok(has('cli/alma'));
        assert.ok(has('chrome-extension/manifest.json'));
        assert.deepEqual(list(path.join(dest, 'chrome-extension')), list(path.join(repo,'electron/chrome-extension')));
        assert.ok(!has('chrome-extension/config.json'));
        assert.equal(has('tts/main.py'), full);
        assert.equal(has('AppIcons/alma.png'), product === 'desktop');
        assert.equal(has('cli/tui.mjs'), product === 'desktop' && full && fs.existsSync(path.join(repo, 'bin/tui.mjs')));
        assert.equal(has('cli/alma-computer-use-mcp.mjs'), product === 'desktop' && full && fs.existsSync(path.join(repo, 'bin/alma-computer-use-mcp.mjs')));
        assert.throws(() => stageProfileResources(repo, dest, product, 'lite'), /stale/);
    }
    const audit = () => spawnSync('python3', [path.join(repo,'scripts/audit-package-profile.py'),product,path.join(root,'full'),path.join(root,'lite'),path.join(root,'report'),'--resources-only'],{encoding:'utf8'});
    const result = audit();
    assert.equal(result.status,0,result.stderr);
    const comparison = JSON.parse(fs.readFileSync(path.join(root,'report','comparison.json')));
    assert.deepEqual(comparison.profiles.full.skill_names,fullNames);
    assert.deepEqual(comparison.profiles.lite.skill_names,retained);
    // Missing retained body and unexpected excluded skill must fail the real
    // package audit, even when the directory is present.
    const body = path.join(root,'lite','bundled-skills','references','SKILL.md');
    const content = fs.readFileSync(body);
    fs.writeFileSync(body,'wrong skill body');
    const broken=audit();
    assert.notEqual(broken.status,0);
    assert.match(broken.stderr,/Wrong lite skill payload/);
    fs.writeFileSync(body,content);
    fs.cpSync(path.join(root,'full','bundled-skills','thread-management'),path.join(root,'lite','bundled-skills','thread-management'),{recursive:true});
    const leaked=audit();
    assert.notEqual(leaked.status,0);
    assert.match(leaked.stderr,/Wrong lite skill inventory/);
});
test('invalid profiles never fall back to a bigger build', () => assert.throws(() => packageProfile('lire'), /lite or full/));

test('existing Full TUI bundle is never staged into Lite', t => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'alma-optional-clients-'));
    t.after(() => fs.rmSync(root, { recursive: true, force: true }));
    const fixture = path.join(root, 'repo');
    for (const p of ['electron/skills/bundled', 'electron/tts', 'electron/chrome-extension', 'bin']) {
        fs.mkdirSync(path.join(fixture, p), { recursive: true });
    }
    fs.writeFileSync(path.join(fixture, 'bin/alma'), 'shared CLI');
    fs.writeFileSync(path.join(fixture, 'bin/tui.mjs'), 'stale Full output');
    for (const profile of ['full','lite']) {
        const dest = path.join(root, profile);
        stageProfileResources(fixture, dest, 'desktop', profile);
        assert.equal(fs.existsSync(path.join(dest, 'cli/tui.mjs')), profile === 'full');
        assert.ok(fs.existsSync(path.join(dest, 'cli/alma')));
    }
});

    test('paired config is never copied from a development folder', t => {
        const root=fs.mkdtempSync(path.join(os.tmpdir(),'alma-paired-fixture-'));
        t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
        for (const name of ['electron/skills/bundled','electron/tts','electron/chrome-extension','bin']) fs.mkdirSync(path.join(root,name),{recursive:true});
        fs.writeFileSync(path.join(root,'bin/alma'),'fixture');
        fs.writeFileSync(path.join(root,'electron/chrome-extension/config.json'),'{}');
        for(const profile of ['full','lite']) assert.throws(()=>stageProfileResources(root,path.join(root,profile),'server',profile),/paired extension config/);
    });
