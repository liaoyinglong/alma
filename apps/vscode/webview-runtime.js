// Loaded as a packaged Webview resource, before wasm_exec.js initializes.
(() => {
 const host=acquireVsCodeApi(),config=window.almaConfig,base='https://alma.invalid/session/direct';
 const pending=new Map(),sockets=new Map(),CHUNK=256*1024;
 const theme=()=>document.documentElement.setAttribute('data-mygo-theme',document.body.classList.contains('vscode-dark')||document.body.classList.contains('vscode-high-contrast')?'dark':'light');
 theme();new MutationObserver(theme).observe(document.body,{attributes:true,attributeFilter:['class']});
 if(typeof ResizeObserver==='function')new ResizeObserver(()=>window.dispatchEvent(new Event('resize'))).observe(document.getElementById('mygo'));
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
 const actualFetch=window.fetch.bind(window);
 window.fetch=async function(input,options){
   const url=typeof input==='string'?input:input.url||String(input);
   const p=directPath(url);
   if(!p){
     const res=await actualFetch(input,options);
     if(config.gzip.includes(url)&&res.ok&&res.body)return new Response(res.body.pipeThrough(new DecompressionStream('gzip')),{headers:{'Content-Type':url.endsWith('.wasm.gz')?'application/wasm':'application/octet-stream'}});
     return res;
   }
   const req=new Request(input,options),key=id();if(req.signal.aborted)throw new DOMException('Aborted','AbortError');
   const headers=Object.fromEntries(req.headers.entries()),data=req.method==='GET'||req.method==='HEAD'?new Uint8Array():new Uint8Array(await req.arrayBuffer());
   if(data.byteLength>16*1024*1024)throw Error('Attachment upload exceeds bridge limit');
   return new Promise((resolve,reject)=>{
     pending.set(key,{resolve,reject,controller:null});
     req.signal.addEventListener('abort',()=>{emit({kind:'transport',op:'http-abort',id:key});const p=pending.get(key);if(p){pending.delete(key);if(p.controller)p.controller.error(new DOMException('Aborted','AbortError'));else p.reject(new DOMException('Aborted','AbortError'))}},{once:true});
     emit({kind:'transport',op:'http-start',id:key,path:p,method:req.method,headers});sendChunks('http-chunk',key,data);emit({kind:'transport',op:'http-end',id:key});
   });
 };
 const NativeWS=window.WebSocket;
 class BridgedWS extends EventTarget {
   constructor(url,protocols){super();const p=directPath(url,true);if(!p)return new NativeWS(url,protocols);this.id=id();this.readyState=0;this.binaryType='arraybuffer';this.bufferedAmount=0;this.protocol='';this.extensions='';this.url=url;sockets.set(this.id,this);emit({kind:'transport',op:'ws-open',id:this.id,path:p})}
   send(data){if(this.readyState!==1)throw new DOMException('Not connected','InvalidStateError');const binary=typeof data!=='string';const b=binary?new Uint8Array(data.buffer||data,data.byteOffset||0,data.byteLength):new TextEncoder().encode(data);emit({kind:'transport',op:'ws-send-start',id:this.id,binary});sendChunks('ws-send-data',this.id,b);emit({kind:'transport',op:'ws-send-end',id:this.id})}
   close(){if(this.readyState<2){this.readyState=2;emit({kind:'transport',op:'ws-close',id:this.id})}}
 }
 for(const [k,v] of Object.entries({CONNECTING:0,OPEN:1,CLOSING:2,CLOSED:3})){BridgedWS[k]=v;BridgedWS.prototype[k]=v}
 window.WebSocket=BridgedWS;
 let receiveCommand;
 const mailbox=AlmaMailbox.inbox(m=>{emit({kind:'stage',value:'bridge-received'});receiveCommand?.(m)},emit);
 window.almaVSCode={prefix:'/session/direct/',base,emit(m){if(m.kind==='ack'){emit({kind:'stage',value:'bridge-ack'});mailbox.ack(m)}else emit(m)},register(cb){receiveCommand=cb;emit({kind:'ready'})}};
 const $=x=>document.getElementById(x);let catalog={},ready=false;
 function opts(select,items,value,empty){select.replaceChildren(new Option(empty,''));for(const i of items)select.add(new Option(i.title,i.id));select.value=value||''}
 function draw(){opts($('projects'),(catalog.projects||[]).map(w=>({id:w.id,title:w.name+(w.branch?' · '+w.branch:'')})),catalog.project,'Choose project');opts($('threads'),(catalog.threads||[]).filter(t=>!catalog.project||t.workspaceId===catalog.project).map(t=>({id:t.id,title:(t.busy?'• ':'')+t.title})),catalog.active,'Select existing chat');$('new').disabled=!catalog.project||!ready;$('status').textContent=ready?'Connected to existing Alma':'Loading Alma renderer…'}
 const originalEmit=window.almaVSCode.emit;window.almaVSCode.emit=function(m){originalEmit(m)};
 window.almaVSCode.register=function(cb){receiveCommand=cb;ready=true;draw();emit({kind:'ready'})};
 $('projects').onchange=()=>emit({kind:'project',id:$('projects').value});$('threads').onchange=()=>{if($('threads').value)emit({kind:'open',id:$('threads').value})};$('new').onclick=()=>emit({kind:'new'});$('refresh').onclick=()=>emit({kind:'refresh'});$('addProject').onclick=()=>emit({kind:'addProject'});
 addEventListener('message',e=>{
  const m=e.data;if(!m||typeof m!=='object')return;
  if(m.kind==='catalog'){catalog=m;draw();return}if(m.kind==='active'){catalog.active=m.id;catalog.project=m.project;draw();return}if(m.kind==='offline'){$('status').textContent='Alma unavailable — start it, then refresh';return}
  if(m.kind==='bridge'){if(receiveCommand)mailbox.receive(m.payload);return}
  if(m.kind!=='transport')return;
  const p=pending.get(m.id),s=sockets.get(m.id);
  switch(m.op){
   case 'http-head':if(p){const empty=[204,205,304].includes(m.status);const stream=empty?null:new ReadableStream({start(c){p.controller=c},cancel(){emit({kind:'transport',op:'http-abort',id:m.id});pending.delete(m.id)}});p.resolve(new Response(stream,{status:m.status,headers:m.headers}))}break;
   case 'http-data':p?.controller?.enqueue(bytes(m.data));break;
   case 'http-done':if(p){p.controller?.close();pending.delete(m.id)}break;
   case 'http-error':if(p){const err=Error('Alma local transport unavailable');if(p.controller)p.controller.error(err);else p.reject(err);pending.delete(m.id)}break;
   case 'ws-opened':if(s){s.readyState=1;s.dispatchEvent(new Event('open'))}break;
   case 'ws-start':if(s){s.parts=[];s.size=0;s.binary=m.binary}break;
   case 'ws-data':if(s){const b=bytes(m.data);s.parts.push(b);s.size+=b.length}break;
   case 'ws-end':if(s){const b=new Uint8Array(s.size);let o=0;for(const part of s.parts){b.set(part,o);o+=part.length}s.parts=[];s.dispatchEvent(new MessageEvent('message',{data:s.binary?b.buffer:new TextDecoder().decode(b)}))}break;
   case 'ws-error':s?.dispatchEvent(new Event('error'));break;
   case 'ws-closed':if(s){s.readyState=3;sockets.delete(m.id);s.dispatchEvent(new CloseEvent('close',{code:m.code||1006,reason:m.reason||''}))}break;
  }
 });
 addEventListener('error',()=>emit({kind:'stage',value:'script-error'}));addEventListener('unhandledrejection',()=>emit({kind:'stage',value:'promise-rejection'}));
 window.almaFiles=config.files;
 window.almaBoot=async()=>{
   emit({kind:'stage',value:'document-loaded'});
   try{const go=new Go(),res=await fetch(config.wasm);const bytes=await res.arrayBuffer();emit({kind:'stage',value:'wasm-loaded'});const mod=await WebAssembly.instantiate(bytes,go.importObject);emit({kind:'stage',value:'wasm-instantiated'});go.run(mod.instance).then(()=>emit({kind:'stage',value:'go-exited'}))}catch(e){$('status').textContent='Alma renderer failed to start';emit({kind:'stage',value:'script-error'})}
 };
 emit({kind:'refresh'});
})();
