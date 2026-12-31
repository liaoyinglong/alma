// Match desktop-native composer_slash.go: group label, quiet metadata,
// colored glyph, active-row description, and a keyboard-selectable All row.
import { For, Show } from 'solid-js';
import { AnchoredPopup, composerWidth } from './anchored-popup';
import type { SlashItem } from './types';
export type SlashRow = SlashItem & {rowId?:string;section?:string};
export function SkillWand(){
 return <svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" fill="none" aria-hidden="true"><path d="m4 17 11-11 3 3-11 11zM10 11l3 3M4 4v4M2 6h4M18 2v4M16 4h4M21 14v4M19 16h4"/></svg>;
}
function RowIcon(p:{kind:string}){
 return <Show when={p.kind==='skill'} fallback={<svg viewBox="0 0 24 24" width="14" height="14" stroke="currentColor" stroke-width="1.7" fill="none" stroke-linecap="round" aria-hidden="true"><path d={p.kind==='prompt'?'M12 2v4m0 12v4M2 12h4m12 0h4M5 5l3 3m8 8 3 3M5 19l3-3m8-8 3-3':'m4 6 6 6-6 6m9 0h7'}/></svg>}><SkillWand/></Show>;
}
export const slashDomId=(id:string)=>'slash-choice-'+encodeURIComponent(id);
export function SlashPicker(p:{
 rows:SlashRow[]; selected:string; pending:boolean; anchor:()=>HTMLElement|null;
 pick:(row:SlashRow)=>void; highlight:(key:string)=>void;
}){
 return <AnchoredPopup id="slashPopup" class="popup slash-menu" anchor={p.anchor} width={composerWidth(320)} maxHeight={280} role="listbox" label="Skills, commands and prompts">
   <Show when={p.rows.length} fallback={<div class="slash-empty">{p.pending?'Loading…':'No matching skills or commands'}</div>}>
     <For each={p.rows}>{row=><Show when={row.kind!=='header'} fallback={<div class="slash-section">{row.label}</div>}>
       <button type="button" id={slashDomId(row.rowId!)} data-slash-row="" data-slash-label={row.label}
         role="option" aria-selected={p.selected===row.rowId?'true':'false'} title={row.kind==='more'?row.label:row.description}
         class={'slash-row '+(row.kind==='more'?'slash-more ':'')+(p.selected===row.rowId?'selected':'')}
         onPointerMove={()=>p.highlight(row.rowId!)} onMouseDown={e=>e.preventDefault()} onClick={()=>p.pick(row)}>
         <Show when={row.kind==='more'} fallback={<>
            <span class={'slash-glyph slash-'+row.kind}><RowIcon kind={row.kind}/></span>
            <span class="slash-content"><span class="slash-line"><span class="slash-label">{row.label}</span><Show when={row.source}><span class="slash-source">{row.source}</span></Show><Show when={row.hint}><span class="slash-hint">{'‹'+row.hint+'›'}</span></Show></span>
             <Show when={row.description}><span class="slash-description">{row.description}</span></Show></span>
         </>}><span>{row.label}</span><span class="slash-more-chevron">›</span></Show>
       </button>
     </Show>}</For>
   </Show>
 </AnchoredPopup>;
}
