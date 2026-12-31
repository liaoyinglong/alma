// Solid 2 Webview build and VSIX packaging. Runtime contains the generated
// browser bundle, not build tooling, node_modules, or Alma's native renderer.
const fs=require('node:fs'),path=require('node:path'),cp=require('node:child_process');
const here=__dirname,ui=path.join(here,'ui'),generated=path.join(here,'media');
const run=(name,args,cwd=here)=>{const r=cp.spawnSync(process.platform==='win32'?name+'.cmd':name,args,{cwd,stdio:'inherit',shell:process.platform==='win32'});if(r.status!==0)process.exit(r.status??1)};
run('pnpm',['install','--frozen-lockfile','--ignore-scripts'],ui);
run('pnpm',['run','typecheck'],ui);
run('pnpm',['run','build'],ui);
for(const [pkg,file] of [['marked','MARKED-LICENSE.md'],['solid-js','SOLID-LICENSE'],['@solidjs/web','SOLID-WEB-LICENSE']]){
 const base=path.join(ui,'node_modules',pkg),source=['LICENSE','LICENSE.md','LICENSE.txt'].find(n=>fs.existsSync(path.join(base,n)));
 if(!source)throw Error('Missing dependency license: '+pkg);
 fs.copyFileSync(path.join(base,source),path.join(generated,file));
}
fs.copyFileSync(path.resolve(here,'../../LICENSE'),path.join(here,'LICENSE'));
// Some supported VS Code versions run a pre-Node-22 extension host. The
// locally pinned ws runtime (including license) is packaged, no network in
// the Webview and no dependency resolution when the extension starts.
fs.rmSync(path.join(generated,'ws'),{recursive:true,force:true});
fs.cpSync(path.join(ui,'node_modules','ws'),path.join(generated,'ws'),{recursive:true,dereference:true});

// Same authoritative Lite skill policy as the desktop and backend, in the VSIX.
const profile=path.resolve(here,'../../server-go/internal/liteprofile');
fs.writeFileSync(path.join(generated,'lite-skill-policy.json'),JSON.stringify({excluded:JSON.parse(fs.readFileSync(path.join(profile,'excluded-skills.json'))),optional:JSON.parse(fs.readFileSync(path.join(profile,'optional-skills.json')))}));

run('pnpm',['dlx','@vscode/vsce','package','--no-dependencies','--allow-missing-repository','--out',path.join(here,'alma-lite.vsix')]);
