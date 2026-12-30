// Shared, dependency-free command acknowledgement semantics. The host may
// resend the same ID when VS Code changes view visibility. Never execute
// an insertion twice within the retained Webview.
(function(root,factory){if(typeof module==='object'&&module.exports)module.exports=factory();else root.AlmaMailbox=factory()})(globalThis,()=>{
 function inbox(deliver,emit){
  const pending=new Set(),done=new Map();
  return {
   receive(m){
    if(!m||typeof m.id!=='string'||!/^[-a-z0-9]{1,100}$/i.test(m.id))return;
    if(done.has(m.id)){emit(done.get(m.id));return}
    if(pending.has(m.id)||pending.size>=32)return;
    pending.add(m.id);deliver(m);
   },
   ack(m){
    if(!pending.delete(m.id))return;
    done.set(m.id,m);if(done.size>128)done.delete(done.keys().next().value);emit(m)
   }
  };
 }
 async function retry({send,outcome,available,maxMs=12000,interval=1200}){
  const deadline=Date.now()+maxMs,delay=ms=>new Promise(r=>setTimeout(r,ms)),expired=Symbol('retry');
  while(Date.now()<deadline){
   if(!available()){const r=await Promise.race([outcome,delay(150).then(()=>expired)]);if(r!==expired)return r;continue}
   const accepted=await send();
   const r=await Promise.race([outcome,delay(accepted===false?180:interval).then(()=>expired)]);
   if(r!==expired)return r;
  }
  return false
 }
 return {inbox,retry}
});
