const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const { pipeline } = require('node:stream');

const mime = {'.css':'text/css','.js':'text/javascript','.png':'image/png','.svg':'image/svg+xml','.wasm':'application/wasm','.ttf':'font/ttf','.bin':'application/octet-stream','.webmanifest':'application/manifest+json'};
function cleanPath(raw,prefix){
  const q=raw.indexOf('?'), p=q<0?raw:raw.slice(0,q);
  if(!p.startsWith(prefix)) return null;
  let decoded;try{decoded=decodeURIComponent(p.slice(prefix.length))}catch{return null}
  if(/%2f|%5c/i.test(p)||/[\x00-\x1f\x7f]/.test(decoded)||decoded.includes('\\')||decoded.includes('\0')||decoded.split('/').some(x=>x==='.'||x==='..'))return null;
  return '/'+p.slice(prefix.length)+(q<0?'':raw.slice(q));
}
function targetAllowed(route,method){
  let p;
  try { p=decodeURIComponent(route.split('?')[0]); } catch { return false }
  if(/%(?:2e|2f|5c)|[\x00-\x1f\x7f]/i.test(p)||p.includes('//')||p.split('/').some(v=>v==='.'||v==='..'))return false;
  const reads=[
    /^\/api\/(?:threads|messages|side-chats|models|settings|providers|tool-model|skills|prompts|search|refs|attachments|gallery|files-abs|files-abs-binary|handoff|workspaces|mcp-client|acp|usage)(?:\/|$)/
  ];
  if(/^\/api\/(?:providers|settings)\//.test(p))return false; // no keys, OAuth or settings subroutes
  if(method==='GET'||method==='HEAD')return reads.some(r=>r.test(p));
  const write=[
    /^(?:POST) \/api\/threads$/,
    /^(?:POST|PUT|DELETE) \/api\/threads\/[^/]+(?:\/(?:read|branch|activate|compact|regenerate-title|dedupe-replies|context-images|scheduled-send|sidebar-pin))?$/,
    /^(?:POST|DELETE) \/api\/messages\/[^/]+(?:\/(?:reactions|switch-version))?$/,
    /^POST \/api\/attachments\/(?:image|file|chunk|chunk\/finish)$/,
    /^(?:POST|PUT|DELETE) \/api\/handoff\/(?:tool-approvals(?:\/grants)?|user-questions)$/,
    /^POST \/api\/(?:prompt\/optimize|refs\/resolve|refs\/unlink)$/,
  ];
  return write.some(r=>r.test(method+' '+p));
}
function upstream(port,method,route,headers={}){
  return {hostname:'127.0.0.1',port,method,path:route,headers:{...headers,host:'127.0.0.1:'+port,origin:'http://127.0.0.1:'+port}};
}
async function proxyStart(port,dir){
  if(!Number.isInteger(port)||port<1024||port>65535)throw Error('Invalid Alma port');
  const prefix='/session/'+crypto.randomBytes(32).toString('hex')+'/';
  const index=fs.readFileSync(path.join(dir,'index.html'),'utf8');
  const sockets=new Set();
  const counts={};const count=(x)=>{counts[x]=(counts[x]||0)+1};
  let origin;
  const server=http.createServer((req,res)=>{
    const route=cleanPath(req.url,prefix), from=req.headers.origin;
    if(route===null || (from && from!==origin) || (route !== '/' && req.headers['sec-fetch-site']==='cross-site')){count('refused');res.writeHead(403).end();return}
    const category=route==='/'||route==='/index.html'?'document':route.startsWith('/api/')?'api':route.includes('.wasm')?'wasm':route.includes('wasm_exec')?'loader':'asset';
    res.on('finish',()=>count(category+':'+res.statusCode));
    res.setHeader('Referrer-Policy','no-referrer');
    res.setHeader('X-Content-Type-Options','nosniff');
    if(targetAllowed(route,req.method)){
      const headers={};
      for(const k of ['content-type','content-length','x-alma-filename','x-alma-upload','x-alma-offset','x-alma-upload-id','x-alma-chunk-index','x-alma-chunk-count','if-none-match','range','x-alma-client','idempotency-key'])if(req.headers[k]!==undefined)headers[k]=req.headers[k];
      // Node handles the upstream stream. Never forward the browser's cookie,
      // referring page, authorization headers or response redirects.
      const up=http.request(upstream(port,req.method,route,headers), u=>{
        for(const k of ['content-type','content-length','etag','accept-ranges','content-range','content-encoding'])if(u.headers[k])res.setHeader(k,u.headers[k]);
        res.statusCode=u.statusCode||502;pipeline(u,res,()=>{});
      });
      up.on('error',()=>{if(!res.headersSent)res.writeHead(502,{'Content-Type':'application/json'}).end('{"error":"Alma backend unavailable"}');else res.destroy()});
      req.on('aborted',()=>up.destroy());pipeline(req,up,()=>{});return
    }
    if(req.method!=='GET' && req.method!=='HEAD'){res.writeHead(405).end();return}
    const name=route.split('?')[0].slice(1);
    if(!name || name==='index.html'){
      // The parent Webview checks iframe origin and message source; the frame
      // only accepts messages from its own parent, never from server content.
      const bridge=`<script>window.almaVSCode={prefix:${JSON.stringify(prefix)},emit(m){parent.postMessage({...m,alma:true},'*')},register(cb){window.addEventListener('message',e=>{if(e.source===parent&&e.data?.alma===true)cb(e.data)});this.emit({kind:'ready'})}};window.addEventListener('load',()=>almaVSCode.emit({kind:'stage',value:'document-loaded'}));window.addEventListener('error',()=>almaVSCode.emit({kind:'stage',value:'script-error'}));window.addEventListener('unhandledrejection',()=>almaVSCode.emit({kind:'stage',value:'promise-rejection'}));</script>`;
      res.setHeader('Content-Security-Policy',`default-src 'self';script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval';style-src 'self' 'unsafe-inline';connect-src 'self' ws://127.0.0.1:${server.address().port};img-src 'self' data: blob:;font-src 'self' data:;media-src 'self' blob: data:;worker-src 'self' blob:;object-src 'none';base-uri 'none'`);
      res.setHeader('Cache-Control','no-store');res.setHeader('Content-Type','text/html; charset=utf-8');res.end(index.replace('<head>','<head>'+bridge));return
    }
    if(!/^[a-zA-Z0-9_.-]+$/.test(name)){res.writeHead(404).end();return}
    const packed=route.includes('?packed') && (name.endsWith('.wasm')||name.endsWith('.ttf'));
    let file=path.join(dir,name), encoding;
    if(packed && fs.existsSync(file+'.gz')){file+='.gz';res.setHeader('Content-Type','application/octet-stream')}
    else if(!fs.existsSync(file)&&fs.existsSync(file+'.gz')){file+='.gz';encoding='gzip'}
    if(!fs.existsSync(file)||!fs.statSync(file).isFile()){res.writeHead(404).end();return}
    if(!packed)res.setHeader('Content-Type',mime[path.extname(name)]||'application/octet-stream');
    if(encoding)res.setHeader('Content-Encoding',encoding);
    res.setHeader('Content-Length',fs.statSync(file).size);
    pipeline(fs.createReadStream(file),res,()=>{});
  });
  server.on('connection',s=>{sockets.add(s);s.on('close',()=>sockets.delete(s))});
  server.on('upgrade',(req,socket,head)=>{
    const route=cleanPath(req.url,prefix);
    if(!route || req.headers.origin!==origin || !/^\/ws\/(?:threads|settings|providers|handoff\/(?:tool-approvals|user-questions))(?:\?|$)/.test(route)){count('refused-ws');socket.destroy();return}
    count('accepted-ws');const headers={connection:'Upgrade',upgrade:'websocket','sec-websocket-key':req.headers['sec-websocket-key'],'sec-websocket-version':req.headers['sec-websocket-version']};
    const up=http.request(upstream(port,'GET',route,headers));
    up.on('upgrade',(r,other,buf)=>{
      socket.write('HTTP/1.1 101 Switching Protocols\r\n'+Object.entries(r.headers).filter(([k])=>['connection','upgrade','sec-websocket-accept','sec-websocket-protocol'].includes(k)).map(([k,v])=>k+': '+v).join('\r\n')+'\r\n\r\n');
      if(head.length)other.write(head);if(buf.length)socket.write(buf);
      socket.pipe(other).pipe(socket);socket.on('close',()=>other.destroy());other.on('close',()=>socket.destroy());
    });
    up.on('response',()=>socket.destroy());up.on('error',()=>socket.destroy());socket.on('close',()=>up.destroy());up.end();
  });
  await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve)});
  origin='http://127.0.0.1:'+server.address().port;
  return {origin,url:origin+prefix,stats:()=>({...counts}),close(){for(const s of sockets)s.destroy();server.close()}};
}
module.exports={proxyStart,cleanPath,targetAllowed};
