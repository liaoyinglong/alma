const fs=require('node:fs');
const path=require('node:path');
const crypto=require('node:crypto');
function directHTML(webview,dir,toUri){
 const index=fs.readFileSync(path.join(dir,'index.html'),'utf8');
 const names=JSON.parse(index.match(/window\.almaFiles\s*=\s*(\{[^\n]+\})/)[1]);
 const all=fs.readdirSync(dir);const wasm=all.find(n=>/^alma\..*\.wasm\.gz$/.test(n)),loader=all.find(n=>/^wasm_exec\..*\.js$/.test(n));
 if(!wasm||!loader)throw Error('Alma WASM bundle missing');
 const gzip=[toUri(path.join(dir,wasm))],files={};
 for(const [name,file] of Object.entries(names)){const gz=all.includes(file+'.gz'),actual=gz?file+'.gz':file;const uri=toUri(path.join(dir,actual));files[name]=uri;if(gz)gzip.push(uri)}
 const cfg={files,gzip,wasm:gzip[0]},nonce=crypto.randomBytes(16).toString('hex'),runtime=toUri(path.join(dir,'../webview-runtime.js')),mailbox=toUri(path.join(dir,'../bridge-mailbox.js'));
 return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'nonce-${nonce}' ${webview.cspSource} 'wasm-unsafe-eval'; style-src 'unsafe-inline'; connect-src ${webview.cspSource}; img-src ${webview.cspSource} data: blob:; font-src ${webview.cspSource} data:; worker-src blob:; media-src blob: data:; object-src 'none'"><style>html{height:100%;overflow:hidden}body{box-sizing:border-box;padding:0;margin:0;display:flex;height:100%;flex-direction:column;overflow:hidden;font:var(--vscode-font-size) var(--vscode-font-family);color:var(--vscode-foreground);background:var(--vscode-sideBar-background)}header{padding:8px;display:grid;gap:6px;border-bottom:1px solid var(--vscode-panel-border)}select,button{font:inherit;color:var(--vscode-dropdown-foreground);background:var(--vscode-dropdown-background);border:1px solid var(--vscode-dropdown-border);min-width:0;padding:4px}select{width:100%}.row{display:flex;gap:5px}.row select{flex:1}#mygo{position:relative;overflow:hidden;flex:1;min-height:0;min-width:0;height:0}small{opacity:.75}</style></head><body><header><small id="status">Loading Alma renderer…</small><select id="projects" aria-label="Alma project"></select><div class="row"><select id="threads" aria-label="Alma conversations"></select><button id="new" title="New chat">+</button><button id="addProject" title="Add current workspace">Folder+</button><button id="refresh" title="Refresh">↻</button></div></header><div id="mygo"></div><script nonce="${nonce}">window.almaConfig=${JSON.stringify(cfg)}</script><script nonce="${nonce}" src="${mailbox}"></script><script nonce="${nonce}" src="${runtime}"></script><script nonce="${nonce}" src="${toUri(path.join(dir,loader))}"></script><script nonce="${nonce}">almaBoot()</script></body></html>`
}
module.exports={directHTML};
