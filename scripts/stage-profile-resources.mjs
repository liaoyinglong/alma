// Shared by the standalone and native packagers. Only touches a freshly staged
// build directory. Never reads the user's data, settings or installed skills.
import * as fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const excluded = new Set(JSON.parse(fs.readFileSync(new URL('../server-go/internal/liteprofile/excluded-skills.json', import.meta.url), 'utf8')));
const liteOnly = new Set(JSON.parse(fs.readFileSync(new URL('../server-go/internal/liteprofile/lite-only-skills.json', import.meta.url), 'utf8')));

export function packageProfile(profile = process.env.ALMA_BUILD_PROFILE || 'full') {
    if (profile !== 'lite' && profile !== 'full') throw Error('ALMA_BUILD_PROFILE must be lite or full');
    return profile;
}

export function stageProfileResources(repo, dest, product, rawProfile) {
    const profile = packageProfile(rawProfile);
    if (!['server', 'desktop'].includes(product)) throw Error('Expected server or desktop');
    // Both callers start a fresh stage. Refuse reused/stale resources rather
    // than leaving files from a previous Full build in a Lite archive.
    for (const key of ['bundled-skills', 'tts', 'chrome-extension', 'cli', 'AppIcons', 'web', 'ALMA_BUILD_PROFILE']) {
        if (fs.existsSync(path.join(dest, key))) throw Error('Refusing stale profile resource: ' + key);
    }
    const copy = (from, to) => {
        fs.mkdirSync(path.join(dest, path.dirname(to)), { recursive: true });
        fs.cpSync(path.join(repo, from), path.join(dest, to), { recursive: true, dereference: true, preserveTimestamps: true });
    };
    const skills = 'electron/skills/bundled';
    for (const entry of fs.readdirSync(path.join(repo, skills)).sort()) {
        if (profile === 'lite' ? excluded.has(entry) : liteOnly.has(entry)) continue;
        copy(path.join(skills, entry), path.join('bundled-skills', entry));
    }
    copy('bin/alma', 'cli/alma');
    if (fs.existsSync(path.join(repo,'electron/chrome-extension/config.json'))) throw Error('Refusing to package a paired extension config.json');
    copy('electron/chrome-extension', 'chrome-extension');
    if (profile === 'full') copy('electron/tts', 'tts');
    if (product === 'desktop') {
        if (profile === 'full' && fs.existsSync(path.join(repo, 'bin/tui.mjs'))) copy('bin/tui.mjs', 'cli/tui.mjs');
        if (profile === 'full' && fs.existsSync(path.join(repo, 'bin/alma-computer-use-mcp.mjs'))) {
            copy('bin/alma-computer-use-mcp.mjs', 'cli/alma-computer-use-mcp.mjs');
        }
        if (fs.existsSync(path.join(repo, 'public/AppIcons'))) copy('public/AppIcons', 'AppIcons');
    }
    fs.writeFileSync(path.join(dest, 'ALMA_BUILD_PROFILE'), profile + '\n');
}
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
    stageProfileResources(...process.argv.slice(2));
}
