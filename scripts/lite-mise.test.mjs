// Run explicitly with mise on PATH. Real mise/production wrappers, fake builders;
// this test must never launch an installed client, bind a port or touch user data.
import assert from 'node:assert/strict';
import test from 'node:test';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const read = name => fs.readFileSync(path.join(root, name), 'utf8');
const fullOutputs = [...read('scripts/server-workers.ts').matchAll(/outfile:\s*'(bin\/[\w.]+)'/g)].map(m => m[1]);
const outputs = [...read('scripts/server-workers.ts').matchAll(/outfile:\s*'(bin\/[\w.]+)',\s*lite:\s*true/g)].map(m => m[1]);

test('all server/worker files are declared outputs (not a wildcard)', () => {
  assert.equal(fullOutputs.length, 7);
  assert.equal(outputs.length, 2);
  const config = read('mise.toml').split('[tasks."lite:server"]')[1];
  const files = config.match(/outputs\s*=\s*\[([^\]]+)\]/)[1];
  assert.deepEqual([...files.matchAll(/"([^"]+)"/g)].map(m => m[1]).sort(), ['bin/server.mjs', ...outputs].sort());
});

test('mise respects Lite bundle freshness, CLI flags, and the uncached packaging step', t => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'd-alma-mise-test-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const put = (name, data) => {
    const f = path.join(dir, name);
    fs.mkdirSync(path.dirname(f), { recursive: true });
    fs.writeFileSync(f, data);
  };
  for (const f of ['mise.toml', 'scripts/dev-lite.mjs', 'scripts/build-lite.mjs', 'scripts/lite-build-inputs.mjs', 'scripts/fix-node-pty.mjs']) put(f, read(f));
  for (const pkg of ['esbuild','tsx']) put('node_modules/' + pkg + '/package.json', '{"version":"1.0.0"}');
  put('node_modules/tsx/index.js', ''); // fixture .ts contains plain JavaScript
  put('scripts/build-server.ts', `
    const fs = require('node:fs');
    fs.appendFileSync(${JSON.stringify(path.join(dir, 'calls'))}, JSON.stringify(['bundle', process.env.ALMA_BUILD_PROFILE]) + '\\n');
    fs.mkdirSync('bin',{recursive:true});
    const outputs = process.env.ALMA_BUILD_PROFILE === 'lite' ? ${JSON.stringify(['bin/server.mjs',...outputs])} : ${JSON.stringify(['bin/server.mjs',...fullOutputs])};
    for (const f of outputs) fs.writeFileSync(f, 'fixture');
  `);
  put('node_modules/ai/index.js', '// patched AI SDK fixture');
  put('electron/service.ts', 'export const a = 0;');
  put('package.json', '{"version":"1.0.0"}');
  // Mise executes real task definitions. Only pnpm/go are stubs in this sandbox.
  const bin = path.join(dir, 'fake-tools');
  for (const tool of ['pnpm', 'go']) {
    const f = path.join(bin, tool);
    put('fake-tools/' + tool + '.cjs', `
      const fs = require('node:fs');
      const args = process.argv.slice(2), tool = ${JSON.stringify(tool)};
      if(args[0] === '--version') { console.log('10.14.0'); process.exit(0); }
      fs.appendFileSync(${JSON.stringify(path.join(dir, 'calls'))}, JSON.stringify([tool,...args]) + '\\n');
      if (process.env.TEST_STOP_AT_FULL_BUILD === '1' && tool === 'pnpm' && args[0] === 'build:server') {
        console.log('fixture build profile=' + process.env.ALMA_BUILD_PROFILE);
        process.exit(77);
      }
    `);
    if (process.platform === 'win32') put('fake-tools/' + tool + '.cmd', '@node "%~dp0' + tool + '.cjs" %*\r\n');
    else { put('fake-tools/' + tool, '#!/bin/sh\nexec node "$(dirname "$0")/' + tool + '.cjs" "$@"\n'); fs.chmodSync(f, 0o755); }
  }
  const env = {...process.env, MISE_DISABLE_TOOLS: 'node,pnpm,go,java', MISE_TRUSTED_CONFIG_PATHS: dir,
    MISE_STATE_DIR: path.join(dir,'state'), MISE_CACHE_DIR: path.join(dir,'cache'), MISE_CONFIG_DIR: path.join(dir,'config'),
    PATH: bin + path.delimiter + process.env.PATH, CI: '1'};
  const run = (...args) => {
    const r = spawnSync('mise', ['run', ...args], {cwd: dir, env, encoding:'utf8', timeout:30000});
    assert.equal(r.status, 0, String(r.error || '') + r.stdout + r.stderr);
    return r.stdout + r.stderr;
  };
  const calls = () => fs.readFileSync(path.join(dir,'calls'),'utf8').trim().split('\n').map(line => JSON.parse(line));
  const bundles = () => calls().filter(c => c[0] === 'bundle').length;
  run('lite:server'); assert.equal(bundles(),1);
  assert.equal(calls().find(c => c[0] === 'bundle')[1], 'lite');
  assert.ok(!fs.existsSync(path.join(dir,'bin/whisper.worker.js')));
  run('lite:server'); assert.equal(bundles(),1);
  put('electron/service.ts','export const a = 1;'); run('lite:server'); assert.equal(bundles(),2);
  fs.unlinkSync(path.join(dir, 'electron/service.ts')); run('lite:server'); assert.equal(bundles(),3);
  fs.unlinkSync(path.join(dir, outputs.at(-1))); run('lite:server'); assert.equal(bundles(),4);
  put('node_modules/tsx/index.js', ''); // fixture .ts contains plain JavaScript
  put('scripts/build-server.ts', `
    const fs = require('node:fs');
    fs.appendFileSync(${JSON.stringify(path.join(dir, 'calls'))}, JSON.stringify(['bundle', process.env.ALMA_BUILD_PROFILE]) + '\\n');
    fs.mkdirSync('bin',{recursive:true});
    const outputs = process.env.ALMA_BUILD_PROFILE === 'lite' ? ${JSON.stringify(['bin/server.mjs',...outputs])} : ${JSON.stringify(['bin/server.mjs',...fullOutputs])};
    for (const f of outputs) fs.writeFileSync(f, 'fixture');
  `);
  put('node_modules/ai/index.js','// alternate postinstall patch'); run('lite:server'); assert.equal(bundles(),5);
  put('bin/server.mjs','broken!'); run('lite:server'); assert.equal(bundles(),6);
  assert.match(run('dev','--','--help'), /--desktop-only/);
  if (process.platform !== 'win32') {
    // On Windows the Go shim is a .cmd, not the go.exe a normal checkout uses.
    run('build','--no-install','--self-test'); run('build','--no-install','--self-test'); assert.equal(bundles(),6);
    assert.ok(!calls().some(c => c[1] === 'build:tui'));
    assert.deepEqual(calls().filter(c => c[0] === 'go'), Array(2).fill(['go','run','./cmd/almapack','-profile','lite','-skip-feed','-self-test']));

    // Full uses all seven workers, then switching back to Lite does not need the
    // extra output. A stale Full worker may remain in bin; the packaging tests
    // separately prove it is never staged in Lite.
    const full = spawnSync(process.execPath, ['--import','tsx','scripts/build-server.ts'],
      { cwd:dir, env:{...env, ALMA_BUILD_PROFILE:'full'}, encoding:'utf8' });
    assert.equal(full.status,0,full.stderr);
    assert.ok(fs.existsSync(path.join(dir,'bin/whisper.worker.js')));
    assert.equal(bundles(),7);
    run('lite:server'); assert.equal(bundles(),7);

    // Exercise the actual --full selection without connecting to a port or
    // launching any server/client: the preload replaces only the occupancy
    // probe in this fixture, and the fake builder deliberately stops there.
    put('no-socket.mjs',`
      import net from 'node:net';
      import { EventEmitter } from 'node:events';
      net.createConnection = () => {
        const socket = new EventEmitter();
        socket.setTimeout = () => {};
        socket.destroy = () => {};
        queueMicrotask(() => socket.emit('error', new Error('fixture port is free')));
        return socket;
      };
    `);
    const chosen = spawnSync(process.execPath, ['--import','./no-socket.mjs',
      'scripts/dev-lite.mjs','--full','--server-only','--port','23011'], {
        cwd:dir, env:{...env,D_ALMA_MISE_BUILD:'1',ALMA_BUILD_PROFILE:'lite',
          ALMA_DATA_DIR:path.join(dir,'unused-data'),TEST_STOP_AT_FULL_BUILD:'1'}, encoding:'utf8',
      });
    assert.equal(chosen.status,1);
    assert.match(chosen.stdout,/fixture build profile=full/);
    assert.match(chosen.stderr,/exit 77/);
    assert.equal(bundles(),7); // full dev never dispatches lite:server

  }
});
