// Executed by the actual VS Code extension test host on an isolated runner.
const vscode=require('vscode'),assert=require('node:assert/strict'),http=require('node:http'),path=require('node:path'),fs=require('node:fs/promises');
const {WebSocketServer}=require('./.deps/node_modules/ws');
const {execFile}=require('node:child_process');
const {promisify}=require('node:util');
const exec=promisify(execFile);
const pause=ms=>new Promise(r=>setTimeout(r,ms));
async function until(fn,name,max=90000){const start=Date.now();while(Date.now()-start<max){if(await fn())return Date.now()-start;await pause(150)}throw Error('Timed out: '+name)}
async function run(){
 const root=vscode.workspace.workspaceFolders[0].uri.fsPath;
 const thread={id:'fixture-thread',title:'Review checkout',model:'fixture:model',workspaceId:'fixture-project',createdAt:new Date().toISOString(),updatedAt:new Date().toISOString(),isGenerating:false};
 const message=(id,role,content,depth)=>({id,threadId:thread.id,metadata:{depth},message:{id,role,parts:[{type:'text',text:content}]}});
 const messages=[message('m1','user','Review this change in src/App.tsx.',0),message('m2','assistant','The implementation is in [src/App.tsx:2](src/App.tsx:2).\n\nUse the existing shared type.',1)];
 const workspaces=[{id:'fixture-project',name:'Alma demo checkout',path:root,showInList:true}];
 const requests=[];
 const server=http.createServer((req,res)=>{
  requests.push([req.method,req.url]);
  res.setHeader('Content-Type','application/json');
  const u=new URL(req.url,'http://localhost');
  if(u.pathname==='/api/workspaces')res.end(JSON.stringify(workspaces));
  else if(u.pathname==='/api/threads')res.end(JSON.stringify([thread]));
  else if(u.pathname==='/api/threads/'+thread.id)res.end(JSON.stringify({...thread,messages}));
  else if(u.pathname==='/api/models')res.end(JSON.stringify({data:[{id:'model',name:'Test Model',providerId:'fixture',providerName:'Fixture',providerType:'openai',capabilities:{reasoning:true,vision:true}}]}));
  else if(u.pathname==='/api/settings')res.end('{}');
  else if(u.pathname==='/api/workspaces/'+workspaces[0].id)res.end(JSON.stringify(workspaces[0]));
  else if(u.pathname.includes('/api/handoff/'))res.end('[]');
  else res.end('[]');
 });
 const wss=new WebSocketServer({noServer:true}),threadSockets=new Set();
 server.on('upgrade',(r,s,h)=>wss.handleUpgrade(r,s,h,ws=>{if(r.url==='/ws/threads'){threadSockets.add(ws);ws.on('close',()=>threadSockets.delete(ws))}ws.on('message',raw=>requests.push(['WS',raw.toString()]));wss.emit('connection',ws,r)}));
 await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve)});
 try{
   await vscode.workspace.getConfiguration('alma').update('port',server.address().port,vscode.ConfigurationTarget.Global);
   const ext=vscode.extensions.getExtension('alma-local.alma-lite');
   const {chat,reviews}=await ext.activate();
   await vscode.workspace.getConfiguration('diffEditor').update('renderSideBySide',true,vscode.ConfigurationTarget.Global);
   await vscode.workspace.getConfiguration('diffEditor').update('useInlineViewWhenSpaceIsLimited',false,vscode.ConfigurationTarget.Global);
   await vscode.commands.executeCommand('workbench.action.closeAuxiliaryBar').then(()=>{},()=>{});
   const started=Date.now();console.log('Alma phase: focus view');await vscode.commands.executeCommand('alma.chat.focus');console.log('Alma phase: view focused');
   let wait;try {
     await until(()=>!!chat.transport,'local transport created',20000);
     await pause(3000);
     if(process.env.ALMA_VSCODE_SHOTS)await exec('import',['-window','root',path.join(process.env.ALMA_VSCODE_SHOTS,'vscode-startup.png')]);
     wait=await until(()=>chat.ready,'WASM renderer bridge ready');
   } catch(error) {
     console.log('Alma startup diagnostic',JSON.stringify({view:!!chat.view,ready:chat.ready,stages:chat.stages,counts:chat.transport?.counts}));
     if(process.env.ALMA_VSCODE_SHOTS)await exec('import',['-window','root',path.join(process.env.ALMA_VSCODE_SHOTS,'vscode-startup-failure.png')]).catch(()=>{});
     throw error;
   }
   console.log('WASM bridge ready in '+wait+' ms');
   await until(()=>chat.threads.some(t=>t.id===thread.id),'thread list');
   console.log('Alma phase: open thread');await chat.open(thread.id);console.log('Alma phase: open ack');
   await until(()=>requests.some(r=>r[1].startsWith('/api/threads/'+thread.id+'?'))||requests.some(r=>r[1]==='/api/threads/'+thread.id),'real renderer requests thread');
   console.log('Alma phase: draft insertion');await chat.insert('Existing unsent text');
   console.log('First acknowledged draft after '+(Date.now()-started)+' ms');
   console.log('Alma phase: native editor');await chat.receive({kind:'file',threadId:thread.id,value:'src/App.tsx:2'});
   assert.equal(vscode.window.activeTextEditor.document.uri.fsPath,path.join(root,'src/App.tsx'));
   assert.equal(vscode.window.activeTextEditor.selection.start.line,1);
   const dir=process.env.ALMA_VSCODE_SHOTS;
   async function shot(name){if(dir){await pause(900);await exec('import',['-window','root',path.join(dir,name+'.png')])}}
   await shot('vscode-before');
   reviews.items.push({id:'fixture-comment',threadId:thread.id,path:'src/App.tsx',line:2,endLine:2,side:'current',code:'const count = 1;',comment:'Reuse the existing shared type.'});reviews.save();
   await vscode.commands.executeCommand('alma.review.focus');
   console.log('Alma phase: review insert');await vscode.commands.executeCommand('alma.review.insertAll');
   await shot('vscode-review-inserted');
   assert.equal(requests.filter(r=>r[0]==='WS'&&r[1].includes('generate_response')).length,0,'review must not send');
   console.log('Alma phase: Git diff');await chat.receive({kind:'diff',threadId:thread.id,value:'src/App.tsx'});
   await shot('vscode-native-diff');
   console.log('Alma phase: historical diff');await chat.receive({kind:'toolDiff',threadId:thread.id,value:JSON.stringify({path:'src/App.tsx',before:'const count = 0;\n',after:'const count = 1;\n',excerpt:true})});
   await until(()=>vscode.window.visibleTextEditors.some(e=>e.document.uri.scheme==='alma-before'&&e.document.getText().includes('count = 0')),'recorded before excerpt');
   assert(vscode.window.visibleTextEditors.some(e=>e.document.uri.scheme==='alma-before'&&e.document.getText().includes('count = 1')));
   await shot('vscode-recorded-tool-diff');
   const old=vscode.window.visibleTextEditors.find(e=>e.document.uri.scheme==='alma-before'&&e.document.getText().includes('count = 0'));
   const original=old.document.uri;
   console.log('Alma phase: historical diff rendered; reveal old side');
   await vscode.commands.executeCommand('workbench.action.closeActiveEditor');
   const beforeDoc=await vscode.workspace.openTextDocument(original);
   const beforeEditor=await vscode.window.showTextDocument(beforeDoc,{viewColumn:vscode.ViewColumn.One,preserveFocus:false});
   beforeEditor.selection=new vscode.Selection(0,0,0,beforeDoc.lineAt(0).text.length);
   assert.equal(vscode.window.activeTextEditor.document.getText().trim(),'const count = 0;');
   console.log('Alma phase: historical before selection');
   await vscode.commands.executeCommand('alma.addSelection');
   await shot('vscode-before-selection-in-draft');
   console.log('Alma phase: synthetic streaming message');
   await until(()=>threadSockets.size>0,'live thread socket');
   const publish=(type,data)=>{for(const ws of threadSockets)ws.send(JSON.stringify({type,data,timestamp:new Date().toISOString()}))};
   const live=message('stream-fixture','assistant','Streaming fixture: ',2);messages.push(live);
   publish('thread_generating',{id:thread.id,isGenerating:true});publish('message_added',live);
   await pause(250);
   publish('message_delta',{type:'text_append',threadId:thread.id,messageId:live.id,seq:1,partIndex:0,partType:'text',text:'chunk one; '});
   await pause(150);
   publish('message_delta',{type:'text_append',threadId:thread.id,messageId:live.id,seq:2,partIndex:0,partType:'text',text:'chunk two.'});
   await shot('vscode-streaming-fixture');
   live.message.parts[0].text='Streaming fixture: chunk one; chunk two.';
   publish('message_updated',live);publish('thread_generating',{id:thread.id,isGenerating:false});
   assert.equal(requests.filter(r=>r[0]==='WS'&&r[1].includes('generate_response')).length,0,'before selection must not send');
 }finally{for(const ws of wss.clients)ws.terminate();wss.close();server.close()}
}
module.exports={run:()=>Promise.race([run(),new Promise((_,reject)=>setTimeout(()=>reject(Error('Whole VS Code integration timed out')),170000))])};
