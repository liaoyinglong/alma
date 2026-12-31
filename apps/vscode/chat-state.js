// Alma protocol projection. Mirrors electron/streaming-delta-types.ts and
// desktop-native/internal/api/delta.go. It is not a second history store.
(function(root,factory){if(typeof module==='object'&&module.exports)module.exports=factory();else root.AlmaState=factory()})(globalThis,()=>{
 const clone=v=>JSON.parse(JSON.stringify(v));
 const allowed=(key)=>!['__proto__','constructor','prototype'].includes(key);
 const merge=(a,b)=>{for(const [k,v] of Object.entries(b||{}))if(allowed(k))a[k]=v};
 const mark=m=>({epoch:m.metadata?.streamEpoch||'',seq:Number.isSafeInteger(m.metadata?.streamSeq)?m.metadata.streamSeq:0,known:Number.isSafeInteger(m.metadata?.streamSeq)});
 class Store{
  constructor(){this.rows=new Map();this.marks=new Map();this.order=[]}
  reset(messages){this.rows.clear();this.marks.clear();this.order=[];for(const m of messages||[])this.upsert(m)}
  upsert(row,head=false){if(!row?.id||!row.message||!Array.isArray(row.message.parts))return false;const wm=mark(row),prior=this.marks.get(row.id);
   if(prior?.known&&wm.known&&prior.epoch===wm.epoch&&wm.seq<prior.seq)return false;
   if(!this.rows.has(row.id))head?this.order.unshift(row.id):this.order.push(row.id);
   this.rows.set(row.id,clone(row));this.marks.set(row.id,wm);return true}
  delete(id){this.rows.delete(id);this.marks.delete(id);this.order=this.order.filter(i=>i!==id)}
  delta(d){if(!d||!Number.isSafeInteger(d.seq)||d.seq<1)return 'gap';const row=this.rows.get(d.messageId);if(!row)return 'gap';const wm=this.marks.get(d.messageId),epoch=d.streamEpoch||'';
   if(wm.known&&epoch!==wm.epoch)return 'gap';
   if(d.seq<=wm.seq)return 'duplicate';
   if(d.seq!==wm.seq+1)return 'gap';
   const parts=row.message.parts;let i=d.partIndex,p=parts[i];if(d.toolCallId&&p?.toolCallId!==d.toolCallId){const at=parts.findIndex(x=>x?.toolCallId===d.toolCallId);if(at>=0){i=at;p=parts[i]}}
   switch(d.type){
    case 'text_append':if(!Number.isInteger(i)||i<0||i>parts.length)return 'gap';if(!p){p={type:d.partType,text:'',state:'streaming'};parts[i]=p}if(p.type!==d.partType||typeof d.text!=='string')return 'gap';p.text=(p.text||'')+d.text;break;
    case 'text_done':if(!p)return 'gap';p.state='done';break;
    case 'part_add':if(d.partIndex===undefined)i=parts.length;if(!Number.isInteger(i)||i<0||i>parts.length||!d.part)return 'gap';parts[i]=clone(d.part);break;
    case 'part_update':if(!p)return 'gap';merge(p,d.updates);break;
    case 'tool_input_append':if(!p||typeof d.inputKey!=='string'||!allowed(d.inputKey)||typeof d.text!=='string')return 'gap';if(!p.input||typeof p.input!=='object')p.input={};p.input[d.inputKey]=String(p.input[d.inputKey]||'')+d.text;break;
    case 'tool_output_set':if(!p)return 'gap';for(const k of ['output','state','errorText','input','parentToolCallId','asyncAgentLaunched'])if(Object.hasOwn(d,k))p[k]=d[k];break;
    case 'tool_output_streaming':if(!p)return 'gap';p.stream||={};for(const k of ['stdout','stderr'])if(typeof d.stream?.[k]==='string')p.stream[k]=(String(p.stream[k]||'')+d.stream[k]).slice(-100000);break;
    case 'metadata_update':row.metadata||={};merge(row.metadata,d.metadata);break;
    default:return 'gap';
   }
   this.marks.set(row.id,{seq:d.seq,epoch,known:true});return 'applied';
  }
  values(){return this.order.map(i=>this.rows.get(i))}
 }
 function localFile(s){return typeof s==='string'&&s.length<4096&&!s.startsWith('//')&&!s.startsWith('\\\\')&&!/^https?:|^file:|^data:|^javascript:|^command:|^mailto:/i.test(s)&&/\.[\w+-]+(?::\d+(?::\d+)?)?$/.test(s)}
 function draftAppend(old,value){return old.trim()?old+'\n\n'+value:value}
 function fileChange(c){if(c?.type==='edit'&&typeof c.filePath==='string'&&typeof c.oldString==='string'&&typeof c.newString==='string')return {path:c.filePath,before:c.oldString,after:c.newString,excerpt:true};
 if(c?.type==='write'&&typeof c.filePath==='string'&&typeof c.content==='string')return {path:c.filePath,before:typeof c.previousContent==='string'?c.previousContent:null,after:c.content,excerpt:false};return null}
 return {Store,localFile,draftAppend,fileChange,mark}
});
