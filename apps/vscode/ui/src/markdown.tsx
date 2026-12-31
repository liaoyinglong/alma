import { createEffect } from 'solid-js';
import { marked } from 'marked';

interface Token {
    type: string;
    text?: string;
    raw?: string;
    href?: string;
    tokens?: Token[];
    depth?: number;
    ordered?: boolean;
    start?: number;
    task?: boolean;
    checked?: boolean;
    items?: Token[];
    header?: Token[];
    rows?: Token[][];
}
export function localFile(s: unknown): s is string {
    return (
        typeof s === 'string' &&
        s.length < 4096 &&
        !s.startsWith('//') &&
        !s.startsWith('\\\\') &&
        !/^https?:|^file:|^data:|^javascript:|^command:|^mailto:/i.test(s) &&
        /\.[\w+-]+(?::\d+(?::\d+)?)?$/.test(s)
    );
}
function node(tag: string, text?: string) {
    const n = document.createElement(tag);
    if (text !== undefined) n.textContent = text;
    return n;
}
function link(label: string, target: string, open: (path: string) => void) {
    const b = node('button', label) as HTMLButtonElement;
    b.type = 'button';
    b.className = 'filelink';
    b.onclick = () => open(target);
    return b;
}
function inline(parent: HTMLElement, tokens: Token[] | undefined, fallback: string, open: (path: string) => void) {
    if (!tokens) {
        parent.append(document.createTextNode(fallback));
        return;
    }
    for (const t of tokens) {
        if (t.type === 'link') {
            const href = t.href || '';
            parent.append(localFile(href) || /^https?:\/\//i.test(href) ? link(t.text || href, href, open) : node('span', (t.text || href) + (t.text === href ? '' : ' (' + href + ')')));
        } else if (t.type === 'image') parent.append(node('span', '[Image: ' + (t.text || '') + ']'));
        else if (t.type === 'codespan') {
            const c = node('code', t.text);
            if (localFile(t.text)) c.replaceChildren(link(t.text, t.text, open));
            parent.append(c);
        } else if (t.type === 'br') parent.append(node('br'));
        else if (['strong', 'em', 'del'].includes(t.type)) {
            const c = node(t.type);
            inline(c, t.tokens, t.text || '', open);
            parent.append(c);
        } else if (t.tokens) inline(parent, t.tokens, t.text || '', open);
        else {
            const pieces = String(t.text ?? t.raw ?? '').split(/((?:[A-Za-z0-9_.@-]+[\\/])+[A-Za-z0-9_.@ -]+\.[A-Za-z0-9]+(?::\d+(?::\d+)?)?)/g);
            for (const [i, x] of pieces.entries()) parent.append(i % 2 && localFile(x) ? link(x, x, open) : document.createTextNode(x));
        }
    }
}
function blocks(parent: HTMLElement, tokens: Token[], open: (path: string) => void, copy: (text:string)=>void = ()=>{}) {
    for (const t of tokens) {
        let n: HTMLElement;
        switch (t.type) {
            case 'space':
                continue;
            case 'heading':
                n = node('h' + Math.max(1, Math.min(6, t.depth || 1)));
                inline(n, t.tokens, t.text || '', open);
                break;
            case 'paragraph':
            case 'text':
                n = node('p');
                inline(n, t.tokens, t.text || '', open);
                break;
            case 'code':
                n = node('div'); n.className='code-block';
                const b=node('button','Copy'); b.className='code-copy'; b.onclick=()=>copy(t.text||'');
                const pre=node('pre');pre.append(node('code',t.text));n.append(b,pre);
                break;
            case 'blockquote':
                n = node('blockquote');
                blocks(n, t.tokens || [], open, copy);
                break;
            case 'list':
                n = node(t.ordered ? 'ol' : 'ul');
                if (t.ordered && Number.isInteger(t.start)) (n as HTMLOListElement).start = t.start!;
                for (const item of t.items || []) {
                    const li = node('li');
                    if (item.task) li.append(document.createTextNode(item.checked ? '☑ ' : '☐ '));
                    blocks(li, item.tokens || [], open, copy);
                    n.append(li);
                }
                break;
            case 'table':
                n = node('table');
                for (const [i, row] of [t.header || [], ...(t.rows || [])].entries()) {
                    const tr = node('tr');
                    for (const cell of row) {
                        const td = node(i ? 'td' : 'th');
                        inline(td, cell.tokens, cell.text || '', open);
                        tr.append(td);
                    }
                    n.append(tr);
                }
                break;
            case 'hr':
                n = node('hr');
                break;
            default:
                n = node('p', t.raw || t.text || '');
        }
        parent.append(n);
    }
}
// No innerHTML: marked provides the token AST, not executable HTML. Keep local
// file links as explicit host actions. HTTP(S) links open via the extension host; unsupported schemes stay plain text.
export function Markdown(props: { text: string; open: (path: string) => void; copy?: (text:string)=>void }) {
    let root!: HTMLDivElement;
    createEffect(
        () => props.text,
        text => {
            root.replaceChildren();
            try {
                blocks(root, marked.lexer(text, { gfm: true }) as Token[], props.open, props.copy);
            } catch {
                root.append(node('p', text));
            }
        }
    );
    return <div ref={root} class="markdown" />;
}
