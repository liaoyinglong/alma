#!/usr/bin/env node
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '..');
const desktopDir = path.join(repoRoot, 'desktop-native');

function isCI() {
  const ci = String(process.env.CI || '').trim().toLowerCase();
  if (ci !== '' && ci !== '0' && ci !== 'false' && ci !== 'no') return true;
  return Boolean(
    process.env.GITHUB_ACTIONS ||
      process.env.GITLAB_CI ||
      process.env.BUILD_NUMBER ||
      process.env.CI_SERVER ||
      process.env.BUILDKITE ||
      process.env.CIRCLECI ||
      process.env.TF_BUILD,
  );
}

function parseArgs(argv) {
  const opts = {
    dmg: false,
    selfTest: false,
    skipServer: false,
    install: null, // null = auto (macOS && !CI)
    appDir: '/Applications',
  };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === '--dmg') opts.dmg = true;
    else if (arg === '--self-test') opts.selfTest = true;
    else if (arg === '--skip-server') opts.skipServer = true;
    else if (arg === '--install') opts.install = true;
    else if (arg === '--no-install') opts.install = false;
    else if (arg === '--app-dir') {
      const next = argv[++i];
      if (!next) throw new Error('--app-dir requires a directory path.');
      opts.appDir = path.resolve(next);
    } else if (arg.startsWith('--app-dir=')) {
      opts.appDir = path.resolve(arg.slice('--app-dir='.length));
    } else if (arg === '-h' || arg === '--help') {
      console.log(`Usage: node scripts/build-lite.mjs [options]

Packages D-Alma Lite via desktop-native/cmd/almapack (-profile lite -skip-feed).
On macOS outside CI, automatically installs D-Alma.app into /Applications.
On Windows outside CI, automatically runs the generated NSIS installer silently (/S).

Options:
  --dmg            Also create a macOS disk image (.dmg)
  --self-test      Run the packaged app's --self-test afterwards
  --skip-server    Skip pnpm build:server and pnpm build:tui
  --install        Force install (macOS: to --app-dir; Windows: silent NSIS /S)
  --no-install     Do not install afterwards
  --app-dir <dir>  Install destination on macOS (default: /Applications)
  -h, --help       Show this help`);
      process.exit(0);
    } else {
      throw new Error(`Unknown option: ${arg}`);
    }
  }
  return opts;
}

function runSync(cmd, args, options = {}) {
  const isWinPnpm = process.platform === 'win32' && cmd === 'pnpm';
  const res = spawnSync(cmd, args, {
    stdio: 'inherit',
    shell: isWinPnpm,
    ...options,
  });
  if (res.error) throw new Error(`Failed to run ${cmd}: ${res.error.message}`);
  if (res.status !== 0) {
    throw new Error(`Command failed: ${cmd} ${args.join(' ')} (exit ${res.status})`);
  }
}

function goArch() {
  return process.arch === 'arm64' ? 'arm64' : process.arch === 'x64' ? 'amd64' : process.arch;
}

function goOS() {
  return process.platform === 'win32' ? 'windows' : process.platform;
}

function archDir() {
  return `${goOS()}-${goArch()}`;
}

function installMacApp(srcApp, appDir) {
  if (process.platform !== 'darwin') {
    throw new Error('--install is only supported on macOS.');
  }
  if (!fs.existsSync(srcApp)) {
    throw new Error(`Packaged app not found: ${srcApp}`);
  }
  const appName = path.basename(srcApp);
  const destApp = path.join(appDir, appName);
  const stageApp = path.join(appDir, `.${appName}.staging`);

  fs.mkdirSync(appDir, { recursive: true });
  fs.rmSync(stageApp, { recursive: true, force: true });
  console.log(`[build:lite] Installing ${appName} -> ${destApp}`);
  // ditto preserves symlinks, code signatures, and macOS bundle metadata.
  runSync('ditto', [srcApp, stageApp]);
  fs.rmSync(destApp, { recursive: true, force: true });
  fs.renameSync(stageApp, destApp);
  console.log(`[build:lite] Installed ${destApp}`);
}

function findWindowsInstaller(appOutDir) {
  if (!fs.existsSync(appOutDir)) {
    throw new Error(`Package output directory not found: ${appOutDir}`);
  }
  const suffix = `-${goArch()}.exe`;
  const candidates = fs
    .readdirSync(appOutDir)
    .filter(name => name.includes('-setup-') && name.endsWith(suffix))
    .map(name => {
      const fullPath = path.join(appOutDir, name);
      return { fullPath, mtimeMs: fs.statSync(fullPath).mtimeMs };
    })
    .sort((a, b) => b.mtimeMs - a.mtimeMs);
  if (candidates.length === 0) {
    throw new Error(`No Windows NSIS installer (*-setup-*${suffix}) found in ${appOutDir}`);
  }
  return candidates[0].fullPath;
}

function installWindowsApp(appOutDir) {
  if (process.platform !== 'win32') {
    throw new Error('--install is only supported on macOS and Windows.');
  }
  const installer = findWindowsInstaller(appOutDir);
  console.log(`[build:lite] Installing ${path.basename(installer)} (silent /S)...`);
  // NSIS silent switch is case-sensitive (/S).
  runSync(installer, ['/S']);
  console.log(`[build:lite] Installed via ${path.basename(installer)}`);
}

const DEFAULT_LOCAL_SIGN_IDENTITY = 'D-Alma Local Development';

function resolveMacSignEnv() {
  if (process.platform !== 'darwin') return process.env;
  if (process.env.ALMA_MAC_SIGN_IDENTITY || process.env.CSC_NAME) return process.env;

  const res = spawnSync('security', ['find-identity', '-v', '-p', 'codesigning'], {
    encoding: 'utf8',
  });
  if (res.status === 0 && res.stdout.includes(`"${DEFAULT_LOCAL_SIGN_IDENTITY}"`)) {
    console.log(
      `[build:lite] Signing with local identity: ${DEFAULT_LOCAL_SIGN_IDENTITY} (ALMA_SKIP_NOTARIZE=1)`,
    );
    return {
      ...process.env,
      ALMA_MAC_SIGN_IDENTITY: DEFAULT_LOCAL_SIGN_IDENTITY,
      ALMA_SKIP_NOTARIZE: process.env.ALMA_SKIP_NOTARIZE || '1',
    };
  }

  console.log(
    `[build:lite] Tip: no "${DEFAULT_LOCAL_SIGN_IDENTITY}" signing identity found; signing ad hoc. Run "bash scripts/setup-mac-codesign.sh" once to keep macOS permissions across rebuilds.`,
  );
  return process.env;
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  const ci = isCI();

  if (!opts.skipServer) {
    console.log('[build:lite] Building server and TUI bundles...');
    if (process.env.D_ALMA_MISE_BUILD === '1') {
      runSync('mise', ['run', 'lite:server'], { cwd: repoRoot });
    } else {
      runSync('pnpm', ['build:server'], { cwd: repoRoot });
    }
    runSync('pnpm', ['build:tui'], { cwd: repoRoot });
  }

  const packArgs = ['run', './cmd/almapack', '-profile', 'lite', '-skip-feed'];
  if (opts.dmg) packArgs.push('-dmg');
  if (opts.selfTest) packArgs.push('-self-test');

  const packEnv = resolveMacSignEnv();
  console.log(`[build:lite] Packaging D-Alma Lite (${archDir()})...`);
  runSync('go', packArgs, { cwd: desktopDir, env: packEnv });

  if (process.platform !== 'darwin' && process.platform !== 'win32') {
    if (opts.install === true) {
      throw new Error('--install is only supported on macOS and Windows.');
    }
    return;
  }

  const shouldInstall = opts.install !== null ? opts.install : !ci;
  if (!shouldInstall) {
    if (ci) {
      console.log('[build:lite] CI environment detected; skipping install.');
    } else {
      console.log('[build:lite] Skipping install (--no-install).');
    }
    return;
  }

  const appOutDir = path.join(desktopDir, 'build', 'package-lite', 'app');
  if (process.platform === 'win32') {
    installWindowsApp(path.join(appOutDir, archDir()));
    return;
  }

  const srcApp = path.join(appOutDir, archDir(), 'D-Alma.app');
  installMacApp(srcApp, opts.appDir);
}

try {
  main();
} catch (err) {
  console.error(`[build:lite] ${err.message}`);
  process.exit(1);
}
