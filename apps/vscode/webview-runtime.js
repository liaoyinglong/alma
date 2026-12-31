// Bounded resource and WebSocket transport over VS Code messages.
(() => {
 const host=acquireVsCodeApi(),base='https://alma.invalid/session/direct';
 const pending=new Map(),sockets=new Map(),CHUNK=256*1024;
 let serial=0;const id=()=>String(++serial);
 const emit=m=>host.postMessage(m);
 const bytes=s=>Uint8Array.from(atob(s),c=>c.charCodeAt(0));
 function b64(v){let s='';for(let j=0;j<v.length;j+=8192)s+=String.fromCharCode(...v.subarray(j,j+8192));return btoa(s)}
 const sendChunks=(name,key,buf)=>{for(let i=0;i<buf.length;i+=CHUNK)emit({kind:'transport',op:name,id:key,data:b64(buf.subarray(i,i+CHUNK))})};
 const directPath=(u,ws=false)=>{
   const q=new URL(typeof u==='string'?u:u.url||String(u),location.href);
   if(q.hostname!=='alma.invalid'||q.protocol!==(ws?'wss:':'https:')||!q.pathname.startsWith('/session/direct/'))return null;
   return q.pathname.substring('/session/direct'.length)+q.search;
 };
 const request=async function(input,options){
   const url=base+input,p=directPath(url);
   if(!p)throw Error('Invalid local route');
   const req=new Request(url,options),key=id();if(req.signal.aborted)throw new DOMException('Aborted','AbortError');
   const headers=Object.fromEntries(req.headers.entries()),data=req.method==='GET'||req.method==='HEAD'?new Uint8Array():new Uint8Array(await req.arrayBuffer());
   if(data.byteLength>16*1024*1024)throw Error('Attachment upload exceeds bridge limit');
   return new Promise((resolve,reject)=>{
     pending.set(key,{resolve,reject,controller:null});
     req.signal.addEventListener('abort',()=>{emit({kind:'transport',op:'http-abort',id:key});const p=pending.get(key);if(p){pending.delete(key);if(p.controller)p.controller.error(new DOMException('Aborted','AbortError'));else p.reject(new DOMException('Aborted','AbortError'))}},{once:true});
     emit({kind:'transport',op:'http-start',id:key,path:p,method:req.method,headers});sendChunks('http-chunk',key,data);emit({kind:'transport',op:'http-end',id:key});
   });
 };

 class BridgedWS extends EventTarget {
   constructor(url,protocols){super();const p=directPath(url,true);if(!p)throw Error('Invalid local socket');this.id=id();this.readyState=0;this.binaryType='arraybuffer';this.bufferedAmount=0;this.protocol='';this.extensions='';this.url=url;sockets.set(this.id,this);emit({kind:'transport',op:'ws-open',id:this.id,path:p})}
   send(data){if(this.readyState!==1)throw new DOMException('Not connected','InvalidStateError');const binary=typeof data!=='string';const b=binary?new Uint8Array(data.buffer||data,data.byteOffset||0,data.byteLength):new TextEncoder().encode(data);emit({kind:'transport',op:'ws-send-start',id:this.id,binary});sendChunks('ws-send-data',this.id,b);emit({kind:'transport',op:'ws-send-end',id:this.id})}
   close(){if(this.readyState<2){this.readyState=2;emit({kind:'transport',op:'ws-close',id:this.id})}}
 }
 for(const [k,v] of Object.entries({CONNECTING:0,OPEN:1,CLOSING:2,CLOSED:3})){BridgedWS[k]=v;BridgedWS.prototype[k]=v}
 window.AlmaBridge={request,socket:path=>new BridgedWS('wss://alma.invalid/session/direct'+path),emit,listen:null};
 addEventListener('message',e=>{
  const m=e.data;if(!m||typeof m!=='object')return;
  if(m.kind!=='transport'){window.AlmaBridge.listen?.(m);return}
  const p=pending.get(m.id),s=sockets.get(m.id);
  switch(m.op){
   case 'http-head':if(p){const empty=[204,205,304].includes(m.status);const stream=empty?null:new ReadableStream({start(c){p.controller=c},cancel(){emit({kind:'transport',op:'http-abort',id:m.id});pending.delete(m.id)}});p.resolve(new Response(stream,{status:m.status,headers:m.headers}))}break;
   case 'http-data':p?.controller?.enqueue(bytes(m.data));break;
   case 'http-done':if(p){p.controller?.close();pending.delete(m.id)}break;
   case 'http-error':if(p){const err=Error('D-Alma local transport unavailable');if(p.controller)p.controller.error(err);else p.reject(err);pending.delete(m.id)}break;
   case 'ws-opened':if(s){s.readyState=1;s.dispatchEvent(new Event('open'))}break;
   case 'ws-start':if(s){s.parts=[];s.size=0;s.binary=m.binary}break;
   case 'ws-data':if(s){const b=bytes(m.data);s.parts.push(b);s.size+=b.length}break;
   case 'ws-end':if(s){const b=new Uint8Array(s.size);let o=0;for(const part of s.parts){b.set(part,o);o+=part.length}s.parts=[];s.dispatchEvent(new MessageEvent('message',{data:s.binary?b.buffer:new TextDecoder().decode(b)}))}break;
   case 'ws-error':s?.dispatchEvent(new Event('error'));break;
   case 'ws-closed':if(s){s.readyState=3;sockets.delete(m.id);s.dispatchEvent(new CloseEvent('close',{code:m.code||1006,reason:m.reason||''}))}break;
  }
 });
 addEventListener('error',()=>emit({kind:'stage',value:'script-error'}));addEventListener('unhandledrejection',()=>emit({kind:'stage',value:'promise-rejection'}));
})();
