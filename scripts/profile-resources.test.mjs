import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { packageProfile, stageProfileResources } from './stage-profile-resources.mjs';
const repo = fileURLToPath(new URL('..', import.meta.url));
const excluded = JSON.parse(fs.readFileSync(path.join(repo, 'server-go/internal/liteprofile/excluded-skills.json')));
const list = p => fs.readdirSync(p).sort();
const all = list(path.join(repo, 'electron/skills/bundled'));
for (const product of ['server', 'desktop']) test(product + ' stages the real resources for both physical profiles', t => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'alma-pack-resource-'));
    t.after(() => fs.rmSync(root, { recursive: true, force: true }));
    for (const profile of ['full', 'lite']) {
        const dest = path.join(root, profile);
        stageProfileResources(repo, dest, product, profile);
        const has = p => fs.existsSync(path.join(dest, p));
        const full = profile === 'full';
        assert.equal(fs.readFileSync(path.join(dest, 'ALMA_BUILD_PROFILE'), 'utf8').trim(), profile);
        assert.deepEqual(list(path.join(dest, 'bundled-skills')), all.filter(n => full || !excluded.includes(n)));
        for (const name of excluded) assert.ok(all.includes(name), 'obsolete exclusion ' + name);
        for (const name of ['web-fetch', 'web-search', 'send-file', 'references', 'thread-management', 'artifact-sidebar']) {
            assert.deepEqual(fs.readFileSync(path.join(dest, 'bundled-skills', name, 'SKILL.md')), fs.readFileSync(path.join(repo, 'electron/skills/bundled', name, 'SKILL.md')));
        }
        assert.ok(has('cli/alma'));
        assert.equal(has('chrome-extension/manifest.json'), full);
        assert.equal(has('tts/main.py'), full);
        assert.equal(has('AppIcons/alma.png'), product === 'desktop');
        assert.equal(has('cli/alma-computer-use-mcp.mjs'), product === 'desktop' && full && fs.existsSync(path.join(repo, 'bin/alma-computer-use-mcp.mjs')));
        assert.throws(() => stageProfileResources(repo, dest, product, 'lite'), /stale/);
    }
});
test('invalid profiles never fall back to a bigger build', () => assert.throws(() => packageProfile('lire'), /lite or full/));
