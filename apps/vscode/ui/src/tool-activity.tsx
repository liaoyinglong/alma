import { createSignal, Show } from 'solid-js';
import type { Part, Actions } from './types';
import { ToolTickets } from './ticket-text';
import { localFile } from './markdown';

const paths = {
    terminal: 'M3 4l4 4-4 4 M8 12h5',
    read: 'M3 2.5h7l3 3v8H3z M9 2.5V6h4 M5.5 8.5h5 M5.5 11h4',
    edit: 'M3 12l.7-3 7.5-7.5 2.4 2.4-7.5 7.5z M8 14h6',
    search: 'M10.5 6.5a4 4 0 1 1-8 0 4 4 0 0 1 8 0 M9.5 9.5l4 4',
    mcp: 'M5 2v3 M10 2v3 M3.5 5h8v2a4 4 0 0 1-8 0z M7.5 11v3h4',
    tool: 'M9 2.5a4 4 0 0 0-4.5 5L2 11.8a1.5 1.5 0 0 0 2.2 2L8.4 10A4 4 0 0 0 13 5.4l-2.4 2.2-2.4-2.3z',
    chevron:'M6 3l5 5-5 5',
};
function Icon(p:{name:keyof typeof paths}) {
    return <svg aria-hidden="true" viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d={paths[p.name]}/></svg>;
}
const stringValue=(v:unknown)=>typeof v==='string'?v:'';
const format=(v:unknown)=>typeof v==='string'?v:JSON.stringify(v,null,2)??'';
function name(p:Part) {return p.toolName || (p.type.startsWith('tool-') ? p.type.slice(5) : 'Tool');}
function presentation(p:Part) {
    const n=name(p).toLowerCase(), input=p.input||{}, cmd=stringValue(input.command||input.cmd), path=stringValue(input.file_path||input.filePath||input.path);
    const icon:keyof typeof paths=/^mcp[_.:-]/.test(n)?'mcp':cmd||/^(bash|shell|exec_command|terminal)$/.test(n)?'terminal':/^(edit|write|apply_patch|multiedit)$/.test(n)?'edit':/^(read|read_file|cat)$/.test(n)?'read':/^(grep|glob|search|find)/.test(n)?'search':'tool';
    return {icon,path,cmd,preview:cmd||path||stringValue(input.pattern||input.query||input.description||input.title)};
}
function elapsed(p:Part) {
    const ms=p.durationMs;
    return typeof ms==='number' && Number.isFinite(ms) && ms>=0 ? (ms<1000?ms+' ms':(ms/1000).toFixed(1)+' s') : '';
}
function phase(p:Part) {
    if(p.errorText||p.state==='output-error')return 'Failed';
    if(p.state==='output-denied')return 'Denied';
    if(p.state==='approval-requested')return 'Awaiting approval';
    if(p.state==='output-available')return 'Completed';
    if(p.state==='input-streaming')return 'Preparing';
    if(p.state==='input-available'||p.state==='running')return 'Running';
    return p.state||'';
}
export function ToolGroupLabel(p:{parts:Part[]}) {
    const counts=()=>p.parts.reduce((m,x)=>{const k=phase(x);m[k]=(m[k]||0)+1;return m;},{} as Record<string,number>);
    const note=()=>Object.entries(counts()).filter(([k])=>['Failed','Denied','Running','Preparing','Awaiting approval'].includes(k)).map(([k,n])=>n+' '+k.toLowerCase()).join(' · ');
    return <summary class="activity-group-head"><span class="disclosure"><Icon name="chevron"/></span><strong>Tool activity</strong><span class="activity-count">{p.parts.length}</span><small>{note()}</small></summary>;
}
function Field(p:{label:string;value:unknown;actions:Actions}) {
    const [all,setAll]=createSignal(false), value=()=>format(p.value);
    return <section class="activity-field"><div class="activity-field-label"><span>{p.label}</span><button type="button" aria-label={'Copy '+p.label} onClick={()=>p.actions.copy(value())}>Copy</button></div><pre tabindex="0"><ToolTickets text={all()?value():value().slice(0,2400)} actions={p.actions}/></pre><Show when={value().length>2400}><button type="button" onClick={()=>setAll(!all())}>{all()?'Show less':'Show full '+p.label.toLowerCase()}</button></Show></section>;
}
export function ToolPart(p:{part:Part;actions:Actions}) {
    const [open,setOpen]=createSignal(false), info=()=>presentation(p.part);
    const remainder=()=>Object.fromEntries(Object.entries(p.part.input||{}).filter(([k])=>!(info().cmd&&['cmd','command'].includes(k))));
    const err=()=>p.part.errorText||p.part.stream?.stderr;
    return <details class="activity-row" onToggle={e=>setOpen(e.currentTarget.open)}>
        <summary title={[name(p.part),info().preview,phase(p.part)].filter(Boolean).join(' · ')}>
            <span class="activity-kind"><Icon name={info().icon}/></span><span class="activity-title"><ToolTickets text={name(p.part)} actions={p.actions}/></span>
            <Show when={info().preview}><code><ToolTickets text={info().preview} actions={p.actions}/></code></Show>
            <small data-state={phase(p.part)}>{phase(p.part)}</small><span class="disclosure"><Icon name="chevron"/></span>
        </summary>
        <Show when={open()}><div class="activity-detail">
            <Show when={info().cmd}><Field label="Command" value={info().cmd} actions={p.actions}/></Show>
            <Show when={Object.keys(remainder()).length>0}><Field label="Arguments" value={remainder()} actions={p.actions}/></Show>
            <Show when={p.part.output!==undefined}><Field label="Result" value={p.part.output} actions={p.actions}/></Show>
            <Show when={p.part.stream?.stdout && p.part.stream.stdout!==p.part.output}><Field label="Standard output" value={p.part.stream?.stdout} actions={p.actions}/></Show>
            <Show when={err() && err()!==p.part.output}><Field label="Diagnostic" value={err()} actions={p.actions}/></Show>
            <Show when={p.part.errorText && p.part.stream?.stderr && p.part.stream.stderr!==err()}><Field label="Standard error" value={p.part.stream?.stderr} actions={p.actions}/></Show>
            <div class="activity-actions"><Show when={elapsed(p.part)}><small>Duration: {elapsed(p.part)}</small></Show><Show when={localFile(info().path)}><button type="button" onClick={()=>p.actions.file(info().path)}>Open file</button><Show when={info().icon==='edit'}><button type="button" onClick={()=>p.actions.file(info().path,'diff')}>Compare with HEAD</button></Show></Show><button type="button" onClick={()=>p.actions.copy(format(p.part))}>Copy raw call</button></div>
        </div></Show>
    </details>;
}
