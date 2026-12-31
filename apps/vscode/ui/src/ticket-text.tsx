import type { Actions } from './types';
// Tool output is untrusted plain text, never interpreted as Markdown or a command.
export function ToolTickets(props: {text: string; actions: Actions}) {
    const pieces=()=>props.text.split(/(https?:\/\/[^\s"'<>]+\/browse\/[A-Z][A-Z0-9_]+-[1-9]\d*|\b[A-Z][A-Z0-9_]+-[1-9]\d*\b)/g);
    return <>{pieces().map((s,i)=>i%2 && (s.startsWith('http') || document.body.dataset.jira==='true')
        ? <button type="button" class="filelink" onClick={e=>{e.preventDefault();e.stopPropagation();props.actions.file(s.startsWith('http')?s:'jira:'+s)}}>{s}</button> : s)}</>;
}
