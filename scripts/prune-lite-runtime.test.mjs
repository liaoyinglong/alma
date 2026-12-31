import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { liteVendorTools, pruneLiteRuntime } from './prune-lite-runtime.mjs';

test('Lite excludes only the obsolete managed vendor tools', () => {
    assert.deepEqual(liteVendorTools('lite'), ['bun','rtk']);
    assert.deepEqual(liteVendorTools('full'), ['bun','uv','rtk','lark-cli']);
});

test('Lite prunes foreign native payloads and non-Node Jieba, retains actual target loaders', t => {
    const nm = fs.mkdtempSync(path.join(os.tmpdir(),'prune-lite-runtime-'));
    t.after(() => fs.rmSync(nm,{ recursive:true,force:true }));
    const keep = [
        'jieba-wasm/pkg/nodejs/jieba_rs_wasm_bg.wasm',
        'jieba-wasm/pkg/nodejs/jieba_rs_wasm.js',
        'node-pty/prebuilds/linux-x64/pty.node',
        'node-pty/prebuilds/future-layout/pty.node',
        'node-pty/third_party/conpty/1.23/win10-x64/LICENSE',
        'node-pty/third_party/conpty/1.23/future-layout/OpenConsole.exe',
        'bufferutil/prebuilds/linux-x64/bufferutil.node',
        'bufferutil/prebuilds/darwin-x64+arm64/NOTICE',
        'utf-8-validate/prebuilds/linux-x64/utf-8-validate.musl.node',
        'font-list/libs/darwin/index.js',
        'font-list/LICENSE',
        'better-sqlite3/build/Release/better_sqlite3.node',
        'better-sqlite3/lib/index.js',
        'other-package/important.js',
    ];
    const drop = [
        'jieba-wasm/pkg/web/jieba_rs_wasm_bg.wasm',
        'jieba-wasm/pkg/deno/jieba_rs_wasm_bg.wasm',
        'jieba-wasm/pkg/bundler/jieba_rs_wasm_bg.wasm',
        'node-pty/prebuilds/linux-arm64/pty.node',
        'node-pty/prebuilds/win32-x64/pty.pdb',
        'node-pty/prebuilds/darwin-x64+arm64/pty.node',
        'node-pty/prebuilds/linux-x64/debug.PDB',
        'node-pty/third_party/conpty/1.23/win10-x64/OpenConsole.exe',
        'node-pty/third_party/conpty/1.23/win10-arm64/conpty.dll',
        'bufferutil/prebuilds/darwin-x64+arm64/bufferutil.node',
        'utf-8-validate/prebuilds/win32-x64/utf-8-validate.node',
        'font-list/libs/darwin/fontlist',
        'font-list/libs/darwin/fontlist2',
        'better-sqlite3/deps/sqlite3/sqlite3.c',
        'better-sqlite3/src/binding.cpp',
        'better-sqlite3/build/Release/obj.target/file.o',
    ];
    for (const p of [...keep,...drop]) {
        const f = path.join(nm,p);
        fs.mkdirSync(path.dirname(f), {recursive:true});
        fs.writeFileSync(f,p);
    }
    pruneLiteRuntime(nm,'linux','x64');
    pruneLiteRuntime(nm,'linux','x64');
    for (const p of keep) assert.equal(fs.readFileSync(path.join(nm,p),'utf8'),p);
    for (const p of drop) assert.ok(!fs.existsSync(path.join(nm,p)), p);
});

test('Darwin universal prebuild includes arm64 and x64', t => {
    const nm = fs.mkdtempSync(path.join(os.tmpdir(),'prune-lite-mac-'));
    t.after(() => fs.rmSync(nm,{ recursive:true,force:true }));
    for (const p of ['jieba-wasm/pkg/nodejs/jieba_rs_wasm_bg.wasm','node-pty/prebuilds/darwin-x64+arm64/pty.node','node-pty/prebuilds/darwin-x64/pty.node','font-list/libs/darwin/fontlist','font-list/libs/darwin/fontlist2','bufferutil/prebuilds/darwin-x64+arm64/bufferutil.node']) {
        const f=path.join(nm,p); fs.mkdirSync(path.dirname(f),{recursive:true}); fs.writeFileSync(f,p);
    }
    pruneLiteRuntime(nm,'darwin','arm64');
    assert.ok(fs.existsSync(path.join(nm,'node-pty/prebuilds/darwin-x64+arm64/pty.node')));
    assert.ok(!fs.existsSync(path.join(nm,'node-pty/prebuilds/darwin-x64/pty.node')));
    assert.ok(fs.existsSync(path.join(nm,'font-list/libs/darwin/fontlist')));
    assert.ok(fs.existsSync(path.join(nm,'font-list/libs/darwin/fontlist2')));
    assert.ok(fs.existsSync(path.join(nm,'bufferutil/prebuilds/darwin-x64+arm64/bufferutil.node')));
});

test('Windows target ConPTY and optional WS accelerators remain, foreign architecture is omitted', t => {
    const nm = fs.mkdtempSync(path.join(os.tmpdir(),'prune-lite-windows-'));
    t.after(() => fs.rmSync(nm,{ recursive:true,force:true }));
    const keep = [
        'jieba-wasm/pkg/nodejs/jieba_rs_wasm_bg.wasm',
        'node-pty/third_party/conpty/1.23/win10-x64/OpenConsole.exe',
        'node-pty/third_party/conpty/1.23/win10-x64/conpty.dll',
        'node-pty/build/Release/conpty/conpty.dll',
        'utf-8-validate/prebuilds/win32-x64/utf-8-validate.node',
    ];
    const drop = [
        'node-pty/third_party/conpty/1.23/win10-arm64/conpty.dll',
        'utf-8-validate/prebuilds/win32-ia32/utf-8-validate.node',
        'font-list/libs/darwin/fontlist',
    ];
    for (const p of [...keep,...drop]) {
        const f=path.join(nm,p); fs.mkdirSync(path.dirname(f), {recursive:true}); fs.writeFileSync(f,p);
    }
    pruneLiteRuntime(nm,'win32','x64');
    for (const p of keep) assert.equal(fs.readFileSync(path.join(nm,p),'utf8'),p);
    for (const p of drop) assert.ok(!fs.existsSync(path.join(nm,p)), p);
});
