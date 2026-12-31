// Compact Alma-native model combobox: search / Favorites / provider groups /
// check, label, hover-star, capability line. Based on desktop-native's
// composer_model.go and composer_model_groups.go, constrained to a sidebar.
import { createMemo, createSignal, For, Show } from 'solid-js';
import type { Actions, Option, ViewState } from './types';
import { brands } from './model-provider-icons';
import { AnchoredPopup, composerWidth } from './anchored-popup';

const paths = {
    search: 'M21 21l-4.35-4.35M19 11a8 8 0 1 1-16 0 8 8 0 0 1 16 0',
    check: 'm5 12 4 4L19 6',
    star: 'm12 2 3.1 6.3 7 .9-5 5 .9 7-6-3.2L6 21l1-7-5-5 7-.9z',
    down: 'm6 9 6 6 6-6',
    right: 'm9 6 6 6-6 6',
    back: 'm15 6-6 6 6 6',
    eye: 'M2 12s3-7 10-7 10 7 10 7-3 7-10 7S2 12 2 12Zm13 0a3 3 0 1 0-6 0 3 3 0 1 0 6 0',
    wrench: 'M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-3 3-3-3z',
    code: 'm8 6-6 6 6 6m8-12 6 6-6 6m-2-15-4 18',
    brain: 'M12 4a3 3 0 0 0-5.5 1.7A4 4 0 0 0 4 13a4 4 0 0 0 3 6.5A3 3 0 0 0 12 20m0-16a3 3 0 0 1 5.5 1.7A4 4 0 0 1 20 13a4 4 0 0 1-3 6.5A3 3 0 0 1 12 20V4M7 9l3 2m7-2-3 2',
    bulb: 'M9 18v-2a6 6 0 1 1 6 0v2M9 18h6m-5 4h4',
    zap: 'M13 2 3 14h8l-1 8 11-12h-8z',
    terminal: 'm4 5 6 6-6 6m9 1h7',
    blocks: 'M4 4h6v6H4zm10 0h6v6h-6zM4 14h6v6H4zm10 0h6v6h-6z',
};
export function ModelGlyph(props: {name:keyof typeof paths; filled?:boolean}) {
    return <svg aria-hidden="true" viewBox="0 0 24 24" width="14" height="14" fill={props.filled?'currentColor':'none'} stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d={paths[props.name]}/></svg>;
}
const typeBrand: Record<string,string>={openai:'OpenAI',anthropic:'Anthropic',google:'Gemini',aihubmix:'AiHubMix',openrouter:'OpenRouter',deepseek:'DeepSeek',copilot:'GithubCopilot',azure:'AzureAI',moonshot:'Moonshot',volcengine:'Volcengine',ollama:'Ollama','claude-subscription':'Claude'};
export function ProviderGlyph(props:{model?:Option;brand?:string}) {
    const icon=()=> {
        const key=props.brand||props.model?.providerIcon||typeBrand[props.model?.providerType||'']||'';
        return Object.hasOwn(brands,key)?brands[key]:undefined;
    };
    // Only static, checked-in trusted SVG bodies, never provider data as markup.
    return <Show when={icon()} fallback={<ModelGlyph name={props.model?.providerType==='acp'?'terminal':'blocks'}/>}>{v=><svg aria-hidden="true" class="provider-glyph" viewBox={v()[0]} width="14" height="14" fill="currentColor" innerHTML={v()[1]}/>}</Show>;
}
const effortLong:Record<string,string>={off:'Off',low:'Low',medium:'Medium',high:'High',xhigh:'Extra High',max:'Max',ultra:'Ultra',persistent:'Persistent'};
const effortShort:Record<string,string>={...effortLong,medium:'Med',xhigh:'XHigh',persistent:'Persist'};
export const effortTitle=(s:string,short=false)=>(short?effortShort:effortLong)[s]||s;
const contextLabel=(n:number)=>n>=1000000?Math.round(n/1000000)+'M':Math.round(n/1000)+'K';
function Capabilities(p:{model:Option}) {
    const c=()=>p.model.capabilities||{};
    return <span class="model-caps">
        <Show when={c().vision}><span title="Vision"><ModelGlyph name="eye"/></span></Show>
        <Show when={c().functionCalling}><span title="Tools"><ModelGlyph name="wrench"/></span></Show>
        <Show when={!c().functionCalling&&c().functionCallingViaXml}><span title="Tools (via XML)"><ModelGlyph name="code"/></span></Show>
        <Show when={c().reasoning}><span title="Reasoning"><ModelGlyph name="brain"/></span></Show>
        <Show when={typeof c().contextWindow==='number'&&Number.isFinite(c().contextWindow)&&c().contextWindow!>0}><span title={c().contextWindow!.toLocaleString()+' tokens'}>{contextLabel(c().contextWindow!)}</span></Show>
    </span>;
}
type Group={id:string;name:string;models:Option[];brand?:string};
// Native groups common model vendor prefixes/families only when a router has
// at least eight models across two known vendors. Unknown prefixes still get
// their own name, not an invented brand. This mirrors the native behavior.
const vendors:Record<string,[string,string]>={openai:['OpenAI','OpenAI'],anthropic:['Anthropic','Anthropic'],google:['Google','Gemini'],deepseek:['DeepSeek','DeepSeek'],qwen:['Qwen','Qwen'],moonshotai:['Moonshot AI','Kimi'],'z-ai':['Z.ai','ZAI'],'x-ai':['xAI','XAI'],meta:['Meta','Meta'],mistral:['Mistral','Mistral'],minimax:['MiniMax','Minimax']};
const aliases:Record<string,string>={gemini:'google',vertex:'google',claude:'anthropic',xai:'x-ai',grok:'x-ai','deepseek-ai':'deepseek',alibaba:'qwen','qwen-ai':'qwen',kimi:'moonshotai',moonshot:'moonshotai',zai:'z-ai',glm:'z-ai',llama:'meta','meta-llama':'meta'};
const families:[RegExp,string][]=[[/^(gpt|chatgpt|codex|o[134](?:-|$))/,'openai'],[/^claude/,'anthropic'],[/^(gemini|gemma|imagen|veo)/,'google'],[/^deepseek/,'deepseek'],[/^(qwen|qwq|qvq)/,'qwen'],[/^(kimi|moonshot)/,'moonshotai'],[/^(glm|chatglm)/,'z-ai'],[/^grok/,'x-ai'],[/^(llama|meta-llama)/,'meta'],[/^(mistral|mixtral|codestral|devstral)/,'mistral'],[/^(minimax|abab)/,'minimax']];
function vendorGroups(ms:Option[]):Group[] {
    if(ms.length<8)return [];
    const groups=new Map<string,Group>();
    for(const m of ms){
        const raw=m.modelId||m.id, id=raw.toLowerCase(), slash=id.indexOf('/'), prefix=slash>0?id.slice(0,slash):'', tail=slash>0?id.slice(slash+1):id;
        const pre=Object.hasOwn(aliases,prefix)?aliases[prefix]:prefix;
        const key=(Object.hasOwn(vendors,pre)?pre:families.find(([re])=>re.test(tail))?.[1])||prefix;
        const v=Object.hasOwn(vendors,key)?vendors[key]:undefined;let g=groups.get(key);
        if(!g){g={id:key,name:v?.[0]||(prefix?raw.slice(0,slash):'Other'),brand:v?.[1],models:[]};groups.set(key,g);}
        g.models.push(m);
    }
    return [...groups.keys()].filter(Boolean).length>=2?[...groups.values()].sort((a,b)=>Number(!a.id)-Number(!b.id)||a.name.localeCompare(b.name)):[];
}
function ordinal(m:Option,q:string){
    const tokens=q.split(/\s+/);
    const fields=[m.title,m.modelId,m.id,m.provider,m.description].map(v=>(v||'').toLowerCase());
    if(!tokens.every(t=>fields.some(v=>v.includes(t))))return -1;
    return fields[0]===q||fields[1]===q?0:fields[0].startsWith(q)||fields[1].startsWith(q)?1:fields[0].includes(q)||fields[1].includes(q)?2:3;
}
export function ModelPicker(props:{state:ViewState;actions:Actions;close:()=>void}) {
    const [query,setQuery]=createSignal(''),[folded,setFolded]=createSignal(new Set<string>()),[page,setPage]=createSignal<string|null>(null),[highlighted,setHighlighted]=createSignal('');
    let panel!:HTMLDivElement,search!:HTMLInputElement;
    const q=()=>query().trim().toLowerCase();
    const hits=createMemo(()=>{
        const result=props.state.models.map((m,i)=>({m,i,rank:q()?ordinal(m,q()):0})).filter(x=>x.rank>=0);
        return result.sort((a,b)=>a.rank-b.rank||(!q()?Number(b.m.id===props.state.model)-Number(a.m.id===props.state.model):0)||a.i-b.i).map(x=>x.m);
    });
    const groups=createMemo(()=>{
        const map=new Map<string,Group>();
        for(const m of hits()){const key=m.providerId||m.provider||'other';let g=map.get(key);if(!g){g={id:key,name:m.provider||'Models',models:[]};map.set(key,g);}g.models.push(m);}
        return [...map.values()];
    });
    const favorites=createMemo(()=>[...new Set(props.state.favorites)].map(id=>hits().find(m=>m.id===id)).filter((m):m is Option=>!!m));
    const currentPage=()=>groups().find(g=>g.id===page());
    const cascade=()=>!q()&&(groups().length>=4||hits().length>24);
    const select=(m:Option)=>{props.actions.model(m.id);props.close();};
    function openGroup(id:string){setPage(id);setHighlighted('');search.focus();queueMicrotask(()=>panel.querySelector('.model-results')?.scrollTo(0,0));}
    function goBack(){setPage(null);setHighlighted('');search.focus();}
    function updateQuery(value:string){setQuery(value);setPage(null);setHighlighted('');panel.querySelector('.model-results')?.scrollTo(0,0);}
    const choices=()=>Array.from(panel.querySelectorAll<HTMLButtonElement>('[data-picker-choice]'));
    function navigate(e:KeyboardEvent) {
        if(e.key==='Escape'){e.preventDefault();e.stopPropagation();page()?goBack():props.close();return;}
        if(e.target!==search||e.isComposing)return;
        const items=choices(),i=items.findIndex(x=>x.id===highlighted());
        if(!items.length)return;
        if(e.key==='ArrowLeft'&&page()&&!q()){e.preventDefault();goBack();return;}
        if(e.key==='ArrowDown'||e.key==='ArrowUp'||e.key==='Home'&&e.ctrlKey||e.key==='End'&&e.ctrlKey){
            e.preventDefault();const n=e.key==='Home'?0:e.key==='End'?items.length-1:i<0?(e.key==='ArrowUp'?items.length-1:0):Math.max(0,Math.min(items.length-1,i+(e.key==='ArrowDown'?1:-1)));
            setHighlighted(items[n].id);items[n].scrollIntoView({block:'nearest'});return;
        }
        if(e.key==='Enter'||e.key==='ArrowRight'&&items[i]?.dataset.modelGroup){e.preventDefault();(items[i]||items[0]).click();}
    }
    function Row(p:{model:Option;section:string}) {
        const uid=()=> 'model-choice-'+encodeURIComponent(p.section+':'+p.model.id);
        const chosen=()=>p.model.id===props.state.model;
        const starred=()=>props.state.favorites.includes(p.model.id);
        return <div class={'model-option '+(chosen()?'chosen ':'')+(highlighted()===uid()?'highlighted':'')}>
            <button type="button" role="option" aria-selected={chosen()?'true':'false'} id={uid()} class="model-select" data-model-id={p.model.id} data-picker-choice=""
                title={p.model.title+' · '+(p.model.modelId||p.model.id)+(p.model.description?' — '+p.model.description:'')} onClick={()=>select(p.model)}>
                <span class={'model-check '+(chosen()?'visible':'')}><ModelGlyph name="check"/></span>
                <span class="model-details"><span class="model-name">{p.model.title}</span>
                    <Show when={p.model.description}><span class="model-description">{p.model.description}</span></Show>
                    <span class="model-meta"><Capabilities model={p.model}/><span class="model-id" title={p.model.modelId||p.model.id}>{p.model.modelId||p.model.id}</span></span>
                </span>
            </button>
            <button type="button" class={'model-star '+(starred()?'starred':'')} aria-pressed={starred()?'true':'false'}
                title={starred()?'Remove from favorites':'Add to favorites'} aria-label={'Favorite '+p.model.title}
                onClick={()=>props.actions.favorite(p.model.id)}><ModelGlyph name="star" filled={starred()}/></button>
        </div>;
    }
    function GroupRows(p:{group:Group}){
        const vendors=()=>q()?[]:vendorGroups(p.group.models);
        return <Show when={vendors().length} fallback={<For each={p.group.models}>{m=><Row model={m} section={p.group.id}/>}</For>}>
            <For each={vendors()}>{v=><><div class="model-group-title model-vendor"><ProviderGlyph brand={v.brand} model={v.models[0]}/><span>{v.name}</span></div><For each={v.models}>{m=><Row model={m} section={p.group.id+':'+v.id}/>}</For></>}</For>
        </Show>;
    }
    return <AnchoredPopup id="modelPopup" class="popup model-popup" anchor={()=>document.getElementById('modelButton')} width={composerWidth(310)} maxHeight={335} onPanel={el=>panel=el} autoFocus={()=>search} role="dialog" label="Choose model" onKeyDown={navigate}>
        <div class="model-search-row"><ModelGlyph name="search"/><input id="modelSearch" type="text" role="combobox" aria-expanded="true" aria-autocomplete="list" aria-controls="modelResults" aria-activedescendant={highlighted()||undefined}
            aria-label="Search models" placeholder="Search models…" value={query()} onInput={e=>updateQuery(e.currentTarget.value)} ref={el=>{search=el;}}/></div>
        <Show when={currentPage()}>{g=><button id="modelGroupPage" type="button" class="model-page-back" onClick={goBack}><ModelGlyph name="back"/><ProviderGlyph model={g().models[0]}/><span>{g().name}</span></button>}</Show>
        <div id="modelResults" class="model-results" role="listbox" aria-label="Available models">
            <Show when={currentPage()} fallback={<>
                <Show when={favorites().length}><div class="model-group-title"><ModelGlyph name="star"/><span>Favorites</span></div><For each={favorites()}>{m=><Row model={m} section="favorites"/>}</For></Show>
                <For each={groups()} fallback={<div class="model-empty">No model found.</div>}>{g=><section class="model-group">
                    <Show when={cascade()} fallback={<>
                        <button type="button" class="model-group-title" aria-expanded={!folded().has(g.id)||!!q()?'true':'false'} onClick={()=>{if(q())return;const n=new Set(folded());n.has(g.id)?n.delete(g.id):n.add(g.id);setFolded(n);setHighlighted('')}}><ProviderGlyph model={g.models[0]}/><span>{g.name}</span><Show when={!q()}><ModelGlyph name={folded().has(g.id)?'right':'down'}/></Show></button>
                        <Show when={!folded().has(g.id)||!!q()}><GroupRows group={g}/></Show>
                    </>}>
                        <button type="button" id={'model-group-'+encodeURIComponent(g.id)} role="option" aria-selected="false" class={'model-group-title model-group-drill '+(highlighted()==='model-group-'+encodeURIComponent(g.id)?'highlighted':'')} data-picker-choice="" data-model-group={g.id} onClick={()=>openGroup(g.id)}><ProviderGlyph model={g.models[0]}/><span>{g.name}</span><Show when={g.models.some(m=>m.id===props.state.model)}><ModelGlyph name="check"/></Show><small>{g.models.length}</small><ModelGlyph name="right"/></button>
                    </Show>
                </section>}</For>
            </>}>{g=><GroupRows group={g()}/>}</Show>
        </div>
    </AnchoredPopup>;
}
export function ReasoningPicker(props:{state:ViewState;actions:Actions;close:()=>void}){
    return <AnchoredPopup id="effortPopup" class="popup reasoning-popup" anchor={()=>document.getElementById('effortButton')} width={composerWidth(208)} maxHeight={335} role="dialog" label="Reasoning effort" onKeyDown={e=>{if(e.key==='Escape'){e.stopPropagation();props.close();}}}>
        <div class="reasoning-title">Reasoning<span>Adjust the effort for this model.</span></div>
        <div class="reasoning-levels"><For each={props.state.efforts}>{e=><button data-effort-id={e.id} class={'reasoning-level '+(e.id===props.state.effort?'chosen':'')} onClick={()=>{props.actions.effort(e.id);props.close();}}><span class={'model-check '+(e.id===props.state.effort?'visible':'')}><ModelGlyph name="check"/></span><ModelGlyph name="bulb"/>{effortTitle(e.title)}</button>}</For></div>
        <Show when={props.state.supportsFast}><button class="reasoning-fast" role="switch" aria-checked={props.state.fast?'true':'false'} onClick={()=>props.actions.fast()}><ModelGlyph name="zap" filled={props.state.fast}/><span>Fast</span><i class={'reasoning-switch '+(props.state.fast?'on':'')}/></button></Show>
    </AnchoredPopup>;
}
