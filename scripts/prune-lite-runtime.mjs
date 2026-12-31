// Only called for a freshly staged Lite runtime, never the checkout's own
// node_modules, the user's project environment or Full's optional inputs.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

export function liteVendorTools(profile) {
    return profile === 'lite' ? ['bun', 'rtk'] : ['bun', 'uv', 'rtk', 'lark-cli'];
}

export function pruneLiteRuntime(nodeModules, platform, arch) {
    const exists = fs.existsSync;
    const rm = p => fs.rmSync(p, { recursive: true, force: true });
    const children = p => exists(p) ? fs.readdirSync(p, { withFileTypes: true }) : [];

    // Node 22/24 resolves jieba-wasm's "node" conditional export for both
    // require() and ESM import; the browser/deno/bundler builds are not used
    // by the Node server. Do not drop the Node WASM dictionary (Chinese FTS).
    const jieba = path.join(nodeModules, 'jieba-wasm', 'pkg');
    if (exists(path.join(jieba, 'nodejs', 'jieba_rs_wasm_bg.wasm'))) {
        for (const variant of ['web', 'deno', 'bundler']) rm(path.join(jieba, variant));
    } else {
        throw new Error('Lite runtime missing jieba Node WASM');
    }

    // Match the desktop packager's native pruning: remove only understood
    // foreign prebuild directories, preserving the target and unknown layout.
    const pty = path.join(nodeModules, 'node-pty');
    const prebuilds = path.join(pty, 'prebuilds');
    for (const entry of children(prebuilds)) {
        if (!entry.isDirectory()) continue;
        const m = /^(darwin|linux|win32)-((?:x64|arm64|ia32)(?:\+(?:x64|arm64|ia32))*)$/.exec(entry.name);
        if (m && (m[1] !== platform || !m[2].split('+').includes(arch))) rm(path.join(prebuilds, entry.name));
    }
    const dropPdb = dir => {
        for (const entry of children(dir)) {
            const name = path.join(dir, entry.name);
            if (entry.isDirectory()) dropPdb(name);
            else if (/\.pdb$/i.test(entry.name)) rm(name);
        }
    };
    dropPdb(pty);

    // Upstream node-pty postinstall uses third_party/conpty only on Windows,
    // from win10-<target arch>. Keep the target Windows payload and any
    // metadata/licenses, not PE binaries that could never load on this host.
    const conpty = path.join(pty, 'third_party', 'conpty');
    for (const version of children(conpty)) {
        if (!version.isDirectory()) continue;
        for (const entry of children(path.join(conpty, version.name))) {
            if (!entry.isDirectory()) continue;
            const m = /^win10-(x64|arm64|ia32)$/.exec(entry.name);
            if (!m || (platform === 'win32' && m[1] === arch)) continue;
            const dir = path.join(conpty, version.name, entry.name);
            for (const binary of ['OpenConsole.exe', 'conpty.dll']) rm(path.join(dir, binary));
        }
    }

    // Native WebSocket accelerators use node-gyp-build's platform+arch
    // prebuild selector. Keep the target's glibc/musl variants and any
    // unknown layout. Only known native binaries are trimmed.
    for (const pkg of ['bufferutil', 'utf-8-validate']) {
        const prebuilds = path.join(nodeModules, pkg, 'prebuilds');
        for (const entry of children(prebuilds)) {
            if (!entry.isDirectory()) continue;
            const m = /^(darwin|linux|win32)-((?:x64|arm64|ia32)(?:\+(?:x64|arm64|ia32))*)$/.exec(entry.name);
            if (!m || (m[1] === platform && m[2].split('+').includes(arch))) continue;
            for (const file of children(path.join(prebuilds, entry.name))) {
                if (file.isFile() && file.name.endsWith('.node')) rm(path.join(prebuilds, entry.name, file.name));
            }
        }
    }

    // font-list loads the native helper only in its Darwin branch; Linux
    // uses fc-list and Windows its host font lookup. Keep source, metadata
    // and the bundled license. Do not touch the application's own fonts.
    if (platform !== 'darwin') {
        const darwin = path.join(nodeModules, 'font-list', 'libs', 'darwin');
        for (const binary of ['fontlist', 'fontlist2']) rm(path.join(darwin, binary));
    }

    // Keep compiled native addon and JS loader. A missing addon must not be
    // hidden by claiming a successful trim.
    const sqlite = path.join(nodeModules, 'better-sqlite3');
    const built = path.join(sqlite, 'build');
    const addon = path.join(built, 'Release', 'better_sqlite3.node');
    if (exists(addon)) {
        rm(path.join(sqlite, 'deps'));
        rm(path.join(sqlite, 'src'));
        const trimBuild = dir => {
            for (const entry of children(dir)) {
                const name = path.join(dir, entry.name);
                if (entry.isDirectory()) trimBuild(name);
                else if (name !== addon) rm(name);
            }
        };
        trimBuild(built);
    }
}

// Invoked with the *bundled* native Node after pruning, not the host's
// dependency resolution. Show that Jieba's Node WASM and SQLite FTS work.
export function checkChineseFTS(nodeModules) {
    const require = createRequire(path.resolve(nodeModules, '..', 'package.json'));
    const { cut } = require('jieba-wasm');
    const Database = require('better-sqlite3');
    const db = new Database(':memory:');
    try {
        db.exec('CREATE VIRTUAL TABLE messages USING fts5(body)');
        const words = text => cut(text, true).join(' ');
        db.prepare('INSERT INTO messages(body) VALUES (?)').run(words('深圳天气很好，计划明天出发'));
        if (db.prepare('SELECT count(*) AS n FROM messages WHERE body MATCH ?').get(words('深圳')).n !== 1) {
            throw new Error('Chinese FTS regression in packaged Lite runtime');
        }
    } finally {
        db.close();
    }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
    const [mode, nodeModules, platform, arch] = process.argv.slice(2);
    if (mode === 'prune') pruneLiteRuntime(nodeModules, platform, arch);
    else if (mode === 'check') checkChineseFTS(nodeModules);
    else throw new Error('Expected prune or check');
}
