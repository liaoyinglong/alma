/* A lightweight DOM projection of Alma's existing REST/WS protocol.
   No model API, history database, arbitrary navigation or remote command bridge. */
(() => {
 const $=s=>document.getElementById(s),{request,socket,emit}=AlmaBridge,{Store,localFile,draftAppend,fileChange}=AlmaState;
 const store=new Store(),drafts=new Map(),rowNodes=new Map(),pendingTurns=new Map(),images=new Map(),activeRequests=new Map();
 let catalog={},active='',thread=null,models=[],connected=false,ws=null,loadVersion=0,loading=false,queued=[],snapshotTimer=0,renderTimer=0,olderCount=80,changesOpen=false,selectedText='',composing=false;
 const draft=$('draft'),messages=$('messages'),scroll=$('scroll'),test=document.body.dataset.test==='true';
 const el=(tag,text,cls)=>{const n=document.createElement(tag);if(text!==undefined)n.textContent=String(text);if(cls)n.className=cls;return n};
 const button=(label,action,cls)=>{const b=el('button',label,cls);b.type='button';b.onclick=action;return b};
 const notice=s=>{$('notice').textContent=s||'';$('notice').hidden=!s};
 const error=e=>notice(e?.message||'Alma request failed');
 const read=async(path,options)=>{const r=await request(path,options);if(!r.ok)throw Error('Alma HTTP '+r.status);return r.json()};
 const post=(path,body,method='POST')=>read(path,{method,headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
 const threadPath=()=>'/api/threads/'+encodeURIComponent(active);
 const draftOf=(id=active)=>{if(!drafts.has(id))drafts.set(id,{text:'',files:[]});return drafts.get(id)};
 const doAction=fn=>()=>Promise.resolve().then(fn).catch(error);
 const status=()=>{$('status').textContent=connected?'Connected':'Reconnecting…';$('activity').textContent=thread?.isGenerating?'Generating…':pendingTurns.has(active)?'Waiting for server…':'';const d=draftOf(),pending=pendingTurns.has(active);$('send').disabled=!active||!connected||!thread||pending||d.files.some(f=>f.uploading)||!(draft.value.trim()||d.files.length);$('send').textContent=thread?.isGenerating?'Steer':'Send';$('stop').hidden=!thread?.isGenerating;draft.disabled=!active;$('changeButton').disabled=!active;};
 function opts(select,items,value,placeholder){select.replaceChildren(new Option(placeholder,''));for(const i of items)select.add(new Option(i.title,i.id));select.value=value||''}
 function catalogDraw(){opts($('projects'),(catalog.projects||[]).map(w=>({id:w.id,title:(w.parent?'↳ ':'')+w.name+(w.branch?' · '+w.branch:'')})),catalog.project,'Choose project');opts($('threads'),(catalog.threads||[]).filter(t=>!catalog.project||t.workspaceId===catalog.project).map(t=>({id:t.id,title:(t.busy?'• ':'')+t.title})),active,'Select existing chat');$('new').disabled=!catalog.project;$('addProject').disabled=!!catalog.remote}
 function modelDraw(){const model=thread?.model||'';opts($('model'),models.map(m=>({id:m.providerId+':'+m.id,title:m.name||m.id})),model,'Current model');if(model&&!Array.from($('model').options).some(o=>o.value===model)){$('model').add(new Option(model,model));$('model').value=model}const current=models.find(m=>m.providerId+':'+m.id===model);const levels=current?.capabilities?.reasoningLevels||[];opts($('effort'),levels.map(l=>({id:typeof l==='string'?l:l.value||l.id,title:typeof l==='string'?l:l.label||l.name||l.value||l.id})),thread?.reasoningEffort,'Default');if(thread?.reasoningEffort&&!$('effort').value){$('effort').add(new Option(thread.reasoningEffort,thread.reasoningEffort));$('effort').value=thread.reasoningEffort}$('effort').disabled=!active||(!levels.length&&!current?.capabilities?.reasoning)}
 function snapshotState(){if(test)emit({kind:'testState',state:{active,draft:draft.value,attachments:draftOf().files.map(f=>({name:f.name,uploaded:!!f.url})),text:messages.innerText,connected,approvals:$('handoffs').innerText}})}
 function nativeLink(target,kind='file'){emit({kind,threadId:active,value:target})}
 // Build Markdown with the token tree; no innerHTML, active HTML, href, remote
 // media, or script execution from messages. Only file links invoke native UI.
 function inline(parent,tokens,fallback=''){if(!tokens){parent.append(document.createTextNode(fallback));return}for(const t of tokens){
   if(t.type==='link'){if(localFile(t.href)){parent.append(button(t.text||t.href,()=>nativeLink(t.href),'filelink'))}else parent.append(el('span',(t.text||t.href)+(t.text===t.href?'':' ('+t.href+')')))}
   else if(t.type==='image')parent.append(el('span','[Image: '+(t.text||'')+']'));
   else if(t.type==='codespan'){const c=el('code',t.text);if(localFile(t.text))c.replaceChildren(button(t.text,()=>nativeLink(t.text),'filelink'));parent.append(c)}
   else if(t.type==='br')parent.append(el('br'));
   else if(['strong','em','del'].includes(t.type)){const c=el(t.type);inline(c,t.tokens,t.text);parent.append(c)}
   else if(t.tokens)inline(parent,t.tokens,t.text);
   else {const s=t.text??t.raw??'';const pieces=String(s).split(/((?:[A-Za-z0-9_.@-]+[\\/])+[A-Za-z0-9_.@ -]+\.[A-Za-z0-9]+(?::\d+(?::\d+)?)?)/g);for(let i=0;i<pieces.length;i++){const x=pieces[i];if(i%2&&localFile(x))parent.append(button(x,()=>nativeLink(x),'filelink'));else parent.append(document.createTextNode(x))}}
 }}
 function blocks(parent,tokens){for(const t of tokens){let n;
   switch(t.type){
    case 'space':continue;
    case 'heading':n=el('h'+Math.min(6,Math.max(1,t.depth)));inline(n,t.tokens,t.text);break;
    case 'paragraph':case 'text':n=el('p');inline(n,t.tokens,t.text);break;
    case 'code':n=el('pre');n.append(el('code',t.text));break;
    case 'blockquote':n=el('blockquote');blocks(n,t.tokens||[]);break;
    case 'list':n=el(t.ordered?'ol':'ul');if(t.ordered&&Number.isInteger(t.start))n.start=t.start;for(const item of t.items){const li=el('li');if(item.task)li.append(document.createTextNode(item.checked?'☑ ':'☐ '));blocks(li,item.tokens||[]);n.append(li)}break;
    case 'table':n=el('table');for(const [i,row] of [t.header,...t.rows].entries()){const tr=el('tr');for(const cell of row){const td=el(i?'td':'th');inline(td,cell.tokens,cell.text);tr.append(td)}n.append(tr)}break;
    case 'hr':n=el('hr');break;
    default:n=el('p',t.raw||t.text||'');
   }parent.append(n)}}
 function markdown(parent,text){try{blocks(parent,marked.lexer(String(text||''),{gfm:true}))}catch{parent.append(el('p',text||''))}}
 function details(title,value,key){const d=el('details');d.dataset.key=key;d.append(el('summary',title));if(typeof value==='string')markdown(d,value);else if(value!==undefined)d.append(el('pre',JSON.stringify(value,null,2).slice(0,100000)));return d}
 const safeAttachment=url=>{try{const u=new URL(url,'http://127.0.0.1');if(!['127.0.0.1','localhost','alma.invalid'].includes(u.hostname)||!/^\/api\/(?:attachments|gallery)\//.test(u.pathname))return null;return u.pathname+u.search}catch{return null}};
 async function imageURL(url){const route=safeAttachment(url);if(!route)return null;if(images.has(route))return images.get(route);const pending=(async()=>{const r=await request(route);if(!r.ok)return null;const blob=await r.blob();return /^image\/(?:png|jpeg|gif|webp|bmp)$/i.test(blob.type)?URL.createObjectURL(blob):null})();images.set(route,pending);return pending}
 function attachment(parent,p){const n=el('div',undefined,'attachment');n.append(el('span',p.filename||'Attachment'));if(/^image\//.test(p.mediaType||'')){imageURL(p.url).then(src=>{if(src){const img=el('img');img.src=src;img.alt=p.filename||'Image';n.append(img)}}).catch(()=>{})}parent.append(n)}
 function renderPart(parent,p,i){if(!p)return;
   if(p.type==='text'){markdown(parent,p.text);return}
   if(p.type==='reasoning'){parent.append(details('Thinking'+(p.state==='streaming'?'…':''),p.text,'reason-'+i));return}
   if(p.type==='file'){attachment(parent,p);return}
   if(p.type==='dynamic-tool'||p.type?.startsWith('tool-')){const name=p.toolName||p.type.slice(5),d=details(name+' · '+(p.state||'tool'),p.input,'tool-'+(p.toolCallId||i));if(p.output!==undefined)d.append(el('pre',typeof p.output==='string'?p.output:JSON.stringify(p.output,null,2).slice(0,100000)));if(p.errorText)d.append(el('p',p.errorText));if(p.stream)d.append(el('pre',String(p.stream.stdout||'')+'\n'+String(p.stream.stderr||'')));const file=p.input?.file_path||p.input?.filePath;if(localFile(file)){d.append(button('Open file',()=>nativeLink(file)));d.append(button('Git HEAD diff',()=>nativeLink(file,'diff')))}parent.append(d);return}
   if(p.type==='source-url'||p.type==='source-document'){parent.append(el('small',p.title||p.url||p.sourceId));return}
   if(p.type?.startsWith('data-'))parent.append(details(p.type.slice(5),p.data,'data-'+i))
 }
 function render(){renderTimer=0;const follow=scroll.scrollHeight-scroll.scrollTop-scroll.clientHeight<70;
   const rows=store.values();if(!rows.length){messages.replaceChildren(el('div',active?'No messages yet.':'Select an existing Alma conversation.','empty'));rowNodes.clear()}
   else {for(const n of [...messages.children])if(n.classList.contains('empty'))n.remove();const keep=new Set();
    for(const [index,row] of rows.entries()){keep.add(row.id);const key=JSON.stringify(row.message)+'|'+(index===rows.length-1&&!thread?.isGenerating),prior=rowNodes.get(row.id);let node=prior?.node;
      if(!node||prior.key!==key){const opened=new Set(node?[...node.querySelectorAll('details[open]')].map(d=>d.dataset.key):[]);const replacement=el('article',undefined,'message '+(row.message.role==='user'?'user':'assistant'));replacement.append(el('div',row.message.role==='user'?'You':'Alma','label'));const c=el('div',undefined,'content');for(const [i,p] of row.message.parts.entries())renderPart(c,p,i);replacement.append(c);if(row.message.role==='assistant'&&!thread?.isGenerating&&index===rows.length-1)replacement.append(button('Retry',doAction(()=>send(true,row.id)),'message-action'));for(const d of replacement.querySelectorAll('details'))if(opened.has(d.dataset.key))d.open=true;
        if(node)node.replaceWith(replacement);node=replacement;rowNodes.set(row.id,{node,key})
      }const at=messages.children[index];if(at!==node)messages.insertBefore(node,at||null);
    }for(const [id,v] of rowNodes)if(!keep.has(id)){v.node.remove();rowNodes.delete(id)}
   }if(follow)scroll.scrollTop=scroll.scrollHeight;status();snapshotState()
 }
 function scheduleRender(){if(!renderTimer)renderTimer=setTimeout(render,40)}
 function drawDraft(){const d=draftOf();draft.value=d.text;const n=$('attachments');n.replaceChildren();for(const f of d.files){const chip=el('div',undefined,'chip');if(f.preview){const img=el('img');img.src=f.preview;img.alt=f.name;chip.append(img)}chip.append(el('span',f.name+(f.uploading?' …':'')));chip.append(button('×',()=>{d.files=d.files.filter(x=>x!==f);if(f.preview)URL.revokeObjectURL(f.preview);drawDraft()}));n.append(chip)}status();snapshotState()}
 function updateDraft(value){const d=draftOf();d.text=value;draft.value=value;status();snapshotState()}
 async function upload(blob,name,target=active){if(!target)throw Error('Choose an Alma conversation');if(!blob.size||blob.size>16*1024*1024)throw Error('Attachment must be under 16 MB');const d=draftOf(target),image=/^image\/(png|jpeg|webp|gif|bmp)$/i.test(blob.type),f={name,uploading:true,preview:image?URL.createObjectURL(blob):null};d.files.push(f);if(target===active)drawDraft();
   try{const r=await read('/api/attachments/'+(image?'image':'file'),{method:'POST',headers:{'Content-Type':blob.type||'application/octet-stream',...(image?{}:{'X-Alma-Filename':encodeURIComponent(name)})},body:blob});if(!image){if(!r.filePath)throw Error('Alma did not return a file path');d.files=d.files.filter(x=>x!==f);d.text=draftAppend(d.text,r.filePath.includes(' ')?'"'+r.filePath+'"':r.filePath);return}if(!r.url)throw Error('Alma did not return an attachment');Object.assign(f,{url:r.url,mediaType:r.mediaType||blob.type||'application/octet-stream',name:r.filename||name,uploading:false});}
   catch(e){d.files=d.files.filter(x=>x!==f);if(f.preview)URL.revokeObjectURL(f.preview);throw e}finally{if(active===target)drawDraft()}
 }
 function ackPending(row){const p=pendingTurns.get(row.threadId||active);const id=row.metadata?.optimisticId||row.message?.metadata?.optimisticId;if(p&&id===p.id){pendingTurns.delete(row.threadId||active);if((row.threadId||active)===active){$('restoreDraft').hidden=true;notice('')}}}
 function applyEvent(frame){const d=frame.data||{};const id=d.threadId||d.id;if(frame.type==='thread_created'||frame.type==='thread_deleted'||frame.type==='thread_updated'){emit({kind:'refresh'});if(d.id===active&&frame.type==='thread_updated'){thread={...thread,...d};modelDraw()}}
   if(frame.type==='thread_generating'&&d.id===active){thread={...thread,isGenerating:!!d.isGenerating};scheduleRender();return}
   if(['generation_completed','generation_stopped','generation_error'].includes(frame.type)&&id===active){if(thread)thread.isGenerating=false;resnapshot();if(frame.type==='generation_error')notice('Generation failed on Alma.');status();return}
   if(d.threadId!==active)return;
   if(frame.type==='message_added'||frame.type==='message_updated'){const row=d.message?.parts?d:d.message?.message?d.message:d;ackPending(row);if(store.upsert(row))scheduleRender()}
   else if(frame.type==='message_deleted'){store.delete(d.messageId||d.id);scheduleRender()}
   else if(frame.type==='message_delta'){for(const delta of d.deltas||[d]){const r=store.delta(delta);if(r==='gap'){resnapshot();break}else if(r==='applied')scheduleRender()}}
 }
 async function loadSnapshot(target=active){if(!target)return;const version=++loadVersion;loading=true;queued=[];try{const t=await read('/api/threads/'+encodeURIComponent(target)+'?tail='+olderCount);if(version!==loadVersion||target!==active)return;
    thread=t;store.reset(t.messages);for(const row of t.messages||[])ackPending(row);const wait=queued;queued=[];loading=false;
    // Authoritative live snapshots include streamEpoch/streamSeq. Replay only
    // marked known deltas; unmarked buffered deltas trigger another snapshot.
    for(const frame of wait){if(frame.type==='message_delta'){const d=frame.data||{};if(!(d.deltas||[d]).every(x=>store.marks.get(x.messageId)?.known)){resnapshot();continue}}applyEvent(frame)}
    $('older').hidden=!(t.messagesOffset>0);modelDraw();render();if(changesOpen)loadChanges().catch(error);
    if(pendingTurns.has(target)&&!thread.isGenerating&&connected){notice('Previous send not confirmed. It will not be resent automatically.');$('restoreDraft').hidden=false;}
  }catch(e){if(version===loadVersion){loading=false;error(e)}throw e}
 }
 function resnapshot(){clearTimeout(snapshotTimer);snapshotTimer=setTimeout(()=>loadSnapshot().catch(()=>{}),180)}
 function connect(path,onMessage,onOpen){let delay=500;function start(){const s=socket(path);if(path==='/ws/threads')ws=s;s.addEventListener('open',()=>{delay=500;onOpen?.()});s.addEventListener('message',e=>{try{onMessage(JSON.parse(e.data))}catch{notice('Invalid response from Alma')}});s.addEventListener('close',()=>{if(path==='/ws/threads'){connected=false;status();notice(pendingTurns.has(active)?'Connection lost. The previous send will not be repeated automatically.':'Connection lost; reconnecting…')}setTimeout(start,delay);delay=Math.min(8000,delay*2)})}start()}
 async function openThread(id){if(id===active&&thread)return;active=id;thread=null;olderCount=80;$('restoreDraft').hidden=!pendingTurns.has(id);rowNodes.clear();store.reset([]);messages.replaceChildren();catalogDraw();drawDraft();render();refreshHandoffs();await loadSnapshot(id);scroll.scrollTop=scroll.scrollHeight}
 function send(retry=false,messageId=null){if(!active||!thread||!connected||ws?.readyState!==1)throw Error('Connect to Alma first');if(pendingTurns.has(active))throw Error('Previous send has not been confirmed; reconnect or inspect the conversation first');const d=draftOf(),text=d.text,parts=d.files.filter(f=>f.url).map(f=>({type:'file',url:f.url,mediaType:f.mediaType,filename:f.name}));if(!retry){if(d.files.some(f=>f.uploading))throw Error('Wait for attachments');if(!text.trim()&&!parts.length)return;parts.push({type:'text',text})}
   const id=crypto.randomUUID();const data={threadId:active,model:thread.model||$('model').value||undefined,tools:['__auto__'],enabledMCPServerIds:[],userMessage:retry?null:{role:'user',parts},retryOfMessageId:retry?messageId:null,replaceMessageId:null,reasoningEffort:thread.reasoningEffort||undefined,userMessageMetadata:{...(retry?{}:{optimisticId:id}),sentAtTimeZone:Intl.DateTimeFormat().resolvedOptions().timeZone},fromQuickChat:false};
   ws.send(JSON.stringify({type:!retry&&thread.isGenerating?'steer_generation':'generate_response',data}));if(!retry){pendingTurns.set(active,{id,text,files:d.files});d.text='';d.files=[];drawDraft();setTimeout(()=>{if(pendingTurns.get(data.threadId)?.id===id&&active===data.threadId){notice('Send not yet confirmed by Alma. Check the conversation or restore the draft.');$('restoreDraft').hidden=false;resnapshot()}},5000)}status();
 }
 function recoverDraft(){const p=pendingTurns.get(active);if(!p)return;const d=draftOf();d.text=draftAppend(d.text,p.text);d.files.push(...p.files);pendingTurns.delete(active);drawDraft();$('restoreDraft').hidden=true;notice('Draft restored. Verify Alma did not already receive the prior message before sending again.')}
 $('restoreDraft').onclick=recoverDraft;
 async function loadChanges(){if(!active)return;const id=active,reply=await read(threadPath()+'/file-writes');if(id!==active)return;const c=$('changes');c.replaceChildren(el('strong','Recorded tool changes'));for(const raw of (reply.fileWrites||[])){const v=fileChange(raw);if(v)c.append(button((v.excerpt?'Edit excerpt · ':'Write · ')+v.path,()=>nativeLink(JSON.stringify(v),'toolDiff')))}if(c.children.length===1)c.append(el('p','No recorded changes'));c.hidden=!changesOpen}
 const handoffs={approvals:'/api/handoff/tool-approvals',questions:'/api/handoff/user-questions'};
 async function reloadHandoff(kind){const list=await read(handoffs[kind]);activeRequests.set(kind,Array.isArray(list)?list:[]);drawHandoffs()}
 function refreshHandoffs(){for(const k of Object.keys(handoffs))reloadHandoff(k).catch(()=>{})}
 function drawHandoffs(){const h=$('handoffs');h.replaceChildren();for(const [kind,list] of activeRequests){for(const req of list.filter(r=>r.threadId===active)){const c=el('div',undefined,'card');const respond=async response=>{await post(handoffs[kind],{requestId:req.requestId,response});await reloadHandoff(kind)};
   if(kind==='approvals'){c.append(el('strong',req.title||'Tool approval needed'),el('p',req.message));for(const [label,action] of [['Allow once','allow_once'],['Allow always','allow_always'],['Deny','deny']])c.append(button(label,doAction(()=>respond({action}))))}
   else{const answers=[];for(const [i,q] of (req.questions||[]).entries()){c.append(el('strong',q.question||q.header));const fields=[];const wrap=el('div',undefined,'options');for(const opt of q.options||[]){const l=el('label'),inp=el('input');inp.type=q.multiSelect?'checkbox':'radio';inp.name=req.requestId+'-'+i;inp.value=opt.label;fields.push(inp);l.append(inp,document.createTextNode(opt.label));if(opt.description)l.append(el('small',opt.description));wrap.append(l)}const custom=el('input');custom.type=q.isSecret?'password':'text';custom.placeholder='Other answer';if(q.allowCustomAnswer!==false)wrap.append(custom);c.append(wrap);answers.push(()=>({selected:fields.filter(f=>f.checked).map(f=>f.value),custom:q.allowCustomAnswer!==false?custom.value:undefined}))}c.append(button('Submit',doAction(()=>respond({action:'accept',answers:answers.map(f=>f())}))),button('Decline',doAction(()=>respond({action:'decline'}))))}h.append(c)}}snapshotState()}
 const mailbox=AlmaMailbox.inbox(async m=>{emit({kind:'stage',value:'bridge-received'});let ok=false;try{if(m.kind==='open'){await openThread(m.threadId);ok=true}
   else if(m.threadId===active&&m.kind==='draft'&&typeof m.value==='string'){updateDraft(draftAppend(draft.value,m.value));ok=true}
   else if(m.threadId===active&&m.kind==='image'){const v=JSON.parse(m.value),bytes=Uint8Array.from(atob(v.Base64),c=>c.charCodeAt(0));await upload(new Blob([bytes],{type:v.MediaType}),v.Name,m.threadId);ok=true}}catch(e){error(e)}finally{mailbox.ack({kind:'ack',id:m.id,ok});emit({kind:'stage',value:'bridge-ack'})}},emit);
 AlmaBridge.listen=m=>{if(m.kind==='catalog'){catalog=m;catalogDraw()}else if(m.kind==='active'){catalog.active=m.id;catalog.project=m.project;catalogDraw()}else if(m.kind==='bridge')mailbox.receive(m.payload);else if(m.kind==='offline')notice('Start Alma then refresh.');else if(test&&m.kind==='testProbe'){snapshotState()}else if(test&&m.kind==='testClick'){const target=m.target; if(target==='link')[...messages.querySelectorAll('.filelink')].find(b=>b.textContent.endsWith(':2'))?.click();else if(target==='changes')$('changeButton').click();else if(target==='recorded')$('changes').querySelector('button')?.click();else if(target==='send')$('send').click();else if(target==='allow')$('handoffs').querySelector('button')?.click();}};
 $('projects').onchange=()=>emit({kind:'project',id:$('projects').value});$('threads').onchange=()=>{if($('threads').value)emit({kind:'open',id:$('threads').value})};$('new').onclick=()=>emit({kind:'new'});$('refresh').onclick=()=>{emit({kind:'refresh'});resnapshot();refreshHandoffs()};$('addProject').onclick=()=>emit({kind:'addProject'});
 $('model').onchange=doAction(async()=>{if(!active)return;await post(threadPath(),{model:$('model').value},'PUT');await loadSnapshot()});$('effort').onchange=doAction(async()=>{if(!active)return;await post(threadPath(),{reasoningEffort:$('effort').value||null},'PUT');await loadSnapshot()});
 $('older').onclick=doAction(async()=>{const prev=scroll.scrollHeight;olderCount=Math.min(2000,olderCount+80);await loadSnapshot();scroll.scrollTop=scroll.scrollHeight-prev});$('changeButton').onclick=doAction(async()=>{changesOpen=!changesOpen;$('changes').hidden=!changesOpen;if(changesOpen)await loadChanges()});
 draft.oninput=()=>{draftOf().text=draft.value;status();snapshotState()};draft.addEventListener('compositionstart',()=>composing=true);draft.addEventListener('compositionend',()=>composing=false);draft.onkeydown=e=>{if(e.key==='Enter'&&!e.shiftKey&&!e.isComposing&&!composing&&!$('send').disabled){e.preventDefault();doAction(()=>send())()}};$('send').onclick=doAction(()=>send());$('stop').onclick=doAction(()=>{if(!connected)throw Error('Not connected');ws.send(JSON.stringify({type:'stop_generation',data:{threadId:active}}))});
 $('files').onchange=async()=>{const target=active;for(const f of $('files').files)try{await upload(f,f.name,target)}catch(e){error(e)}$('files').value=''};
 draft.addEventListener('paste',e=>{const files=[...e.clipboardData.files];if(files.length){e.preventDefault();const target=active,plain=e.clipboardData.getData('text/plain');if(plain)updateDraft(draftAppend(draft.value,plain));for(const f of files)upload(f,f.name,target).catch(error)}});
 document.body.addEventListener('dragover',e=>{if(e.dataTransfer.types.includes('Files')){e.preventDefault();document.body.classList.add('dragging')}});document.body.addEventListener('dragleave',()=>document.body.classList.remove('dragging'));document.body.addEventListener('drop',e=>{if(e.dataTransfer.files.length){e.preventDefault();const target=active;for(const f of e.dataTransfer.files)upload(f,f.name,target).catch(error)}document.body.classList.remove('dragging')});
 document.addEventListener('selectionchange',()=>{const s=window.getSelection();selectedText=s&&messages.contains(s.anchorNode)&&messages.contains(s.focusNode)?s.toString().slice(0,20000):'';$('quote').hidden=!selectedText});$('quote').onmousedown=e=>e.preventDefault();$('quote').onclick=()=>{if(selectedText)updateDraft(draftAppend(draft.value,selectedText.split('\n').map(l=>'> '+l).join('\n')));$('quote').hidden=true;draft.focus()};
 addEventListener('error',()=>emit({kind:'stage',value:'script-error'}));addEventListener('unhandledrejection',()=>emit({kind:'stage',value:'promise-rejection'}));
 emit({kind:'stage',value:'document-loaded'});emit({kind:'ready'});read('/api/models').then(r=>{models=r.data||[];modelDraw()}).catch(error);
 connect('/ws/threads',frame=>{if(loading){if(queued.length<512)queued.push(frame);else resnapshot()}else applyEvent(frame)},()=>{connected=true;notice('');status();if(active)resnapshot();emit({kind:'refresh'})});
 for(const [kind,route] of Object.entries(handoffs))connect(route.replace('/api/','/ws/'),()=>reloadHandoff(kind).catch(()=>{}),()=>reloadHandoff(kind).catch(()=>{}));
})();
