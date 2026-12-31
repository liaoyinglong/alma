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
