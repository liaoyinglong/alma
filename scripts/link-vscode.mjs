import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import cp from 'node:child_process';
import { fileURLToPath } from 'node:url';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const extDir = path.join(rootDir, 'apps', 'vscode');
const uiDir = path.join(extDir, 'ui');
const uiNodeModules = path.join(uiDir, 'node_modules');
const mediaBundle = path.join(extDir, 'media', 'chat.js');
const extPkg = JSON.parse(fs.readFileSync(path.join(extDir, 'package.json'), 'utf8'));

const cleanEnv = () => {
  const env = { ...process.env };
  for (const key of Object.keys(env)) {
    if (/^npm_config_/i.test(key)) delete env[key];
  }
  return env;
};

const run = (cmd, args, cwd) => {
  const isWin = process.platform === 'win32';
  const result = cp.spawnSync(isWin ? `${cmd}.cmd` : cmd, args, {
    cwd,
    env: cleanEnv(),
    stdio: 'inherit',
    shell: isWin,
  });
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }
};

if (!fs.existsSync(uiNodeModules)) {
  console.log('Installing VS Code webview dependencies...');
  run('pnpm', ['install', '--frozen-lockfile', '--ignore-scripts'], uiDir);
}

if (!fs.existsSync(mediaBundle)) {
  console.log('Building VS Code webview bundle...');
  run('pnpm', ['run', 'typecheck'], uiDir);
  run('pnpm', ['run', 'build'], uiDir);
}

const extensionsDir = path.join(os.homedir(), '.vscode', 'extensions');
const targetName = `${extPkg.publisher}.${extPkg.name}-${extPkg.version}`;
const targetPath = path.join(extensionsDir, targetName);

fs.mkdirSync(extensionsDir, { recursive: true });

let existingStat;
try {
  existingStat = fs.lstatSync(targetPath);
} catch (error) {
  if (error?.code !== 'ENOENT') throw error;
}

if (existingStat) {
  if (existingStat.isSymbolicLink()) {
    const resolved = path.resolve(extensionsDir, fs.readlinkSync(targetPath));
    if (resolved === extDir) {
      console.log(`Already linked: ${targetPath} -> ${extDir}`);
      process.exit(0);
    }
    throw new Error(`Refusing to overwrite symlink ${targetPath} -> ${resolved}`);
  }
  throw new Error(
    `Target ${targetPath} already exists and is not a symlink. Remove or uninstall it first.`,
  );
}

fs.symlinkSync(extDir, targetPath, process.platform === 'win32' ? 'junction' : 'dir');
console.log(`Linked: ${targetPath} -> ${extDir}`);
console.log('Reload VS Code window ("Developer: Reload Window") to load the extension.');
