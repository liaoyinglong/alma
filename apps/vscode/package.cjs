// Build a small local-only VSIX. Only the Markdown tokenizer is bundled.
const fs=require('node:fs'),path=require('node:path'),cp=require('node:child_process');
const here=__dirname,generated=path.join(here,'media'),deps=path.join(here,'.build-deps');
const run=(name,args,cwd=here)=>{const r=cp.spawnSync(process.platform==='win32'?name+'.cmd':name,args,{cwd,stdio:'inherit',shell:process.platform==='win32'});if(r.status!==0)process.exit(r.status??1)};
fs.mkdirSync(generated,{recursive:true});
run('npm',['install','--prefix',deps,'--ignore-scripts','--no-audit','--no-fund','--save-exact','marked@16.4.2']);
const marked=path.join(deps,'node_modules','marked');
fs.copyFileSync(path.join(marked,'lib','marked.umd.js'),path.join(generated,'marked.umd.js'));
fs.copyFileSync(path.join(marked,'LICENSE.md'),path.join(generated,'MARKED-LICENSE.md'));
fs.copyFileSync(path.resolve(here,'../../LICENSE'),path.join(here,'LICENSE'));
run('pnpm',['dlx','@vscode/vsce','package','--no-dependencies','--allow-missing-repository','--out',path.join(here,'alma-lite.vsix')]);
