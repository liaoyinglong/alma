import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { parse } from 'yaml';
import { spawnSync } from 'node:child_process';
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
// First-party shell commands, not package names, npm registry references,
// or examples in arbitrary user prose. Match a command at a shell boundary.
export const forbidden = /(?:^|[;&|\n(]|\$\(|\bthen\s|\bdo\s)\s*(?:[A-Za-z_][\w]*=[^\s]+\s+)*(?:(?:sudo|command|exec)\s+)?(?:(?:npm|npx|yarn)(?:\.cmd)?(?:\s|$)|bun\s+(?:install|add|x|run)\b)/m;
export const violations = command => typeof command === 'string' && forbidden.test(command);
// MV3 extensions currently have no JS package manifests. If they ever gain
// one, use the same pinned pnpm and validate actual first-party scripts.
export function extensionPackageIssues(pkg, pinned) {
    const issues=[];
    if(pkg.packageManager!==pinned) issues.push('packageManager must equal '+pinned);
    for(const [name, command] of Object.entries(pkg.scripts || {}))
        if(violations(command)) issues.push('scripts.'+name);
    return issues;
}

function inspect() {
    const errors=[];
    const check=(file, where, command) => { if (violations(command)) errors.push(file+': '+where); };
    const packages=['package.json','apps/vscode/ui/package.json','apps/vscode/package.json','relay-server/package.json','share-server/package.json','status/package.json','website/docs-src/package.json'];
    for(const file of packages){
        const pkg=JSON.parse(fs.readFileSync(path.join(root,file),'utf8'));
        for(const [name, command] of Object.entries(pkg.scripts || {})) check(file,'scripts.'+name,command);
    }
    const pinned=JSON.parse(fs.readFileSync(path.join(root,'package.json'),'utf8')).packageManager;
    for(const file of ['electron/chrome-extension/package.json','electron/chrome-extension-store/package.json']){
        if(!fs.existsSync(path.join(root,file))) continue;
        const pkg=JSON.parse(fs.readFileSync(path.join(root,file),'utf8'));
        for(const issue of extensionPackageIssues(pkg,pinned)) errors.push(file+': '+issue);
    }
    for(const name of fs.readdirSync(path.join(root,'.github/workflows'))){
        if(!/\.ya?ml$/.test(name))continue;
        const file='.github/workflows/'+name, doc=parse(fs.readFileSync(path.join(root,file),'utf8'));
        for(const [name,job] of Object.entries(doc.jobs || {})){
            for(const step of job.steps || []) {
                check(file,name+'/'+(step.name || 'run'),step.run);
                if(step.with?.cache==='npm'||step.with?.cache==='yarn') errors.push(file+': '+name+' non-pnpm cache');
            }
        }
    }
    const hooks=parse(fs.readFileSync(path.join(root,'.pre-commit-config.yaml'),'utf8'));
    for(const repo of hooks.repos || [])for(const hook of repo.hooks || []) check('.pre-commit-config.yaml',hook.id,hook.entry);
    for(const name of fs.readdirSync(path.join(root,'desktop-native/scripts'))) if(name.endsWith('.ps1')){
        const file='desktop-native/scripts/'+name;
        for(const [i,line] of fs.readFileSync(path.join(root,file),'utf8').split(/\r?\n/).entries()){
            if(!line.trimStart().startsWith('#'))check(file,'line '+(i+1),line);
        }
    }
    const files=spawnSync('git',['ls-files'],{cwd:root,encoding:'utf8'});
    if(files.status!==0)throw new Error('git ls-files failed');
    for(const file of files.stdout.split('\n')) if(/(^|\/)(?:package-lock\.json|yarn\.lock|bun\.lockb?)$/.test(file)&&!/(?:^|\/)(?:third_party|testdata|fixtures)\//.test(file)&&fs.existsSync(path.join(root,file)))errors.push(file+': use a pnpm lockfile');
    if(errors.length){console.error(errors.join('\n'));process.exitCode=1;}
    else console.log('First-party package-manager policy passed');
}
if(process.argv[1]&&path.resolve(process.argv[1])===fileURLToPath(import.meta.url))inspect();
