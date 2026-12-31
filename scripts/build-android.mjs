#!/usr/bin/env node
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '..');
const androidDir = path.join(repoRoot, 'android-native');

function parseArgs(argv) {
  const opts = {
    variant: 'release',
    install: false,
    noDaemon: false,
  };
  for (const arg of argv) {
    if (arg === '--debug') opts.variant = 'debug';
    else if (arg === '--release') opts.variant = 'release';
    else if (arg === '--install') opts.install = true;
    else if (arg === '--no-daemon') opts.noDaemon = true;
    else if (arg === '-h' || arg === '--help') {
      console.log(`Usage: node scripts/build-android.mjs [options]

Builds the D-Alma Lite Android APK via Gradle (android-native/).

Options:
  --release    Build release APK (default: arm64-v8a, minified)
  --debug      Build debug APK (faster, all ABIs)
  --install    Install the APK via adb install -r after building
  --no-daemon  Pass --no-daemon to Gradle
  -h, --help   Show this help`);
      process.exit(0);
    } else {
      throw new Error(`Unknown option: ${arg}`);
    }
  }
  return opts;
}

function runSync(cmd, args, options = {}) {
  const isWinBat = process.platform === 'win32' && cmd.endsWith('.bat');
  const res = spawnSync(cmd, args, {
    stdio: 'inherit',
    shell: isWinBat,
    ...options,
  });
  if (res.error) throw new Error(`Failed to run ${cmd}: ${res.error.message}`);
  if (res.status !== 0) {
    throw new Error(`Command failed: ${cmd} ${args.join(' ')} (exit ${res.status})`);
  }
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  const gradleCmd = process.platform === 'win32' ? path.join(androidDir, 'gradlew.bat') : './gradlew';
  const task = opts.variant === 'debug' ? ':app:assembleDebug' : ':app:assembleRelease';
  const gradleArgs = opts.noDaemon ? ['--no-daemon', task] : [task];

  console.log(`[build:android] Building D-Alma Lite Android (${opts.variant})...`);
  runSync(gradleCmd, gradleArgs, { cwd: androidDir });

  const apkName = opts.variant === 'debug' ? 'app-debug.apk' : 'app-release.apk';
  const apkPath = path.join(androidDir, 'app', 'build', 'outputs', 'apk', opts.variant, apkName);
  if (!fs.existsSync(apkPath)) {
    throw new Error(`Expected APK not found: ${apkPath}`);
  }
  const sizeMb = (fs.statSync(apkPath).size / (1024 * 1024)).toFixed(1);
  console.log(`[build:android] Built ${apkPath} (${sizeMb} MB)`);

  if (!opts.install) return;

  console.log(`[build:android] Installing ${apkName} via adb...`);
  runSync('adb', ['install', '-r', apkPath], { cwd: repoRoot });
  console.log('[build:android] Installed.');
}

try {
  main();
} catch (err) {
  console.error(`[build:android] ${err.message}`);
  process.exit(1);
}
