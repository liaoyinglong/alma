// Offline, deterministic before/after capture through the actual fallback
// turn prompt, skill inventory/assembler, timestamp and saved-context paths.
// Copy this fixture unchanged to the pre-PR revision to reproduce baseline.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { afterAll, expect, it, vi } from 'vitest';
import type { ModelMessage } from 'ai';
import type { BasePromptFacts } from './turn-prompt';
import type { TurnContext } from './turnContext';
const home=fs.mkdtempSync(path.join(os.tmpdir(),'alma-budget-'));
vi.mock('./headless/electron-shim',()=>({app:{getPath:()=>home,getAppPath:()=>home,isPackaged:false}}));
vi.mock('./remote/remoteHostService',()=>({resolveHostIdForPath:()=>undefined}));
vi.mock('./database-sqlite',()=>({databaseService:{getMessageMetadataByThreadId:()=>[]}}));
vi.mock('./mood-context',()=>({loadMoodContext:vi.fn()}));
vi.mock('./persona-context',()=>({loadPersonaContext:vi.fn()}));
vi.mock('./shellDetector',()=>({getShellInfo:vi.fn(),isPwsh:vi.fn()}));
vi.mock('./channels/channel-mapping',()=>({channelMappingService:{getMappingByThreadId:()=>null}}));
vi.mock('./references/timeClues',()=>({readTimeClues:()=>({clues:[{id:'unrelated',threadId:'elsewhere',text:'unrelated date expression'}]})}));
const { skillsManager } = await import('./skills/skillsManager');
const { assembleBasePrompt } = await import('./turn-prompt');
const { turnSkills } = await import('./turn-skills');
const { buildTurnGuide } = await import('./turn-guide');
const { placeTurnContexts } = await import('./turnContext');
const { buildEffectiveMessages } = await import('./compaction-view');
const { estimateTokensFromText } = await import('./token-counter');
const factsList=JSON.parse(fs.readFileSync(path.join(__dirname,'../server-go/internal/turnprompt/testdata/cases.json'),'utf8')) as {name:string;facts:BasePromptFacts}[];
afterAll(()=>{vi.unstubAllEnvs();fs.rmSync(home,{recursive:true,force:true})});
function prefix(a:string,b:string){let n=0;while(n<a.length&&n<b.length&&a[n]===b[n])n++;return Buffer.byteLength(a.slice(0,n))}
it('captures the same 20-turn request fixture for built-in and ACP with saved history',async()=>{
 vi.stubEnv('ALMA_LITE','1');
 await skillsManager.loadSkills();
 const all=skillsManager.getEnabledSkills();
 const results:unknown[]=[];
 for(const acp of [false,true]){
  const f={...factsList.find(x=>x.name==='lite-darwin-acp-everything')!.facts,acp,threadId:'fixture-id',workspacePath:'/workspace/fixture',lite:true};
  const request={threadId:f.threadId,hasThread:true,workspacePath:f.workspacePath,auto:true,analysisSkillIds:[],presentation:false,threadSkillIds:null,allow:null,forceNoTools:false,acp,enabledSkills:all};
  const skills=turnSkills(request);
  const saved=new Map<string,TurnContext>(); const ids:string[]=[]; const rows:any[]=[];
  let prior='';
  for(let i=1;i<=20;i++){
   const now=new Date(Date.UTC(2026,11,10+i,2,3,4));
   const facts={...f,clock:{...f.clock,date:i+10,time:'10:03:04',day:now.getUTCDay(),hours:10,minutes:3,timezoneOffset:-480}};
   // Clock's actual fields are the same fixture on both revisions; ensure
   // the authoritative date computed by the original prompt can change.
   facts.clock.year=2026;facts.clock.month=11;facts.clock.date=i+10;
   const base=assembleBasePrompt(facts);
   const guide=await buildTurnGuide({now,sourceZone:'Asia/Shanghai',toolSearch:false,acp,artifacts:false,workspacePath:f.workspacePath});
   const id='u'+i;ids.push(id);rows.push({id,createdAt:now.toISOString(),metadata:{sentAtTimeZone:'Asia/Shanghai'},message:{id,role:'user',parts:[{type:'text',text:'hello, fixture '+i}]}});
   const messages=buildEffectiveMessages(rows).map(m=>({role:m.role,content:m.parts.map(p=>p.type==='text'?{type:'text',text:p.text}:p)})) as ModelMessage[];
   const once=[...base.once??[],...(skills.picked?[skills.picked]:[]),...(guide.clues.trim()?['<time_clues>\n'+guide.clues.trim()+'\n</time_clues>']:[])];
   const placed=placeTurnContexts(messages,ids,saved,{memory:'',fileMemory:base.fileMemoryContext,dynamic:base.dynamicContext,once})!;
   saved.set(id,placed.context);
   const system=(base.systemPrompt+guide.prompt+skills.prompt).replaceAll(path.resolve(__dirname,'..'),'/fixture/alma');
   const wire=JSON.stringify({system,messages});
   if([1,2,20].includes(i))results.push({acp,turn:i,systemBytes:Buffer.byteLength(system),wireBytes:Buffer.byteLength(wire),estimatedTextTokens:estimateTokensFromText(system+messages.map(m=>JSON.stringify(m.content)).join('\n')),previousCommonPrefixBytes:prefix(prior,wire),threadIdentityOccurrences:(wire.match(/(?:THREAD ID -|Thread ID:)/g)||[]).length,enabled:all.length,context:placed.context.dynamic.slice(0,400),sentAt:JSON.stringify(messages.at(-1)?.content).match(/\[Message sent-at:[^\]]+\]/)?.[0]});
   prior=wire;
   rows.push({id:'a'+i,message:{id:'a'+i,role:'assistant',parts:[{type:'text',text:'ok '+i}]}});
  }
 }
 console.log('CONTEXT_BUDGET '+JSON.stringify(results));
 expect(results).toHaveLength(6);
});
