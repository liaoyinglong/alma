#!/usr/bin/env node
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '..');
const desktopDir = path.join(repoRoot, 'desktop-native');
const serverGoDir = path.join(repoRoot, 'server-go');
const exeExt = process.platform === 'win32' ? '.exe' : '';
const desktopExe = path.join(desktopDir, 'build', `d-alma${exeExt}`);
const serverExe = path.join(repoRoot, 'bin', `d-alma-server${exeExt}`);
const nodeServerBundle = path.join(repoRoot, 'bin', 'server.mjs');
const DEFAULT_PORT = 23001;

function parseArgs(argv) {
  const opts = {
    full: false,
    noBuild: false,
    serverOnly: false,
    desktopOnly: false,
    port: DEFAULT_PORT,
  };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === '--full') opts.full = true;
    else if (arg === '--no-build') opts.noBuild = true;
    else if (arg === '--server-only') opts.serverOnly = true;
    else if (arg === '--desktop-only') opts.desktopOnly = true;
    else if (arg === '--port') {
      const next = argv[++i];
      if (!next) throw new Error('--port requires a port number.');
      opts.port = parsePort(next);
    } else if (arg.startsWith('--port=')) {
      opts.port = parsePort(arg.slice('--port='.length));
    } else if (arg === '-h' || arg === '--help') {
      console.log(`Usage: node scripts/dev-lite.mjs [options]

Options:
  --full          Run with ALMA_LITE=0 (default: 1)
  --no-build      Skip rebuilding server.mjs, d-alma-server, and d-alma
  --server-only   Start only the foreground Go server
  --desktop-only  Start only the desktop client (attaches to running server)
  --port <N>      Port to listen/attach on (default: ${DEFAULT_PORT})
  -h, --help      Show this help

Default (no --server-only / --desktop-only): starts server and desktop together,
and stops the server when the desktop exits or on Ctrl+C.`);
      process.exit(0);
    } else {
      throw new Error(`Unknown option: ${arg}`);
    }
  }
  if (opts.serverOnly && opts.desktopOnly) {
    throw new Error('Choose only one of --server-only or --desktop-only.');
  }
  return opts;
}

function parsePort(raw) {
  const n = Number(raw);
  if (!Number.isInteger(n) || n < 1 || n > 65535) {
    throw new Error(`Invalid port: ${raw}`);
  }
  return n;
}

function defaultDesktopDataDir() {
  const home = os.homedir();
  if (process.platform === 'darwin') {
    return path.join(home, 'Library', 'Application Support', 'alma');
  }
  if (process.platform === 'win32') {
    if (process.env.APPDATA) return path.join(process.env.APPDATA, 'alma');
    return path.join(home, 'AppData', 'Roaming', 'alma');
  }
  if (process.env.XDG_CONFIG_HOME) {
    return path.join(process.env.XDG_CONFIG_HOME, 'alma');
  }
  return path.join(home, '.config', 'alma');
}

function samePath(a, b) {
  const ra = path.resolve(a);
  const rb = path.resolve(b);
  return process.platform === 'win32'
    ? ra.toLowerCase() === rb.toLowerCase()
    : ra === rb;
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

function checkPortOccupied(port) {
  return new Promise((resolve) => {
    const socket = net.createConnection({ host: '127.0.0.1', port });
    const done = (occupied) => {
      socket.removeAllListeners();
      socket.destroy();
      resolve(occupied);
    };
    socket.setTimeout(300);
    socket.once('connect', () => done(true));
    socket.once('timeout', () => done(false));
    socket.once('error', () => done(false));
  });
}

const directAgent = new http.Agent({ keepAlive: false });

function probeHealth(port) {
  return new Promise((resolve) => {
    const req = http.get(
      {
        host: '127.0.0.1',
        port,
        path: '/api/health',
        timeout: 2000,
        agent: directAgent,
      },
      (res) => {
        res.resume();
        resolve(res.statusCode >= 200 && res.statusCode < 300);
      }
    );
    req.on('timeout', () => {
      req.destroy();
      resolve(false);
    });
    req.on('error', () => resolve(false));
  });
}

async function waitForHealth(port, serverProc, timeoutMs = 30000) {
  const url = `http://127.0.0.1:${port}/api/health`;
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (serverProc.exitCode !== null) {
      throw new Error(`Server exited early with code ${serverProc.exitCode}.`);
    }
    if (await probeHealth(port)) return;
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error(`Timed out waiting for server health check at ${url}`);
}

function verifyServerArtifacts(version, full) {
  const res = spawnSync(serverExe, ['--build-version'], { encoding: 'utf8' });
  if (res.error || res.status !== 0) {
    throw new Error(
      `Stale or missing Go server binary (${serverExe}). Rebuild without --no-build.`
    );
  }
  if (res.stdout.trim() !== version) {
    throw new Error(
      `Go server version mismatch: got "${res.stdout.trim()}", expected "${version}". Rebuild without --no-build.`
    );
  }
  if (!fs.existsSync(nodeServerBundle)) {
    throw new Error(
      `Missing Node server bundle (${nodeServerBundle}). Rebuild without --no-build.`
    );
  }
  if (full && !fs.existsSync(path.join(repoRoot, 'bin', 'whisper.worker.js'))) {
    throw new Error('Missing Full Whisper worker. Rebuild without --no-build.');
  }
  const head = fs
    .readFileSync(nodeServerBundle, 'utf8')
    .split(/\r?\n/, 8)
    .join('\n');
  if (!head.includes(`// alma-version: ${version}`)) {
    throw new Error(
      `Stale Node server bundle (${nodeServerBundle}): missing "// alma-version: ${version}". Rebuild without --no-build.`
    );
  }
}

function findListeningPids(port) {
  if (process.platform === 'win32') {
    const res = spawnSync('netstat', ['-ano', '-p', 'tcp'], {
      encoding: 'utf8',
    });
    if (res.status !== 0 || !res.stdout) return [];
    const pids = new Set();
    const portSuffix = `:${port}`;
    for (const line of res.stdout.split(/\r?\n/)) {
      const parts = line.trim().split(/\s+/);
      if (parts.length < 5) continue;
      if (parts[3] !== 'LISTENING') continue;
      if (!parts[1].endsWith(portSuffix)) continue;
      const pid = Number(parts[4]);
      if (Number.isInteger(pid) && pid > 0) pids.add(pid);
    }
    return [...pids];
  }
  const res = spawnSync('lsof', [`-tiTCP:${port}`, '-sTCP:LISTEN'], {
    encoding: 'utf8',
  });
  if (res.status !== 0 || !res.stdout) return [];
  return [
    ...new Set(
      res.stdout
        .split(/\r?\n/)
        .map((s) => Number(s.trim()))
        .filter((n) => Number.isInteger(n) && n > 0 && n !== process.pid)
    ),
  ];
}

async function freePort(port) {
  const pids = findListeningPids(port);
  if (pids.length === 0) return;
  console.log(`Stopping existing process(es) on port ${port}: ${pids.join(', ')}...`);
  for (const pid of pids) {
    try {
      if (process.platform === 'win32') {
        spawnSync('taskkill', ['/PID', String(pid), '/T', '/F'], {
          stdio: 'ignore',
        });
      } else {
        process.kill(pid, 'SIGTERM');
      }
    } catch {
      // Process may have already exited.
    }
  }
  const deadline = Date.now() + 3000;
  while (Date.now() < deadline) {
    if (!(await checkPortOccupied(port))) return;
    await new Promise((r) => setTimeout(r, 150));
  }
  if (process.platform !== 'win32') {
    for (const pid of findListeningPids(port)) {
      try {
        process.kill(pid, 'SIGKILL');
      } catch {
        // Already exited.
      }
    }
    const hardDeadline = Date.now() + 2000;
    while (Date.now() < hardDeadline) {
      if (!(await checkPortOccupied(port))) return;
      await new Promise((r) => setTimeout(r, 100));
    }
  }
  throw new Error(`Port ${port} is still occupied after stopping process(es).`);
}

function stopChild(child) {
  if (!child || child.exitCode !== null || child.killed) return;
  try {
    child.kill('SIGTERM');
  } catch {
    // Already exited.
  }
}

function ensureLoopbackNoProxy(env) {
  const required = ['127.0.0.1', 'localhost'];
  const current = env.NO_PROXY || env.no_proxy || '';
  const items = current
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
  for (const host of required) {
    if (!items.includes(host)) items.push(host);
  }
  const value = items.join(',');
  env.NO_PROXY = value;
  env.no_proxy = value;
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  const pkg = JSON.parse(
    fs.readFileSync(path.join(repoRoot, 'package.json'), 'utf8')
  );
  const version = pkg.version;

  const baseEnv = { ...process.env };
  delete baseEnv.ELECTRON_RUN_AS_NODE;
  ensureLoopbackNoProxy(baseEnv);

  const defaultDataDir = defaultDesktopDataDir();
  const explicitDataDir = baseEnv.ALMA_DATA_DIR || '';
  if (
    opts.port !== DEFAULT_PORT &&
    (!explicitDataDir || samePath(explicitDataDir, defaultDataDir))
  ) {
    throw new Error(
      'A non-default port requires an explicit isolated ALMA_DATA_DIR.'
    );
  }
  const dataDir = explicitDataDir || defaultDataDir;

  baseEnv.D_ALMA_SERVER_VERSION = version;
  baseEnv.ALMA_VERSION = version;
  baseEnv.ALMA_LITE = opts.full ? '0' : '1';
  baseEnv.ALMA_BUILD_PROFILE = opts.full ? 'full' : 'lite';
  baseEnv.ALMA_PORT = String(opts.port);
  baseEnv.ALMA_DATA_DIR = dataDir;

  const needServer = !opts.desktopOnly;
  const needDesktop = !opts.serverOnly;

  if (needServer && (await checkPortOccupied(opts.port))) {
    await freePort(opts.port);
  }

  if (!opts.noBuild) {
    if (needServer) {
      console.log('Building Node server bundle (pnpm build:server)...');
      if (process.env.D_ALMA_MISE_BUILD === '1' && !opts.full) {
        runSync('mise', ['run', 'lite:server'], { cwd: repoRoot, env: baseEnv });
      } else {
        runSync('pnpm', ['build:server'], { cwd: repoRoot, env: baseEnv });
      }
      console.log(`Building Go server (${serverExe})...`);
      runSync(
        'go',
        [
          'build',
          `-ldflags=-X main.buildVersion=${version}`,
          '-o',
          serverExe,
          './cmd/alma-server',
        ],
        { cwd: serverGoDir, env: baseEnv }
      );
    }
    if (needDesktop) {
      console.log(`Building desktop client (${desktopExe})...`);
      runSync('go', ['build', '-o', desktopExe, '.'], {
        cwd: desktopDir,
        env: baseEnv,
      });
    }
  }

  if (needServer) {
    verifyServerArtifacts(version, opts.full);
  }
  if (needDesktop && !fs.existsSync(desktopExe)) {
    throw new Error(
      `Missing desktop binary (${desktopExe}). Rebuild without --no-build.`
    );
  }

  const serverEnv = {
    ...baseEnv,
    ALMA_NODE_SERVER: nodeServerBundle,
    ALMA_NODE_BIN: process.execPath,
    ALMA_KEYCHAIN_SERVICE: 'com.yetone.alma',
    D_ALMA_SERVER: '1',
    ALMA_TOOL_APPROVAL: 'ask',
  };

  if (opts.serverOnly) {
    console.log(
      `Explicit foreground server on port ${opts.port} (${dataDir}). Ctrl+C stops it; closing the client doesn't.`
    );
    const server = spawn(
      serverExe,
      ['serve', '--daemon', '--port', String(opts.port), '--data-dir', dataDir],
      { cwd: repoRoot, env: serverEnv, stdio: 'inherit' }
    );
    const onSignal = () => stopChild(server);
    process.on('SIGINT', onSignal);
    process.on('SIGTERM', onSignal);
    server.on('exit', (code, signal) => {
      process.off('SIGINT', onSignal);
      process.off('SIGTERM', onSignal);
      process.exit(code ?? (signal ? 1 : 0));
    });
    return;
  }

  if (opts.desktopOnly) {
    console.log(
      `D-Alma attaches to the matching running server on port ${opts.port}. It never stops or starts a server.`
    );
    const desktop = spawn(desktopExe, [], {
      cwd: desktopDir,
      env: baseEnv,
      stdio: 'inherit',
    });
    desktop.on('exit', (code, signal) => {
      process.exit(code ?? (signal ? 1 : 0));
    });
    return;
  }

  // Combined mode: start server, wait for /api/health, launch desktop, clean up both.
  console.log(
    `Starting D-Alma server on port ${opts.port} (${dataDir}) [ALMA_LITE=${baseEnv.ALMA_LITE}]...`
  );
  const server = spawn(
    serverExe,
    ['serve', '--daemon', '--port', String(opts.port), '--data-dir', dataDir],
    { cwd: repoRoot, env: serverEnv, stdio: 'inherit' }
  );

  let desktop = null;
  let shuttingDown = false;
  const shutdown = (exitCode = 0) => {
    if (shuttingDown) return;
    shuttingDown = true;
    stopChild(desktop);
    stopChild(server);
    const forceTimer = setTimeout(() => process.exit(exitCode), 3000);
    forceTimer.unref();
  };

  process.on('SIGINT', () => shutdown(130));
  process.on('SIGTERM', () => shutdown(143));

  server.on('exit', (code) => {
    if (!shuttingDown) {
      console.error(`Server exited with code ${code ?? 'unknown'}.`);
      shutdown(code ?? 1);
    } else {
      process.exit(0);
    }
  });

  try {
    await waitForHealth(opts.port, server);
  } catch (err) {
    shutdown(1);
    throw err;
  }
  console.log(`Server healthy on port ${opts.port}. Launching D-Alma desktop...`);

  desktop = spawn(desktopExe, [], {
    cwd: desktopDir,
    env: baseEnv,
    stdio: 'inherit',
  });
  desktop.on('exit', (code) => {
    console.log(`D-Alma desktop exited (code ${code ?? 0}). Stopping server...`);
    shutdown(code ?? 0);
  });
}

main().catch((err) => {
  console.error(err.message);
  process.exit(1);
});
