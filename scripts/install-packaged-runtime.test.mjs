import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { parse } from 'yaml';
import { runtimeLock, assertPortableTree } from './install-packaged-runtime.mjs';

test('physical runtime importer keeps exact root snapshots, including target Full whisper prebuild',()=>{
    const lock=parse(fs.readFileSync(new URL('../pnpm-lock.yaml',import.meta.url),'utf8'));
    const next=runtimeLock(lock,{'better-sqlite3':'12.2.0',ws:'8.18.3','@fugood/node-whisper-darwin-arm64':'1.1.3'});
    assert.equal(next.importers['.'].dependencies.ws.version,lock.importers['.'].dependencies.ws.version);
    assert.equal(next.importers['.'].dependencies['@fugood/node-whisper-darwin-arm64'].version,'1.1.3');
    assert.equal(next.importers['.'].devDependencies,undefined);
    assert.equal(next.snapshots,lock.snapshots);
    assert.throws(()=>runtimeLock(lock,{'better-sqlite3':'0.0.0'}),/not pinned uniquely/);
});

test('portable package rejects broken or global-store links; internal links remain',t=>{
    if(process.platform==='win32') {t.skip('requires symbolic link permissions');return;}
    const root=fs.mkdtempSync(path.join(os.tmpdir(),'alma-pnpm-portable-'));
    t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
    const nm=path.join(root,'node_modules');fs.mkdirSync(nm);
    fs.writeFileSync(path.join(nm,'a'),'a');
    fs.symlinkSync('a',path.join(nm,'internal'));
    assert.doesNotThrow(()=>assertPortableTree(nm));
    const alias = path.join(root,'alias');
    fs.symlinkSync('node_modules',alias,'dir');
    assert.doesNotThrow(()=>assertPortableTree(alias));
    fs.symlinkSync('missing',path.join(nm,'broken'));
    assert.throws(()=>assertPortableTree(nm));fs.unlinkSync(path.join(nm,'broken'));
    fs.writeFileSync(path.join(root,'external'),'outside');
    fs.symlinkSync('../external',path.join(nm,'global'));
    assert.throws(()=>assertPortableTree(nm),/escapes/);
    assert.throws(()=>assertPortableTree(alias),/escapes/);
});
