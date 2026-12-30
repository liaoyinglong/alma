// Solid 2 Webview build and VSIX packaging. Runtime contains the generated
// browser bundle, not build tooling, node_modules, or Alma's native renderer.
const fs=require('node:fs'),path=require('node:path'),cp=require('node:child_process');
const here=__dirname,ui=path.join(here,'ui'),generated=path.join(here,'media');
const run=(name,args,cwd=here)=>{const r=cp.spawnSync(process.platform==='win32'?name+'.cmd':name,args,{cwd,stdio:'inherit',shell:process.platform==='win32'});if(r.status!==0)process.exit(r.status??1)};
run('npm',['ci','--ignore-scripts','--no-audit','--no-fund'],ui);
run('npm',['run','typecheck'],ui);
run('npm',['run','build'],ui);
for(const [pkg,file] of [['marked','MARKED-LICENSE.md'],['solid-js','SOLID-LICENSE'],['@solidjs/web','SOLID-WEB-LICENSE']]){
 const base=path.join(ui,'node_modules',pkg),source=['LICENSE','LICENSE.md','LICENSE.txt'].find(n=>fs.existsSync(path.join(base,n)));
 if(!source)throw Error('Missing dependency license: '+pkg);
 fs.copyFileSync(path.join(base,source),path.join(generated,file));
}
fs.copyFileSync(path.resolve(here,'../../LICENSE'),path.join(here,'LICENSE'));
run('pnpm',['dlx','@vscode/vsce','package','--no-dependencies','--allow-missing-repository','--out',path.join(here,'alma-lite.vsix')]);
