// Build a VSIX through vsce. Compiled Web resources are copied, not committed.
const fs=require('node:fs');
const path=require('node:path');
const cp=require('node:child_process');
const here=__dirname;
const web=path.resolve(here,'../../desktop-native/build/web');
if(!fs.existsSync(path.join(web,'index.html')))throw Error('Run pnpm build:web first');
const generated=path.join(here,'web');
// Only this generated, ignored output directory is replaced, so successive
// builds do not accumulate old content-hashed WASM payloads.
fs.rmSync(generated,{recursive:true,force:true});
fs.cpSync(web,generated,{recursive:true});
// FontFace uses URL loads which cannot pass through our JS fetch shim.
// VSIX itself deflates these fonts, so store the directly usable .ttf only.
const zlib=require('node:zlib');
for(const n of fs.readdirSync(generated).filter(n=>n.endsWith('.ttf.gz'))){
 const f=path.join(generated,n);
 fs.writeFileSync(f.slice(0,-3),zlib.gunzipSync(fs.readFileSync(f)));
 fs.unlinkSync(f);
}
fs.copyFileSync(path.resolve(here,'../../LICENSE'),path.join(here,'LICENSE'));
const args=['dlx','@vscode/vsce','package','--no-dependencies','--allow-missing-repository','--out',path.join(here,'alma-lite.vsix')];
const r=cp.spawnSync(process.platform==='win32'?'pnpm.cmd':'pnpm',args,{cwd:here,stdio:'inherit',shell:process.platform==='win32'});
process.exit(r.status??1);
