const test=require('node:test'),assert=require('node:assert/strict');
const {cleanPath,targetAllowed,proxyStart}=require('../proxy.cjs');
const {formatReview,splitLocation,contained}=require('../review.cjs');
const fs=require('node:fs/promises'),os=require('node:os'),path=require('node:path'),http=require('node:http');
test('proxy only serves private routes and preserves escaped file paths',()=>{
 const p='/session/abc/';
 assert.equal(cleanPath('/api/threads',p),null);
 assert.equal(cleanPath(p+'%2e%2e/api/threads',p),null);
 assert.equal(cleanPath(p+'api/files/a%20b.ts?q=1',p),'/api/files/a%20b.ts?q=1');
 assert.equal(cleanPath(p+'api/%2f../settings',p),null);
 assert.equal(targetAllowed('/api/%6dobile-relay/config','GET'),false);
 assert.equal(targetAllowed('/api/threads','POST'),true);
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
test('isolated proxy forwards actual HTTP requests and refuses cross origin and uncredentialed requests',async()=>{
 const dir=await fs.mkdtemp(path.join(os.tmpdir(),'alma-vs-'));
 await fs.writeFile(path.join(dir,'index.html'),'<html><head></head><body>Alma</body></html>');
 const upstream=http.createServer((req,res)=>res.end(JSON.stringify({url:req.url,origin:req.headers.origin,upload:req.headers['x-alma-upload']})));
 let proxy;try{
  await new Promise((resolve,reject)=>{upstream.once('error',reject);upstream.listen(0,'127.0.0.1',resolve)});
  proxy=await proxyStart(upstream.address().port,dir);
  assert.match(proxy.origin,/^http:\/\/127\.0\.0\.1:[0-9]+$/);
  assert.match(proxy.url,/session\/[0-9a-f]{64}\/$/);
  assert.equal((await fetch(proxy.origin+'/api/threads')).status,403);
  assert.equal((await fetch(proxy.url+'api/threads',{headers:{origin:'https://not-alma.example'}})).status,403);
  const result=await fetch(proxy.url+'api/attachments/chunk',{method:'POST',body:'test',headers:{origin:proxy.origin,'x-alma-upload':'abc'}});
  assert.equal(result.status,200);assert.equal((await result.json()).upload,'abc');
  const page=await fetch(proxy.url);assert.match(await page.text(),/almaVSCode/);assert.match(page.headers.get('content-security-policy'),/wasm-unsafe-eval/);
 }finally{proxy?.close();upstream.close();await fs.rm(dir,{recursive:true,force:true})}
});
test('websocket bridge requires both capability and exact origin',async()=>{
 const crypto=require('node:crypto');
 const dir=await fs.mkdtemp(path.join(os.tmpdir(),'alma-ws-'));
 await fs.writeFile(path.join(dir,'index.html'),'<html><head></head></html>');
 const seen=[];
 const upstream=http.createServer();
 upstream.on('upgrade',(r,s)=>{seen.push(r.url);const accept=crypto.createHash('sha1').update(r.headers['sec-websocket-key']+'258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64');s.write('HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: '+accept+'\r\n\r\n');s.write(Buffer.from([0x81,0x02,0x6f,0x6b]));s.end()});
 let proxy;
 async function dial(url,origin){return new Promise(resolve=>{const r=http.request(url,{headers:{Connection:'Upgrade',Upgrade:'websocket',Origin:origin,'Sec-WebSocket-Version':'13','Sec-WebSocket-Key':crypto.randomBytes(16).toString('base64')}});r.on('upgrade',(_,s,h)=>{if(h.length){s.destroy();resolve(h)}else s.once('data',b=>{s.destroy();resolve(b)})});r.on('response',()=>resolve(null));r.on('error',()=>resolve(null));r.setTimeout(2000,()=>{r.destroy();resolve(null)});r.end()})}
 try{
  await new Promise((r,j)=>{upstream.once('error',j);upstream.listen(0,'127.0.0.1',r)});
  proxy=await proxyStart(upstream.address().port,dir);
  assert.equal(await dial(proxy.origin+'/ws/threads',proxy.origin),null);
  assert.equal(await dial(proxy.url+'ws/threads','https://foreign.example'),null);
  assert.equal(await dial(proxy.url+'ws/terminal/123',proxy.origin),null);
  const b=await dial(proxy.url+'ws/threads',proxy.origin);
  assert.deepEqual(b,Buffer.from([0x81,0x02,0x6f,0x6b]));
  assert.deepEqual(seen,['/ws/threads']);
 }finally{proxy?.close();upstream.close();await fs.rm(dir,{recursive:true,force:true})}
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
