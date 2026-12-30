const vscode=require('vscode');
const fs=require('node:fs/promises');
const path=require('node:path');
const crypto=require('node:crypto');
const http=require('node:http');
const {execFile}=require('node:child_process');
const {promisify}=require('node:util');
const {proxyStart}=require('./proxy.cjs');
const {HostTransport}=require('./transport.cjs');
const {directHTML}=require('./direct.cjs');
const {formatReview,splitLocation,contained}=require('./review.cjs');
const git=promisify(execFile);
function configuredPort(){const p=vscode.workspace.getConfiguration('alma').get('port',23001);if(!Number.isInteger(p)||p<1024||p>65535)throw Error('Invalid Alma port');return p}
function request(method,route,body){
  return new Promise((resolve,reject)=>{
    const data=body===undefined?undefined:JSON.stringify(body);
    const r=http.request({hostname:'127.0.0.1',port:configuredPort(),path:route,method,headers:data?{'Content-Type':'application/json','Content-Length':Buffer.byteLength(data)}:{}},res=>{
      let bytes=0; const chunks=[];res.on('data',b=>{bytes+=b.length;if(bytes>32*1024*1024){res.destroy(Error('Response too large'));return}chunks.push(b)});
      res.on('end',()=>{try{const j=JSON.parse(Buffer.concat(chunks).toString());if(res.statusCode>=400)reject(Error(j.error?.message||j.error||('Alma HTTP '+res.statusCode)));else resolve(j)}catch(e){reject(e)}});res.on('error',reject)
    });r.setTimeout(10000,()=>r.destroy(Error('Alma server unavailable')));r.on('error',reject);r.end(data)
  })
}
const localFolders=()=>vscode.env.remoteName?[]:(vscode.workspace.workspaceFolders||[]).filter(w=>w.uri.scheme==='file');
const text=s=>String(s??'');
class Chat {
  constructor(context){this.context=context;this.projects=[];this.threads=[];this.active='';this.project='';this.waiters=new Map();this.ready=false;this.proxy=null;this.transport=null;this.refreshTimer=null;this.stages=[]}
  async resolveWebviewView(view){
    this.view=view;view.webview.options={enableScripts:true,localResourceRoots:[vscode.Uri.file(this.context.extensionPath)]};
    view.onDidDispose(()=>{clearInterval(this.refreshTimer);this.transport?.dispose();this.proxy?.close();this.proxy=null;this.view=null;this.ready=false;for(const w of this.waiters.values())w(false);this.waiters.clear()});
    view.webview.onDidReceiveMessage(m=>this.receive(m).catch(e=>vscode.window.showErrorMessage('Alma: '+e.message)));
    try{
      const dir=path.join(this.context.extensionPath,'web');
      await fs.access(path.join(dir,'index.html'));
      this.transport=new HostTransport(configuredPort(),m=>this.tell(m));
      view.webview.html=directHTML(view.webview,dir,p=>view.webview.asWebviewUri(vscode.Uri.file(p)).toString());
      const refresh=()=>this.refresh().catch(()=>this.tell({kind:'offline'}));
      view.onDidChangeVisibility(()=>{if(view.visible)void refresh()});
      this.refreshTimer=setInterval(()=>{if(view.visible)void refresh()},15000);
      await refresh();
    }catch(e){view.webview.html='<p style="font:13px sans-serif">Alma Web assets or server are unavailable. Run Alma, then use the build/install instructions in the extension README.</p>';vscode.window.showErrorMessage('Alma: '+e.message);}
  }
  tell(m){return this.view?.webview.postMessage(m)}
  async refresh(){
    const [projects,threads]=await Promise.all([request('GET','/api/workspaces?includeWorktrees=true'),request('GET','/api/threads?fields=list')]);
    this.projects=Array.isArray(projects)?projects:[];this.threads=Array.isArray(threads)?threads:[];
    const roots=await Promise.all(localFolders().map(w=>fs.realpath(w.uri.fsPath).catch(()=>'')));
    const matched=[];
    for(const w of this.projects){if(w.remoteHostId||!w.path)continue;const real=await fs.realpath(w.path).catch(()=>null);if(real&&roots.includes(real))matched.push(w.id)}
    if(!this.projects.some(w=>w.id===this.project))this.project=matched[0]||'';
    if(this.active&&!this.threads.some(t=>t.id===this.active)){this.active='';}
    this.tell({kind:'catalog',projects:this.projects.filter(w=>!w.remoteHostId).map(w=>({id:w.id,name:w.name,path:w.path,branch:w.worktreeBranch,parent:w.parentWorkspaceId})),threads:this.threads.map(t=>({id:t.id,title:t.title,workspaceId:t.workspaceId||'',busy:!!t.isGenerating})),project:this.project,active:this.active,remote:!!vscode.env.remoteName});
  }
  async receive(m){
    if(!m||typeof m!=='object')return;
    switch(m.kind){
      case 'transport':this.transport?.receive(m);break;
      case 'refresh':await this.refresh();break;
      case 'project':if(m.id===''||this.projects.some(w=>w.id===m.id&&!w.remoteHostId)){this.project=m.id;await this.refresh()}break;
      case 'open':if(typeof m.id==='string'&&this.threads.some(t=>t.id===m.id))await this.open(m.id);break;
      case 'addProject':{
        const roots=localFolders();if(!roots.length)throw Error('Open a local workspace first');const choice=await vscode.window.showQuickPick(roots.map(r=>({label:r.name,description:r.uri.fsPath,uri:r.uri})),{placeHolder:'Add this VS Code folder to Alma'});if(choice){const real=await fs.realpath(choice.uri.fsPath);let w=this.projects.find(i=>!i.remoteHostId&&i.path===real);if(!w)w=await request('POST','/api/workspaces',{path:real,name:choice.label});this.project=w.id;await this.refresh()}break;
      }
      case 'new':{
        const w=this.projects.find(w=>w.id===this.project&&!w.remoteHostId);if(!w)throw Error('Choose a local Alma project first');
        const t=await request('POST','/api/threads',{title:'New Chat',workspaceId:w.id});await this.refresh();await this.open(t.id);break;
      }
      case 'stage':if(['document-loaded','script-error','promise-rejection','wasm-loaded','wasm-instantiated','main-started','app-created','window-created','go-exited'].includes(m.value))this.stages.push(m.value);break;
      case 'ready':this.ready=true;try{await this.refresh();if(this.active)await this.open(this.active)}catch{this.tell({kind:'offline'})}break;
      case 'ack':if(typeof m.id==='string'){const resolve=this.waiters.get(m.id);if(resolve){this.waiters.delete(m.id);resolve(m.ok===true)}}break;
      case 'toolDiff':if(m.threadId===this.active&&typeof m.value==='string'&&m.value.length<=2*1024*1024)await openToolChange(this,JSON.parse(m.value));break;
      case 'file':case 'diff':if(m.threadId===this.active&&typeof m.value==='string'&&m.value.length<4096)await openLink(this,m.value,m.kind==='diff');break;
    }
  }
  async command(kind,threadId,value){
    if(!this.ready||!this.view)throw Error('Open Alma and wait for chat to load');
    const id=crypto.randomUUID();
    const result=new Promise(resolve=>{this.waiters.set(id,resolve);setTimeout(()=>{this.waiters.delete(id);resolve(false)},8000)});
    await this.tell({kind:'bridge',payload:{id,kind,threadId,value}});
    return result
  }
  async open(id){
    const t=this.threads.find(t=>t.id===id);
    if(!t||this.projects.find(w=>w.id===t.workspaceId)?.remoteHostId)throw Error('Remote Alma projects are not supported in this version');
    if(!await this.command('open',id,''))throw Error('Alma chat did not acknowledge selection');
    this.active=id;this.project=t.workspaceId||'';this.onActive?.();this.tell({kind:'active',id,project:this.project})
  }
  async insert(value,thread=this.active){
    if(!thread||thread!==this.active)throw Error('Select the review’s original Alma chat first');
    await vscode.commands.executeCommand('alma.chat.focus');
    if(!await this.command('draft',thread,value))throw Error('Draft not changed; select the target chat and try again');
  }
  async scope(){
    if(vscode.env.remoteName)throw Error('Editor file operations require local VS Code; SSH/WSL paths cannot be mapped to a local Alma server');
    const t=this.threads.find(t=>t.id===this.active),w=this.projects.find(w=>w.id===t?.workspaceId&&!w.remoteHostId);
    if(!w)throw Error('The selected Alma chat does not belong to a local project');
    const root=await fs.realpath(w.path);
    const editorRoots=await Promise.all(localFolders().map(f=>fs.realpath(f.uri.fsPath).catch(()=>'')));
    if(!editorRoots.includes(root))throw Error('Open the selected Alma worktree as a VS Code workspace first');
    return root
  }
}
function html(proxy){
  const nonce=crypto.randomBytes(16).toString('hex');
  return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'nonce-${nonce}'; style-src 'unsafe-inline'; frame-src ${proxy.origin}"><style>
  body{margin:0;display:flex;height:100vh;flex-direction:column;overflow:hidden;font:var(--vscode-font-size) var(--vscode-font-family);color:var(--vscode-foreground);background:var(--vscode-sideBar-background)}header{padding:8px;display:grid;gap:6px;border-bottom:1px solid var(--vscode-panel-border)}select,button{font:inherit;color:var(--vscode-dropdown-foreground);background:var(--vscode-dropdown-background);border:1px solid var(--vscode-dropdown-border);min-width:0;padding:4px}select{width:100%}.row{display:flex;gap:5px}.row select{flex:1}iframe{border:0;width:100%;flex:1;min-height:0}small{opacity:.75}</style></head><body><header><small id="status">Connecting to Alma…</small><select id="projects" aria-label="Alma project"></select><div class="row"><select id="threads" aria-label="Alma conversations"></select><button id="new" title="New chat">+</button><button id="addProject" title="Add VS Code workspace to Alma">Folder+</button><button id="refresh" title="Refresh projects and conversations">↻</button></div></header><iframe title="Alma chat" id="chat" src="${proxy.url}" sandbox="allow-scripts allow-same-origin allow-downloads" allow="clipboard-read; clipboard-write"></iframe><script nonce="${nonce}">
  const host=acquireVsCodeApi(),$=id=>document.getElementById(id),frame=$('chat'),origin=${JSON.stringify(proxy.origin)};let catalog={},ready=false;
  function options(select,items,value,empty){select.replaceChildren();if(empty){const opt=new Option(empty,'');select.add(opt)}for(const i of items)select.add(new Option(i.title,i.id));select.value=value||''}
  function draw(){const p=catalog.project||'';options($('projects'),(catalog.projects||[]).map(w=>({id:w.id,title:w.name+(w.branch?' · '+w.branch:''),path:w.path})),p,'Choose project');options($('threads'),(catalog.threads||[]).filter(t=>!p||t.workspaceId===p).map(t=>({id:t.id,title:(t.busy?'• ':'')+t.title})),catalog.active,'Select existing chat');$('new').disabled=!p||!ready;$('status').textContent=ready?(catalog.remote?'Connected · remote editor paths disabled':'Connected to existing Alma'):'Loading Alma renderer…'}
  $('projects').onchange=()=>host.postMessage({kind:'project',id:$('projects').value});$('threads').onchange=()=>{if($('threads').value)host.postMessage({kind:'open',id:$('threads').value})};$('new').onclick=()=>host.postMessage({kind:'new'});$('addProject').onclick=()=>host.postMessage({kind:'addProject'});$('refresh').onclick=()=>host.postMessage({kind:'refresh'});
  window.addEventListener('message',e=>{const m=e.data;if(e.source===frame.contentWindow && e.origin===origin && m?.alma===true){if(m.kind==='ready'){ready=true;draw()}if(['ready','ack','file','diff','toolDiff','stage'].includes(m.kind))host.postMessage(m);return}if(e.source===frame.contentWindow)return;if(m?.kind==='offline')$('status').textContent='Alma unavailable — start it, then refresh';if(m?.kind==='catalog'){catalog=m;draw()}if(m?.kind==='active'){catalog.active=m.id;catalog.project=m.project;draw()}if(m?.kind==='bridge')frame.contentWindow.postMessage({...m.payload,alma:true},origin)});
  host.postMessage({kind:'refresh'});
  </script></body></html>`
}
const before=new Map();
async function resolveFile(chat,raw){const root=await chat.scope(),loc=splitLocation(raw);if(!loc)throw Error('Unsupported link');const candidate=path.resolve(root,loc.value),file=await fs.realpath(candidate);if(!contained(root,file))throw Error('File is outside the selected Alma worktree');return {...loc,file,root}}
async function openLink(chat,raw,diff){
  const loc=await resolveFile(chat,raw);
  if(diff){
    const rel=path.relative(loc.root,loc.file).split(path.sep).join('/');
    let old;try{old=(await git('git',['-C',loc.root,'show','HEAD:'+rel],{maxBuffer:4*1024*1024,timeout:4000})).stdout}catch{old=''}
    const id=crypto.randomUUID();const uri=vscode.Uri.from({scheme:'alma-before',path:'/'+path.basename(loc.file),query:id});before.set(id,{text:old,file:loc.file,root:loc.root,side:'before'});if(before.size>64)before.delete(before.keys().next().value);
    await vscode.commands.executeCommand('vscode.diff',uri,vscode.Uri.file(loc.file),'Alma: '+rel);return
  }
  const doc=await vscode.workspace.openTextDocument(vscode.Uri.file(loc.file));
  const editor=await vscode.window.showTextDocument(doc);const line=Math.min(doc.lineCount-1,loc.line-1),col=Math.min(doc.lineAt(line).text.length,loc.col-1);editor.selection=new vscode.Selection(line,col,line,col);editor.revealRange(editor.selection)
}
async function openToolChange(chat,m){
  if(!m||typeof m.path!=='string'||typeof m.after!=='string'||(m.before!==null&&typeof m.before!=='string'))throw Error('Malformed recorded tool change');
  const root=await chat.scope(),loc=splitLocation(m.path);if(!loc)throw Error('Invalid tool file reference');
  const file=path.resolve(root,loc.value);if(!contained(root,file))throw Error('Tool change outside selected worktree');
  const parent=await fs.realpath(path.dirname(file));if(!contained(root,parent))throw Error('Tool change path resolves outside selected worktree');
  const label=m.excerpt?'excerpt':'recorded content';
  const make=(content,side)=>{const id=crypto.randomUUID();before.set(id,{text:content,file,root,side:'tool '+side+' '+label,excerpt:!!m.excerpt});if(before.size>64)before.delete(before.keys().next().value);return vscode.Uri.from({scheme:'alma-before',path:'/'+path.basename(file),query:id})};
  const next=make(m.after,'after');
  if(m.before===null){await vscode.window.showTextDocument(await vscode.workspace.openTextDocument(next));vscode.window.showInformationMessage('Only the recorded write is available; no previous content was recorded.');return}
  await vscode.commands.executeCommand('vscode.diff',make(m.before,'before'),next,'Alma tool change ('+label+'): '+path.relative(root,file));
}
async function selection(chat){
  const e=vscode.window.activeTextEditor;if(!e)throw Error('Open an editor first');
  const root=await chat.scope(),uri=e.document.uri,old=uri.scheme==='alma-before'?before.get(uri.query):null;
  if(uri.scheme!=='file'&&!old)throw Error('Select code in a local editor or Alma diff');
  const file=old?.file||await fs.realpath(uri.fsPath);if(!contained(root,file))throw Error('Selected file belongs to a different project');
  const sel=e.selection;let start=sel.start.line,end=sel.end.line;if(end>start&&sel.end.character===0)end--;
  const code=sel.isEmpty?e.document.lineAt(start).text:e.document.getText(sel);
  return {threadId:chat.active,path:path.relative(root,file).split(path.sep).join('/'),line:start+1,endLine:end+1,code:code.slice(0,20000),side:old?.side||'current'}
}
class Reviews {
  constructor(ctx,chat){this.ctx=ctx;this.chat=chat;this.items=ctx.workspaceState.get('alma.review',[]);this.change=new vscode.EventEmitter();this.onDidChangeTreeData=this.change.event;
    this.mark=vscode.window.createTextEditorDecorationType({isWholeLine:true,overviewRulerColor:new vscode.ThemeColor('editorWarning.foreground'),overviewRulerLane:vscode.OverviewRulerLane.Right,after:{contentText:'  ● review',color:new vscode.ThemeColor('editorWarning.foreground')}});
    this.controller=vscode.comments.createCommentController('almaReview','Alma Review');this.controller.commentingRangeProvider={provideCommentingRanges:async doc=>{try{const root=await chat.scope(),f=doc.uri.scheme==='alma-before'?before.get(doc.uri.query)?.file:doc.uri.scheme==='file'?doc.uri.fsPath:null;if(!f||!contained(root,await fs.realpath(f)))return [];return [new vscode.Range(0,0,doc.lineCount-1,doc.lineAt(doc.lineCount-1).text.length)]}catch{return []}}};
    ctx.subscriptions.push(this.mark,this.controller,this.change,vscode.window.onDidChangeVisibleTextEditors(()=>this.decorate()));
  }
  async decorate(){let root;try{root=await this.chat.scope()}catch{for(const e of vscode.window.visibleTextEditors)e.setDecorations(this.mark,[]);return}for(const e of vscode.window.visibleTextEditors){try{const old=e.document.uri.scheme==='alma-before'?before.get(e.document.uri.query):null,raw=old?.file||e.document.uri.fsPath,real=await fs.realpath(raw);const rel=path.relative(root,real).split(path.sep).join('/');const list=this.items.filter(i=>i.threadId===this.chat.active&&i.path===rel&&i.side===(old?.side||'current')).map(i=>({range:new vscode.Range(Math.min(i.line-1,e.document.lineCount-1),0,Math.min(i.endLine-1,e.document.lineCount-1),0),hoverMessage:i.comment}));e.setDecorations(this.mark,list)}catch{e.setDecorations(this.mark,[])}}}

  save(){this.ctx.workspaceState.update('alma.review',this.items);this.change.fire();void this.decorate()}
  getChildren(item){if(item?.group)return this.items.filter(c=>c.threadId===item.threadId&&c.path===item.path);if(item)return [];return [...new Map(this.items.map(c=>[c.threadId+'\0'+c.path,{group:true,path:c.path,threadId:c.threadId}])).values()]}
  getTreeItem(c){if(c.group){const t=new vscode.TreeItem(c.path,vscode.TreeItemCollapsibleState.Expanded);t.description=this.chat.threads.find(t=>t.id===c.threadId)?.title||c.threadId;return t}const t=new vscode.TreeItem(c.line+': '+c.comment);t.description=c.side;t.contextValue='almaComment';t.tooltip=c.code;t.command={command:'alma.review.jump',title:'Open comment location',arguments:[c]};return t}
}
function activate(ctx){
  const chat=new Chat(ctx),reviews=new Reviews(ctx,chat);chat.onActive=()=>{reviews.change.fire();void reviews.decorate()};
  ctx.subscriptions.push(vscode.window.registerWebviewViewProvider('alma.chat',chat,{webviewOptions:{retainContextWhenHidden:true}}),vscode.window.registerTreeDataProvider('alma.review',reviews),vscode.workspace.registerTextDocumentContentProvider('alma-before',{provideTextDocumentContent:uri=>before.get(uri.query)?.text||''}));
  const cmd=(id,fn)=>ctx.subscriptions.push(vscode.commands.registerCommand(id,(...args)=>Promise.resolve(fn(...args)).catch(e=>vscode.window.showErrorMessage('Alma: '+e.message))));
  cmd('alma.addSelection',async()=>{const c=await selection(chat);await chat.insert(c.path+':'+c.line+'-'+c.endLine+' ('+c.side+')\n\n'+c.code)});
  cmd('alma.addFile',async uri=>{uri=uri||vscode.window.activeTextEditor?.document.uri;if(!uri||uri.scheme!=='file')throw Error('Select a local file');const loc=await resolveFile(chat,uri.fsPath);const mt={'.png':'image/png','.jpg':'image/jpeg','.jpeg':'image/jpeg','.webp':'image/webp','.gif':'image/gif'}[path.extname(loc.file).toLowerCase()];
    if(mt){const st=await fs.stat(loc.file);if(st.size>10*1024*1024)throw Error('Select an image under 10 MB or paste it inside Alma');const value=JSON.stringify({Name:path.basename(loc.file),MediaType:mt,Base64:(await fs.readFile(loc.file)).toString('base64')});await vscode.commands.executeCommand('alma.chat.focus');if(!await chat.command('image',chat.active,value))throw Error('Image not attached')}
    else await chat.insert(loc.file.includes(' ')?'"'+loc.file+'"':loc.file)});
  cmd('alma.diff',async()=>{const c=await selection(chat);await openLink(chat,c.path,true)});
  cmd('alma.review.add',async()=>{const c=await selection(chat),comment=await vscode.window.showInputBox({prompt:'Review comment (not sent to Alma)'});if(!comment?.trim())return;reviews.items.push({...c,id:crypto.randomUUID(),comment});reviews.save()});
  cmd('alma.review.reply',async reply=>{
    if(!reply?.thread||!reply.text?.trim())return;
    const root=await chat.scope(),uri=reply.thread.uri,doc=await vscode.workspace.openTextDocument(uri),old=uri.scheme==='alma-before'?before.get(uri.query):null;
    if(uri.scheme!=='file'&&!old)throw Error('Unsupported review file');
    const file=old?.file||await fs.realpath(uri.fsPath);if(!contained(root,file))throw Error('Review target outside selected worktree');
    const range=reply.thread.range;if(!range)throw Error('Select a code line for this review');const line=range.start.line+1,endLine=range.end.line+1;
    reviews.items.push({id:crypto.randomUUID(),threadId:chat.active,path:path.relative(root,file).split(path.sep).join('/'),line,endLine,side:old?.side||'current',code:doc.getText(range).slice(0,20000)||doc.lineAt(range.start.line).text,comment:reply.text});
    reviews.save();reply.thread.dispose();
  });
  cmd('alma.review.edit',async c=>{const comment=await vscode.window.showInputBox({value:c.comment,prompt:'Edit review comment'});if(comment?.trim()){c.comment=comment;reviews.save()}});
  cmd('alma.review.remove',c=>{reviews.items=reviews.items.filter(i=>i.id!==c.id);reviews.save()});
  cmd('alma.review.jump',async c=>{if(c.threadId!==chat.active)throw Error('Select the original Alma conversation');if(c.side?.startsWith('tool '))throw Error('Historical excerpt line numbers are not whole-file line numbers; reopen the tool change to review it');await openLink(chat,c.path+':'+c.line,c.side==='before')});
  cmd('alma.review.insert',async c=>{await chat.insert(formatReview([c]),c.threadId)});
  cmd('alma.review.insertAll',async()=>{const all=reviews.items.filter(c=>c.threadId===chat.active);if(!all.length)throw Error('No review comments for this conversation');await chat.insert(formatReview(all))});
  ctx.subscriptions.push({dispose:()=>{clearInterval(chat.refreshTimer);chat.transport?.dispose();chat.proxy?.close()}});
  if(ctx.extensionMode===vscode.ExtensionMode.Test)return {chat,reviews};
}
module.exports={activate,deactivate(){}};
