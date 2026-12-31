"""Compare locally produced Full/Lite distribution trees or staged profile resources.
Usage: python3 scripts/audit-package-profile.py PRODUCT FULL_DIR LITE_DIR REPORT_DIR [--resources-only]
For complete distributions roots must be the unpacked product directories, not their resources/.
Only paths, sizes and digests are recorded. No uploads or network I/O.
"""
import argparse, gzip, hashlib, json, os, pathlib, tarfile

def inventory(root):
    items = {}
    for base, dirs, files in os.walk(root):
        for name in sorted(files + [d for d in dirs if (pathlib.Path(base) / d).is_symlink()]):
            p = pathlib.Path(base) / name
            rel = p.relative_to(root).as_posix()
            if p.is_symlink():
                items[rel] = {'link': os.readlink(p)}
            elif p.is_file():
                with p.open('rb') as f: sha = hashlib.file_digest(f, 'sha256').hexdigest()
                items[rel] = {'bytes': p.stat().st_size, 'sha256': sha}
    return dict(sorted(items.items()))

def archive(root, out, omit):
    # Same tar layout and gzip settings for both builds. This measures packaged
    # content without CI filesystem times or differently named top directories.
    def normalize(info):
        if info.name.removeprefix('./') in omit: return None
        info.uid = info.gid = info.mtime = 0
        info.uname = info.gname = ''
        return info
    with out.open('wb') as raw, gzip.GzipFile(filename='', fileobj=raw, mode='wb', mtime=0, compresslevel=6) as gz, tarfile.open(fileobj=gz, mode='w|') as t:
        t.add(root, arcname='.', filter=normalize)
    return out.stat().st_size

def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('product', choices=['server','desktop'])
    for key in ['full', 'lite', 'out']: ap.add_argument(key, type=pathlib.Path)
    ap.add_argument('--resources-only', action='store_true')
    a=ap.parse_args(); a.out.mkdir(parents=True,exist_ok=True)
    repo=pathlib.Path(__file__).resolve().parents[1]
    policy=repo/'server-go/internal/liteprofile'
    source=repo/'electron/skills/bundled'
    excluded_list=json.loads((policy/'excluded-skills.json').read_text())
    optional_list=json.loads((policy/'optional-skills.json').read_text())
    excluded,optional=set(excluded_list),set(optional_list)
    lite_only=set(json.loads((policy/'lite-only-skills.json').read_text()))
    core={'alma-guide','chrome-relay','programmatic-tools','references','system-info','todo','web-fetch','web-search'}
    retained=core | optional
    all_names={p.name for p in source.iterdir() if p.is_dir()}
    # Every upstream skill must belong to exactly one class. New/unclassified
    # skills or stale/duplicated rules fail the audit rather than silently ship.
    if len(excluded)!=len(excluded_list) or len(optional)!=len(optional_list) or core&optional or retained&excluded or all_names!=retained|excluded or not lite_only<=retained:
        raise SystemExit('Invalid skill policy: missing='+str(sorted(all_names-(retained|excluded)))+' stale='+str(sorted((retained|excluded)-all_names))+' overlap='+str(sorted((core&optional)|(retained&excluded))))
    source_files=inventory(source)
    summaries, manifests = {}, {}
    for profile,root in [('full',a.full),('lite',a.lite)]:
        root=root.resolve()
        if not root.is_dir() or a.out.resolve().is_relative_to(root): raise SystemExit('Invalid stage or output inside stage')
        manifest=inventory(root)
        for relative, item in manifest.items():
            if 'link' in item:
                try:
                    target=(root/relative).resolve(strict=True)
                except (OSError, RuntimeError):
                    raise SystemExit('Broken packaged link: '+relative)
                if not target.is_relative_to(root):
                    raise SystemExit('Packaged link escapes distribution: '+relative)
        markers=[p for p in manifest if p.split('/')[-1] == 'ALMA_BUILD_PROFILE']
        if len(markers)!=1 or (root/markers[0]).read_text().strip()!=profile: raise SystemExit('Missing/incorrect build marker: '+str(markers))
        resources=(root/markers[0]).parent
        full = profile == 'full'
        if not a.resources_only:
            server=resources.parent
            required=[server/'lib/server.mjs',server/'lib/jpegEncoder.worker.js',server/'lib/messageScan.worker.js',server/'go/alma-server']
            if full:
                required += [resources/'web/index.html', server/'lib/tui.mjs', server/'lib/presentationRenderer.worker.js', server/'lib/presentationCompiler.worker.js', server/'lib/presentationMaterialExtractor.worker.js', server/'lib/embedding.worker.js']
            elif (resources/'web').exists() or (server/'lib/tui.mjs').exists():
                raise SystemExit('Unexpected standalone Web/TUI in Lite package')
            required += [root/'bin/alma-server' if a.product=='server' else root/('alma' if full else 'd-alma')]
            for p in ['lib/whisper.worker.js', 'lib/embedding.worker.js', 'lib/presentationCompiler.worker.js', 'lib/presentationRenderer.worker.js', 'lib/presentationMaterialExtractor.worker.js', 'lib/node_modules/@huggingface/transformers/package.json', 'lib/node_modules/onnxruntime-node/package.json', 'lib/node_modules/onnxruntime-common/package.json', 'lib/node_modules/sharp/package.json', 'lib/node_modules/discord.js/package.json']:
                if (server/p).is_file()!=full: raise SystemExit('Wrong server package dependency: '+p)
            if not full:
                for tool in ['bun', 'rtk']:
                    if not (resources/tool/tool).is_file(): raise SystemExit('Missing shared Lite vendor: '+tool)
                for unwanted in ['uv', 'lark-cli']:
                    if (resources/unwanted).exists(): raise SystemExit('Unexpected Lite vendor: '+unwanted)
                node_modules = server/'lib/node_modules'
                for required_runtime in ['jieba-wasm/pkg/nodejs/jieba_rs_wasm_bg.wasm','better-sqlite3/build/Release/better_sqlite3.node']:
                    if not (node_modules/required_runtime).is_file(): raise SystemExit('Missing Lite runtime: '+required_runtime)
                for variant in ['web','deno','bundler']:
                    if (node_modules/'jieba-wasm/pkg'/variant).exists(): raise SystemExit('Unexpected Jieba variant: '+variant)
                if list((node_modules/'node-pty').rglob('*.pdb')): raise SystemExit('Unexpected node-pty debug symbols in Lite')
                for entry in (node_modules/'node-pty/prebuilds').glob('*'):
                    if entry.name.startswith(('darwin-', 'win32-', 'linux-arm64', 'linux-ia32')):
                        raise SystemExit('Unexpected foreign node-pty prebuild: '+entry.name)
                for binary in ['OpenConsole.exe', 'conpty.dll']:
                    if list((node_modules/'node-pty/third_party/conpty').glob('*/win10-*/'+binary)):
                        raise SystemExit('Unexpected Windows ConPTY binary in Linux Lite')
                for helper in ['fontlist','fontlist2']:
                    if (node_modules/'font-list/libs/darwin'/helper).exists():
                        raise SystemExit('Unexpected macOS font helper in Linux Lite')
                for pkg in ['bufferutil','utf-8-validate']:
                    for subdir in (node_modules/pkg/'prebuilds').glob('*'):
                        if subdir.name.startswith(('darwin-', 'win32-', 'linux-arm64', 'linux-ia32')) and list(subdir.glob('*.node')):
                            raise SystemExit('Unexpected foreign prebuild: '+str(subdir))
                if (node_modules/'better-sqlite3/deps').exists() or (node_modules/'better-sqlite3/src').exists():
                    raise SystemExit('Unexpected SQLite native sources in Lite')
                fugood = server/'lib/node_modules/@fugood'
                if (fugood/'whisper.node').exists() or any(fugood.glob('node-whisper-*')):
                    raise SystemExit('Unexpected Whisper binary in Lite package')
            if a.product=='desktop':
                for p in ['lib/node_modules/@fugood/whisper.node/package.json','lib/node_modules/@fugood/node-whisper-linux-x64/package.json']:
                    if (server/p).is_file()!=full: raise SystemExit('Wrong desktop speech runtime: '+p)
            for p in required:
                if not p.is_file() or not p.stat().st_size: raise SystemExit('Not a complete Linux artifact: '+str(p))
        skillroot=resources/'bundled-skills'
        skillnames={p.name for p in skillroot.iterdir() if p.is_dir()}
        expected=(all_names-lite_only) if full else retained
        if skillnames!=expected:
            raise SystemExit('Wrong '+profile+' skill inventory: missing='+str(sorted(expected-skillnames))+' unexpected='+str(sorted(skillnames-expected)))
        # Compare every retained file, not just directory names. The build
        # resource copier preserves bytes; absence or modification fails.
        expected_skill_files={p:v for p,v in source_files.items() if p.split('/')[0] in expected}
        actual_skill_files=inventory(skillroot)
        if actual_skill_files!=expected_skill_files:
            raise SystemExit('Wrong '+profile+' skill payload: missing='+str(sorted(expected_skill_files.keys()-actual_skill_files.keys()))+' unexpected='+str(sorted(actual_skill_files.keys()-expected_skill_files.keys()))+' changed='+str(sorted(k for k in actual_skill_files.keys()&expected_skill_files.keys() if actual_skill_files[k]!=expected_skill_files[k])))
        if (resources/'tts/main.py').exists()!=full: raise SystemExit('Unexpected TTS resource')
        if inventory(resources/'chrome-extension')!=inventory(repo/'electron/chrome-extension'):
            raise SystemExit('Missing or modified shared Chrome extension payload')
        if (resources/'chrome-extension/config.json').exists(): raise SystemExit('A paired extension config must never ship')
        if not full and ((resources/'web').exists() or (resources/'cli/tui.mjs').exists()):
            raise SystemExit('Unexpected standalone Web/TUI in Lite resources')
        if not a.resources_only and a.product=='desktop' and (resources/'cli/tui.mjs').is_file()!=full:
            raise SystemExit('Wrong desktop TUI resource')
        if not a.resources_only and a.product=='desktop' and (resources/'cli/alma-computer-use-mcp.mjs').is_file()!=full:
            raise SystemExit('Wrong desktop managed MCP resource')
        if not (resources/'cli/alma').is_file(): raise SystemExit('Missing shared CLI')
        manifests[profile]=manifest
        (a.out/(profile+'-manifest.json')).write_text(json.dumps(manifest,indent=2)+'\n')
        # mygo puts distributable archives NEXT TO the native Linux executable.
        # Inventory them, but do not charge the installed payload twice.
        downloads = {k:v for k,v in manifest.items() if a.product=='desktop' and not a.resources_only
                     and '/' not in k and k.lower().endswith(('.tar.gz','.tar.xz','.tgz','.zip','.deb','.rpm','.appimage','.blockmap'))}
        payload={k:v for k,v in manifest.items() if k not in downloads}
        summaries[profile]={'files':len(payload),'file_bytes':sum(x.get('bytes',0) for x in payload.values()),
              'tar_gz_bytes':archive(root,a.out/(profile+'.tar.gz'),downloads),'skills':len(skillnames),'skill_names':sorted(skillnames),
              'separate_distributables':downloads}
    full,lite=manifests['full'],manifests['lite']
    removed=sorted(full.keys()-lite.keys()); added=sorted(lite.keys()-full.keys())
    changed=sorted(k for k in full.keys()&lite.keys() if full[k]!=lite[k])
    result={'scope':'profile resources only' if a.resources_only else 'complete Linux distribution','product':a.product, 'profiles':summaries,'removed':removed,'added':added,'changed':changed}
    (a.out/'comparison.json').write_text(json.dumps(result,indent=2)+'\n')
    print(json.dumps({k:v for k,v in result.items() if k not in ('removed','added','changed')},indent=2))
if __name__=='__main__': main()
