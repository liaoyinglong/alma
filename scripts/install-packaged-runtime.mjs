// Build the isolated portable runtime from the root's frozen resolution,
// not a second unpinned npm graph. This never installs into user projects.
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

export function runtimeLock(lock, deps) {
    const root = lock.importers['.'].dependencies;
    const dependencies = {};
    for (const [name, requested] of Object.entries(deps)) {
        const direct = root[name];
        if (direct && (direct.specifier === requested || direct.version.split('(')[0] === requested)) {
            dependencies[name] = { specifier: requested, version: direct.version };
        } else {
            // Full's target-specific Whisper prebuild is optional in the
            // root graph, but a direct exact dependency in the physical app.
            const candidates = Object.keys(lock.snapshots).filter(key => key === name + '@' + requested || key.startsWith(name + '@' + requested + '('));
            if (candidates.length !== 1) throw new Error('Runtime dependency not pinned uniquely in root lock: ' + name + '@' + requested);
            dependencies[name] = { specifier: requested, version: candidates[0].slice(name.length + 1) };
        }
    }
    return { ...lock, importers: { '.': { dependencies } } };
}

export function assertPortableTree(dir) {
    // Compare canonical paths on both sides (macOS /var -> /private/var).
    // The boundary is still the physical package root.
    const root = fs.realpathSync(dir);
    const visit = directory => {
        for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
            const file = path.join(directory, entry.name);
            if (entry.isSymbolicLink()) {
                const target = fs.realpathSync(file);
                const rel = path.relative(root, target);
                if (rel === '..' || rel.startsWith('..' + path.sep) || path.isAbsolute(rel)) throw new Error('Runtime link escapes packaged tree: ' + file);
            } else if (entry.isDirectory()) visit(file);
        }
    };
    visit(dir);
}

export function installRuntime(repo, lib, platform, arch) {
    const { parse, stringify } = createRequire(path.join(repo, 'package.json'))('yaml');
    const manifestPath = path.join(lib, 'package.json');
    const manifest = JSON.parse(fs.readFileSync(manifestPath, 'utf8'));
    const root = JSON.parse(fs.readFileSync(path.join(repo, 'package.json'), 'utf8'));
    const lock = runtimeLock(parse(fs.readFileSync(path.join(repo, 'pnpm-lock.yaml'), 'utf8')), manifest.dependencies);
    // Keep only the scripts previously executed by the package installer.
    // Hoisted/copy mode leaves a portable, locally mutable node_modules;
    // the app never depends on the build machine's global pnpm store.
    manifest.packageManager = root.packageManager;
    manifest.pnpm = {
        overrides: root.pnpm?.overrides || {},
        onlyBuiltDependencies: ['better-sqlite3','node-pty','bufferutil','utf-8-validate','onnxruntime-node','@napi-rs/canvas','@fugood/whisper.node'],
        supportedArchitectures: { os: [platform], cpu: [arch], ...(platform === 'linux' ? { libc: ['glibc'] } : {}) }
    };
    fs.writeFileSync(manifestPath, JSON.stringify(manifest, null, 2) + '\n');
    fs.writeFileSync(path.join(lib, 'pnpm-lock.yaml'), stringify(lock));
    const env = { ...process.env, ONNXRUNTIME_NODE_INSTALL_CUDA: 'skip' };
    const run = (args, encoding) => {
        const result = spawnSync('pnpm', args, { cwd: lib, env, shell: process.platform === 'win32', encoding, stdio: encoding ? 'pipe' : 'inherit' });
        if (result.error || result.status !== 0) throw new Error('pnpm ' + args.join(' ') + ' failed: ' + (result.error?.message || result.stderr || result.status));
        return result.stdout;
    };
    const expected = root.packageManager.replace(/^pnpm@/, '').split('+')[0];
    if (run(['--version'], 'utf8').trim() !== expected) throw new Error('Install pinned pnpm ' + expected + ' first');
    run(['install','--prod','--frozen-lockfile','--ignore-workspace','--config.node-linker=hoisted','--config.package-import-method=copy','--reporter=append-only']);
    assertPortableTree(path.join(lib, 'node_modules'));
    // These are build-only resolver manifests, not runtime files.
    fs.rmSync(path.join(lib,'pnpm-lock.yaml'), { force: true });
    fs.rmSync(path.join(lib,'node_modules','.modules.yaml'), { force: true });
    fs.rmSync(path.join(lib,'node_modules','.pnpm','lock.yaml'), { force: true });
    fs.writeFileSync(manifestPath, '{ "type": "module" }\n');
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
    installRuntime(...process.argv.slice(2));
}
