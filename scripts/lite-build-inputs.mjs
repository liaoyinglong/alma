// Executed before the cached server bundle task. Keep the repair outside the cache:
// reinstalling native dependencies can reset the Darwin helper's executable bit.
import './fix-node-pty.mjs';
import { mkdirSync, readFileSync, writeFileSync, renameSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { dirname } from 'node:path';
import { createRequire } from 'node:module';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
const pnpm = spawnSync('pnpm', ['--version'], { encoding: 'utf8', shell: process.platform === 'win32' });
if (pnpm.status !== 0) throw new Error('Cannot determine pnpm version');
const dest = fileURLToPath(new URL('../desktop-native/build/.mise-lite/node-inputs.json', import.meta.url));
const digest = filename => createHash('sha256').update(readFileSync(filename)).digest('hex');
const data = JSON.stringify({
  node: process.version, platform: process.platform, arch: process.arch, pnpm: pnpm.stdout.trim(),
  esbuild: require('esbuild/package.json').version, tsx: require('tsx/package.json').version,
  nodeEnv: process.env.NODE_ENV ?? '', nodeOptions: process.env.NODE_OPTIONS ?? '',
  // postinstall patches this dependency without changing pnpm-lock.yaml.
  patchedAi: digest(require.resolve('ai')),
  esbuildBinary: process.env.ESBUILD_BINARY_PATH ? digest(process.env.ESBUILD_BINARY_PATH) : null,
}) + '\n';
try { if (readFileSync(dest, 'utf8') === data) process.exit(process.exitCode || 0); }
catch (e) { if (e.code !== 'ENOENT') throw e; }
mkdirSync(dirname(dest), { recursive: true });
const tmp = dest + '.' + process.pid;
writeFileSync(tmp, data);
renameSync(tmp, dest);
