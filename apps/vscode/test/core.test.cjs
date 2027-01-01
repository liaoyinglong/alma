const test=require('node:test'),assert=require('node:assert/strict');
const {cleanPath,targetAllowed}=require('../proxy.cjs');
const {formatReview,splitLocation,contained}=require('../review.cjs');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path'),http=require('node:http');
test('host only accepts scoped routes and preserves escaped file paths',()=>{
 const p='/session/abc/';
 assert.equal(cleanPath('/api/threads',p),null);
 assert.equal(cleanPath(p+'%2e%2e/api/threads',p),null);
 assert.equal(cleanPath(p+'api/files/a%20b.ts?q=1',p),'/api/files/a%20b.ts?q=1');
 assert.equal(cleanPath(p+'api/%2f../settings',p),null);
 assert.equal(targetAllowed('/api/%6dobile-relay/config','GET'),false);
 assert.equal(targetAllowed('/api/threads','POST'),false);
 assert.equal(targetAllowed('/api/settings','PUT'),false);
 assert.equal(targetAllowed('/api/providers/key','GET'),false);
 assert.equal(targetAllowed('/api/terminal/create','POST'),false);
 assert.equal(targetAllowed('/api/threads','TRACE'),false);
});
test('review content includes code and location, not a send',()=>{
 const r=formatReview([{path:'src/main.ts',line:42,endLine:43,side:'before',code:'const x = 1;\nreturn x;',comment:'Use the canonical type.'}]);
 assert.match(r,/src\/main.ts:42-43 \(before\)/);assert.match(r,/const x = 1/);assert.match(r,/Use the canonical type/);
 assert.deepEqual(splitLocation('src/App.tsx:42:3'),{value:'src/App.tsx',line:42,col:3});
 assert.equal(splitLocation('command:delete'),null);
 assert.equal(contained('/project','/project2/file.ts'),false);
});
test('direct host message transport forwards bounded requests; no network authority for Webview',async()=>{
 const {HostTransport,decodeChunk}=require('../transport.cjs');
 const seen=[],out=[];const server=http.createServer((r,s)=>{seen.push([r.method,r.url]);s.end('fixture')});
 let pipe;
 try{
  await new Promise((r,j)=>{server.once('error',j);server.listen(0,'127.0.0.1',r)});
  pipe=new HostTransport(server.address().port,m=>out.push(m));
  pipe.receive({id:'1',op:'http-start',path:'/api/threads',method:'GET'});pipe.receive({id:'1',op:'http-end'});
  const start=Date.now();while(!out.some(m=>m.op==='http-done')){if(Date.now()-start>2000)throw Error('transport timeout');await new Promise(r=>setTimeout(r,10))}
  assert.equal(Buffer.from(out.find(m=>m.op==='http-data').data,'base64').toString(),'fixture');
  for(const bad of ['http://elsewhere.invalid/api/threads','/api/../settings','/api/terminal/create','/api/providers/key'])pipe.receive({id:'2',op:'http-start',path:bad,method:'POST'});
  assert.deepEqual(seen,[['GET','/api/threads']]);
  assert.equal(out.filter(m=>m.id==='2'&&m.op==='http-error').length,4);
  assert.throws(()=>decodeChunk(Buffer.alloc(300000).toString('base64')));
 }finally{pipe?.dispose();server.close()}
});
test('direct transport opens only chat WS and preserves message boundaries',async()=>{
 const {HostTransport}=require('../transport.cjs'),crypto=require('node:crypto');
 const events=[],seen=[];const server=http.createServer();
 server.on('upgrade',(r,s)=>{seen.push(r.url);const accept=crypto.createHash('sha1').update(r.headers['sec-websocket-key']+'258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64');s.write('HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: '+accept+'\r\n\r\n');s.write(Buffer.from([0x81,0x02,0x6f,0x6b]));s.end()});
 let pipe;try{
  await new Promise((r,j)=>{server.once('error',j);server.listen(0,'127.0.0.1',r)});
  pipe=new HostTransport(server.address().port,m=>events.push(m));
  pipe.receive({id:'1',op:'ws-open',path:'/ws/terminal/1'});
  pipe.receive({id:'2',op:'ws-open',path:'/ws/threads'});
  const start=Date.now();while(!events.some(m=>m.id==='2'&&m.op==='ws-end')){if(Date.now()-start>2000)throw Error('WS transport timeout');await new Promise(r=>setTimeout(r,10))}
  assert.deepEqual(seen,['/ws/threads']);assert(events.some(m=>m.id==='1'&&m.op==='ws-error'));
  const data=events.filter(m=>m.id==='2'&&m.op==='ws-data').map(m=>Buffer.from(m.data,'base64'));assert.equal(Buffer.concat(data).toString(),'ok');
 }finally{pipe?.dispose();server.close()}
});
test('visibility races and retries preserve exactly one insertion and replay its ack',async()=>{
 const {inbox,retry}=require('../bridge-mailbox.js');
 let visible=false,executions=0,sends=0,deliveries=0,resolve;
 const outcome=new Promise(r=>{resolve=r});
 let box;
 box=inbox(m=>{executions++;box.ack({kind:'ack',id:m.id,ok:true})},m=>{deliveries++;if(deliveries>1)resolve(m.ok)});
 setTimeout(()=>{visible=true},40);
 const result=await retry({outcome,available:()=>visible,maxMs:2000,interval:50,send:async()=>{sends++;if(sends===1)return false;box.receive({id:'same-id',kind:'draft',value:'review'});return true}});
 assert.equal(result,true);assert.equal(executions,1);assert.equal(deliveries,2);assert.equal(sends,3);
});

test('Alma delta watermark, duplicate, gap, epoch and streamed tool tail',()=>{
 const {Store,fileChange,localFile}=require('../chat-state.js'),s=new Store();
 s.reset([{id:'a',threadId:'t',metadata:{streamEpoch:'e',streamSeq:2},message:{parts:[{type:'text',text:'first '},{type:'tool-exec',stream:{stdout:'a'}}]}}]);
 const delta=(seq,more)=>({messageId:'a',threadId:'t',streamEpoch:'e',type:'text_append',partIndex:0,partType:'text',text:'next ',seq,...more});
 assert.equal(s.delta(delta(2)), 'duplicate');assert.equal(s.delta(delta(4)), 'gap');assert.equal(s.delta(delta(3)), 'applied');
 assert.equal(s.delta(delta(4,{streamEpoch:'other'})), 'gap');
 assert.equal(s.delta(delta(4,{type:'tool_output_streaming',partIndex:1,stream:{stdout:'b'}})), 'applied');
 assert.equal(s.values()[0].message.parts[0].text,'first next ');
 assert.equal(s.values()[0].message.parts[1].stream.stdout,'ab');
 assert.equal(localFile('src/App.tsx:2'),true);assert.equal(localFile('command:delete'),false);
 assert.deepEqual(fileChange({type:'edit',filePath:'a.ts',oldString:'old',newString:'new'}),{path:'a.ts',before:'old',after:'new',excerpt:true});
 assert.equal(fileChange({type:'write',filePath:'a.ts',content:'new'}).before,null);
});

test('exact VS Code folder and worktree scope never admits global, remote or sibling histories', async () => {
 const {bindWorkspace,threadEvent,offeredSkills}=require('../workspace-scope.cjs');
 const tmp=await fs.mkdtemp(path.join(os.tmpdir(),'alma-vscode-scope-'));
 try {
   const root=path.join(tmp,'repo'),worktree=path.join(tmp,'other');
   await fs.mkdir(root);await fs.mkdir(worktree);
   const projects=[{id:'p',path:root},{id:'remote',path:root,remoteHostId:'other'},{id:'w',path:worktree,parentWorkspaceId:'p'}];
   const threads=[{id:'inside',workspaceId:'p'},{id:'remote-thread',workspaceId:'remote'},{id:'other-thread',workspaceId:'w'},{id:'global'}];
   const a=await bindWorkspace(root,projects,threads);
   assert.deepEqual(a.threads.map(t=>t.id),['inside']);
   assert.deepEqual((await bindWorkspace(worktree,projects,threads)).threads.map(t=>t.id),['other-thread']);
   assert.deepEqual((await bindWorkspace('',projects,threads)).threads,[]);
   const allowed=id=>a.threads.some(t=>t.id===id);
   assert.equal(threadEvent({type:'message_added',data:{threadId:'global'}},allowed,new Set(['p'])),null);
   assert.deepEqual(threadEvent({type:'thread_created',data:{id:'secret',workspaceId:'w',title:'Elsewhere'}},allowed,new Set(['p'])),{type:'catalog_changed',data:{}});
   assert.deepEqual(threadEvent({type:'generating_snapshot',data:{ids:['inside','global'],compacting:['other-thread']}},allowed,new Set(['p'])).data,{ids:['inside'],compacting:[]});
   const policy={excluded:['memory-management'],optional:['scheduler']};
   const skills=[{name:'memory-management',id:'b',source:'bundled',enabled:true},{name:'memory-management',id:'u',source:'project',enabled:true},{name:'scheduler',id:'s',source:'bundled',enabled:true},{name:'scheduler',id:'e',source:'bundled',enabled:true,enabledExplicit:true}];
   assert.deepEqual(offeredSkills(skills,policy).map(x=>x.id),['u','e']);
 } finally {await fs.rm(tmp,{recursive:true,force:true})}
});

test('older extension hosts use the pinned local WebSocket fallback',()=>{
 const {hostWebSocket}=require('../transport.cjs');
 const prior=globalThis.WebSocket;
 try {globalThis.WebSocket=undefined;assert.equal(typeof hostWebSocket(),'function');}
 finally {globalThis.WebSocket=prior}
});

test('anchored compositor menus choose a visible side, cap long content, and fit tiny panes',async()=>{
 const {popupPlacement}=await import('../ui/src/popup-placement.js');
 const rect=(x,y,w,h)=>({left:x,right:x+w,top:y,bottom:y+h});
 const normal=popupPlacement({width:320,height:250},rect(18,205,26,26),{width:260,height:620});
 assert.equal(normal.side,'up');assert.equal(normal.top,6);assert(normal.height<620);assert(normal.top+normal.height<=200);
 const down=popupPlacement({width:280,height:310},rect(250,8,26,26),{width:310,height:180});
 assert.equal(down.side,'down');assert(down.left>=6&&down.left+down.width<=274);assert(down.top>=39);
 const tiny=popupPlacement({width:160,height:110},rect(80,40,20,26),{width:500,height:400});
 assert.equal(tiny.side,'overlay');assert(tiny.left>=6&&tiny.top>=6&&tiny.left+tiny.width<=154&&tiny.top+tiny.height<=104);
});

test('slash catalog keeps exact ACP commands ahead of same-name skills; chips serialize once', async()=>{
 const {slashCatalog}=require('../slash-catalog.cjs');
 const {slashRows,mergeSkills,serializeSkills,pasteSkills}=await import('../ui/src/slash-draft.js');
 const skills=Array.from({length:12},(_,i)=>({id:'project-'+i,name:i===0?'animate':'animation-'+i,source:'project',description:'Design animation'}));
 const prompts=[{id:'p',name:'animate',content:'Use this prompt'}];
 const commands=[{name:'animate',description:'Literal ACP command',input:{hint:'task'}},{name:'compact',description:'Agent compact'}];
 const exact=slashCatalog(skills,prompts,commands,'animate');
 assert.equal(exact.items[0].kind,'agent');assert.equal(exact.items[0].value,'/animate');assert.equal(exact.items[0].hint,'task');
 assert.equal(slashCatalog(skills,prompts,commands,'compact').items[0].kind,'agent');
 const all=slashCatalog(skills,prompts,commands,'');
 assert.equal(all.items[0].source,'Project Skill');
 const rows=slashRows(all.items,'',[]);assert.equal(rows.filter(x=>x.kind==='skill').length,4);assert(rows.some(x=>x.label==='All skills'));
 assert.equal(slashRows(all.items,'',['Skills']).filter(x=>x.kind==='skill').length,12);
 const chosen=mergeSkills([all.skills[0]],[all.skills[0]]);
 assert.equal(serializeSkills('next task',chosen),'<animate> next task');
 assert.deepEqual(pasteSkills('<animate> next task',all.skills).skills.map(s=>s.id),['project-0']);
 assert.equal(pasteSkills('<not-a-skill> text',all.skills).text,'<not-a-skill> text');
});


test('Solid 2 primitive memo prevents unrelated catalog writes from resetting local composer state',()=>{
 const {execFileSync}=require('node:child_process');
 execFileSync(process.execPath,['--conditions=browser','--input-type=module','-e',`
  import {createRoot,createSignal,createMemo,createEffect,flush} from 'solid-js';
  import assert from 'node:assert/strict';
  createRoot(()=>{
   const [state,setState]=createSignal({active:'one',items:[]});
   const [menu,setMenu]=createSignal(false);
   const activeThreadKey=createMemo(()=>state().active);
   createEffect(activeThreadKey,()=>setMenu(false));flush();
   setMenu(true);flush();
   setState(s=>({...s,items:['animate']}));flush();assert.equal(menu(),true,'catalog update keeps slash menu open');
   setState(s=>({...s,active:'two'}));flush();assert.equal(menu(),false,'thread switch closes local menu');
  });
 `],{cwd:path.join(__dirname,'../ui'),stdio:'pipe'});
});

test('reply destinations preserve positions and do not guess Jira tenants',()=>{
 const {parseReference:parse,jiraUrl}=require('../link-reference.cjs');
 assert.deepEqual(parse('file:///tmp/a%20b.ts#L17C4-L34C8'),{value:'/tmp/a b.ts',line:17,col:4,endLine:34,endCol:8});
 assert.deepEqual(parse('src/demo.ts:3-8'),{value:'src/demo.ts',line:3,col:1,endLine:8,endCol:null});
 assert.deepEqual(parse('file:///C:/repo/a.ts#L2'),{value:'C:/repo/a.ts',line:2,col:1});
 for (const unsafe of ['command:foo','javascript:alert(1)','file://host/share/a.js','//host/share/a.js','data:text/plain,foo','src/a%00.ts']) assert.equal(parse(unsafe),null);
 assert.equal(splitLocation('CMakeLists').value,'CMakeLists');
 assert.equal(jiraUrl('https://jira.example.invalid/team/','DAC-3903'),'https://jira.example.invalid/team/browse/DAC-3903');
 for (const base of ['', 'javascript:alert(1)','https://u:p@jira.example.invalid/']) assert.equal(jiraUrl(base,'DAC-3903'),null);
 assert.equal(jiraUrl('https://jira.example.invalid','../bad'),null);
});

test('VS Code inline image references allocate stably and sync deletions both ways',async()=>{
 const {imageToken,nextImageNumber,insertImageTokens,removeImageTokenText,deleteImageTokenAtCaret,removedImageFiles}=await import('../ui/src/image-refs.js');
 assert.equal(imageToken(1),'[#image1]');
 assert.equal(imageToken(0),'');
 assert.equal(nextImageNumber([{imageNumber:1},{imageNumber:3}],2,'draft [#image4]'),5);
 assert.deepEqual(insertImageTokens('对比这里',2,2,'[#image1]'),{text:'对比 [#image1] 这里',caret:13});
 assert.equal(removeImageTokenText('look [#image1] and [#image2]','[#image1]'),'look and [#image2]');
 assert.equal(removeImageTokenText('[#image1] hello','[#image1]'),'hello');
 const files=[{id:'a',imageNumber:1},{id:'b',imageNumber:2},{id:'c'}];
 assert.deepEqual(deleteImageTokenAtCaret('look [#image1] and [#image2]',files,15,true),{text:'look and [#image2]',caret:5,file:files[0]});
 assert.deepEqual(deleteImageTokenAtCaret('look [#image1] and [#image2]',files,19,false),{text:'look [#image1] and ',caret:19,file:files[1]});
 assert.deepEqual(removedImageFiles(files,'look [#image1] and [#image2]','look [#image1 and [#image2]').map(f=>f.id),['a']);
 assert.deepEqual(removedImageFiles(files,'look [#image2]','typing').map(f=>f.id),['b']);
 // Duplicate token still present -> attachment stays.
 assert.deepEqual(removedImageFiles(files,'[#image1] [#image1]','[#image1]'),[]);
 // Image without an inline token in prev text stays attached.
 assert.deepEqual(removedImageFiles([{id:'drop',imageNumber:3}],'hello','world'),[]);
});

// Branding is deliberately separate from extension IDs and persisted settings.
test('D-Alma branding retains the installed extension identity and both icon assets',async()=>{
 const p=path.resolve(__dirname,'..');
 const manifest=JSON.parse(await fs.readFile(path.join(p,'package.json'),'utf8'));
 assert.equal(manifest.name,'alma-lite');
 assert.equal(manifest.publisher,'alma-local');
 assert.equal(manifest.displayName,'D-Alma');
 assert.equal(manifest.contributes.configuration.properties['alma.port'].default,23001);
 const activity=manifest.contributes.viewsContainers.activitybar[0];
 assert.equal(activity.id,'alma');
 assert.equal(activity.title,'D-Alma');
 assert.equal(manifest.contributes.views.alma[0].id,'alma.chat');
 const png=await fs.readFile(path.join(p,manifest.icon));
 assert.deepEqual([...png.subarray(0,8)],[137,80,78,71,13,10,26,10]);
 assert.equal(png.readUInt32BE(16),png.readUInt32BE(20));
 assert(png.readUInt32BE(16)>=128);
 const svg=await fs.readFile(path.join(p,activity.icon),'utf8');
 assert.match(svg,/currentColor/);
 const readme=await fs.readFile(path.join(p,'README.md'),'utf8');
 assert.match(readme,/# D-Alma for VS Code/);
 assert.match(readme,/https:\/\/github\.com\/yetone\/alma/);
 assert.match(readme,/alma-local\.alma-lite/);
});

// Clipboard queue regressions run with the existing lightweight contract command.
require('./review-clipboard.test.cjs');
