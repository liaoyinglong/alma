// The Webview has no network authority. It sends bounded, typed HTTP and WS
// messages; this local extension-host transport uniquely chooses the backend.
const http=require('node:http');
const {targetAllowed,cleanPath}=require('./proxy.cjs');
const PREFIX='/session/direct/';
function hostWebSocket(){if(globalThis.WebSocket)return globalThis.WebSocket;try{return require('./media/ws')}catch{return require('./ui/node_modules/ws')}}
const LIMIT=64*1024*1024, CHUNK=256*1024, MAX_OPEN=32;
const allowedHeaders=new Set(['content-type','x-alma-filename','x-alma-upload','x-alma-offset','if-none-match','range','idempotency-key']);
function decodeChunk(s){if(typeof s!=='string'||s.length>Math.ceil(CHUNK/3)*4+4||!/^([A-Za-z0-9+/]*={0,2})$/.test(s))throw Error('Invalid bridge chunk');const b=Buffer.from(s,'base64');if(b.length>CHUNK)throw Error('Bridge chunk too large');return b}
function route(raw){return typeof raw==='string'&&raw.length<=16*1024?cleanPath(PREFIX+raw.replace(/^\//,''),PREFIX):null}
const wsAllowed=p=>/^\/ws\/(?:threads|handoff\/(?:tool-approvals|user-questions))(?:\?|$)/.test(p||'');
class HostTransport {
 constructor(port,emit,policy=null){this.port=port;this.emit=emit;this.policy=policy;this.http=new Map();this.ws=new Map();this.counts={};this.closed=false}
 count(key){this.counts[key]=(this.counts[key]||0)+1}
 dispose(){this.closed=true;for(const v of this.http.values())v.req?.destroy();for(const v of this.ws.values())v.ws.close();this.http.clear();this.ws.clear()}
 fail(id,kind){this.emit({kind:'transport',op:kind,id,error:'D-Alma local transport unavailable'});}
 receive(m){
  const {id,op}=m||{};if(this.closed||typeof id!=='string'||!/^[-a-z0-9]{1,100}$/i.test(id))return;
  try{
   switch(op){
    case 'http-start':{
      const p=route(m.path),method=String(m.method||'');if(!p||!targetAllowed(p,method)||this.http.size>=MAX_OPEN||this.http.has(id))throw Error('Forbidden request');
      const headers={};for(const [k,v] of Object.entries(m.headers||{})){if(allowedHeaders.has(k.toLowerCase())&&typeof v==='string'&&v.length<8192)headers[k]=v}
      this.http.set(id,{p,method,headers,parts:[],size:0});break;
    }
    case 'http-chunk':{
      const h=this.http.get(id);if(!h||h.req)throw Error('Unknown request');const b=decodeChunk(m.data);h.size+=b.length;if(h.size>16*1024*1024)throw Error('Upload too large');h.parts.push(b);break;
    }
    case 'http-end':{
      const h=this.http.get(id);if(!h||h.req)throw Error('Unknown request');
      if(this.policy&&!this.policy.request(h.p,h.method,Buffer.concat(h.parts)))throw Error('Request outside current workspace');
      if(h.size)h.headers['content-length']=String(h.size);
      h.req=http.request({hostname:'127.0.0.1',port:this.port,path:h.p,method:h.method,headers:h.headers},res=>{
        const headers={};for(const k of ['content-type','etag','content-length','content-range'])if(res.headers[k])headers[k]=String(res.headers[k]);
        const filtered=this.policy&&h.method==='GET'&&/^\/api\/handoff\/(tool-approvals|user-questions)(?:\?|$)/.test(h.p)&&res.statusCode===200;
        const filteredParts=[];if(filtered)delete headers['content-length'];
        this.count('http:'+res.statusCode);this.emit({kind:'transport',op:'http-head',id,status:res.statusCode,headers});
        let size=0;res.on('data',b=>{size+=b.length;if(size>LIMIT){res.destroy(Error('response too large'));return}if(filtered){filteredParts.push(b);return}for(let i=0;i<b.length;i+=CHUNK)this.emit({kind:'transport',op:'http-data',id,data:b.subarray(i,i+CHUNK).toString('base64')})});
        const finish=op=>{if(!this.http.delete(id))return;this.emit({kind:'transport',op,id})};
        res.on('end',()=>{if(filtered){try{const bytes=Buffer.from(JSON.stringify(this.policy.response(h.p,JSON.parse(Buffer.concat(filteredParts).toString()))));for(let i=0;i<bytes.length;i+=CHUNK)this.emit({kind:'transport',op:'http-data',id,data:bytes.subarray(i,i+CHUNK).toString('base64')});}catch{return finish('http-error')}}finish('http-done')});res.on('error',()=>finish('http-error'));res.on('aborted',()=>finish('http-error'));
      });h.req.setTimeout(/\/compact(?:\?|$)/.test(h.p)?600000:60000,()=>h.req.destroy());h.req.on('error',()=>{if(this.http.delete(id))this.fail(id,'http-error')});for(const b of h.parts)h.req.write(b);h.parts=[];h.req.end();break;
    }
    case 'http-abort':{const h=this.http.get(id);this.http.delete(id);h?.req?.destroy();break}
    case 'ws-open':{
      const p=route(m.path);if(!wsAllowed(p)||this.ws.size>=8||this.ws.has(id))throw Error('Forbidden socket');
      const Socket=hostWebSocket(),ws=new Socket('ws://127.0.0.1:'+this.port+p);ws.binaryType='arraybuffer';const state={ws,parts:[],size:0,route:p};this.ws.set(id,state);
      ws.addEventListener('open',()=>{this.count('ws:open');this.emit({kind:'transport',op:'ws-opened',id})});
      ws.addEventListener('message',e=>{let binary=typeof e.data!=='string',b=Buffer.from(e.data);
        if(this.policy){try{const safe=this.policy.event(p,b.toString());if(safe===null)return;b=Buffer.from(safe);binary=false}catch{return}}
        if(b.length>LIMIT){ws.close(1000,'large');return}
        this.emit({kind:'transport',op:'ws-start',id,binary});for(let i=0;i<b.length;i+=CHUNK)this.emit({kind:'transport',op:'ws-data',id,data:b.subarray(i,i+CHUNK).toString('base64')});this.emit({kind:'transport',op:'ws-end',id});
      });
      ws.addEventListener('error',()=>this.fail(id,'ws-error'));ws.addEventListener('close',e=>{this.ws.delete(id);this.emit({kind:'transport',op:'ws-closed',id,code:e.code,reason:e.reason||''})});break;
    }
    case 'ws-send-start':{const v=this.ws.get(id);if(!v||v.ws.readyState!==1)throw Error('Socket not connected');v.parts=[];v.size=0;v.binary=!!m.binary;break}
    case 'ws-send-data':{const v=this.ws.get(id);if(!v)throw Error('Unknown socket');const b=decodeChunk(m.data);v.size+=b.length;if(v.size>LIMIT)throw Error('Socket frame too large');v.parts.push(b);break}
    case 'ws-send-end':{const v=this.ws.get(id);if(!v||v.ws.readyState!==1)throw Error('Socket not connected');const b=Buffer.concat(v.parts);v.parts=[];v.size=0;if(this.policy&&!this.policy.send(b.toString()))throw Error('Socket send outside current workspace');v.ws.send(v.binary?b:b.toString('utf8'));break}
    case 'ws-close':{const v=this.ws.get(id);v?.ws.close();this.ws.delete(id);break}
   }
  }catch{
   if(op?.startsWith('http-')){this.http.get(id)?.req?.destroy();this.http.delete(id);this.fail(id,'http-error')}
   else if(op?.startsWith('ws-')){this.ws.get(id)?.ws.close();this.ws.delete(id);this.fail(id,'ws-error');this.emit({kind:'transport',op:'ws-closed',id,code:1006,reason:''})}
  }
 }
}
module.exports={HostTransport,route,decodeChunk,wsAllowed,hostWebSocket,PREFIX,CHUNK};
