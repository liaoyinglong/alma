import { createSignal, createMemo, createEffect, For, Show, Switch, Match, type Accessor } from 'solid-js';
import { render } from '@solidjs/web';
import { Markdown, localFile } from './markdown';
import {
    initialView,
    type Actions,
    type Attachment,
    type Approval,
    type QuestionRequest,
    type Answer,
    type Part,
    type Row,
    type ViewState,
    type Option,
} from './types';

type Entry = { id: string; row: Accessor<Row>; update: (row: Row) => void; key: string };
function Select(props: {
    id: string;
    label: string;
    placeholder: string;
    value: string;
    options: Option[];
    disabled?: boolean;
    onChange: (value: string) => void;
}) {
    return (
        <select id={props.id} aria-label={props.label} disabled={props.disabled} onChange={e => props.onChange(e.currentTarget.value)}>
            <option value="" selected={!props.value}>
                {props.placeholder}
            </option>
            <For each={props.options}>
                {o => (
                    <option value={o.id} selected={o.id === props.value}>
                        {o.title}
                    </option>
                )}
            </For>
        </select>
    );
}
function ProjectPicker(props: { state: ViewState; actions: Actions }) {
    return (
        <header>
            <div class="bar topbar">
                <span class="connection">
                    <i class={{ online: props.state.connected }} />
                    {props.state.connected ? 'Connected' : 'Reconnecting…'}
                </span>
                <button id="refresh" title="Refresh Alma" onClick={() => props.actions.refresh()}>
                    ↻
                </button>
            </div>
            <Select
                id="projects"
                label="Alma project"
                placeholder="Choose project"
                value={props.state.project}
                options={props.state.projects}
                onChange={props.actions.project}
            />
            <div class="bar">
                <Select
                    id="threads"
                    label="Alma conversations"
                    placeholder="Select existing chat"
                    value={props.state.active}
                    options={props.state.threads}
                    onChange={props.actions.open}
                />
                <button id="new" title="New chat" disabled={!props.state.project} onClick={() => props.actions.newThread()}>
                    +
                </button>
                <button id="addProject" title="Add VS Code workspace" disabled={props.state.remote} onClick={() => props.actions.addProject()}>
                    Folder+
                </button>
            </div>
        </header>
    );
}
function JsonBlock(props: { data: unknown }) {
    return <pre>{typeof props.data === 'string' ? props.data.slice(0, 100000) : JSON.stringify(props.data, null, 2)?.slice(0, 100000)}</pre>;
}
function AttachmentPart(props: { part: Part; actions: Actions }) {
    const [src, setSrc] = createSignal<string | null>(null);
    createEffect(
        () => [props.part.url, props.part.mediaType] as const,
        ([url, mediaType]) => {
            let current = true;
            setSrc(null);
            if (url && mediaType?.startsWith('image/'))
                props.actions
                    .imageURL(url)
                    .then(v => {
                        if (current) setSrc(v);
                    })
                    .catch(() => {});
            return () => {
                current = false;
            };
        }
    );
    return (
        <span class="attachment">
            <Show when={src()}>
                <img src={src() || ''} alt={props.part.filename || 'Image'} />
            </Show>
            <span>{props.part.filename || 'Attachment'}</span>
        </span>
    );
}
function ToolPart(props: { part: Part; actions: Actions }) {
    const file = () => props.part.input?.file_path || props.part.input?.filePath;
    return (
        <details class="tool-row">
            <summary>
                <span class="tool-icon">◇</span>
                {props.part.toolName || props.part.type.slice(5)}
                <small>{props.part.state || 'tool'}</small>
            </summary>
            <Show when={props.part.input !== undefined}>
                <JsonBlock data={props.part.input} />
            </Show>
            <Show when={props.part.output !== undefined}>
                <JsonBlock data={props.part.output} />
            </Show>
            <Show when={props.part.errorText}>
                <p>{props.part.errorText}</p>
            </Show>
            <Show when={props.part.stream}>
                <pre>
                    {props.part.stream?.stdout || ''}
                    {'\n'}
                    {props.part.stream?.stderr || ''}
                </pre>
            </Show>
            <Show when={localFile(file())}>
                <div class="bar">
                    <button onClick={() => props.actions.file(String(file()))}>Open file</button>
                    <button onClick={() => props.actions.file(String(file()), 'diff')}>Git HEAD diff</button>
                </div>
            </Show>
        </details>
    );
}
function MessagePart(props: { part: Part; actions: Actions }) {
    const open = (file: string) => props.actions.file(file);
    return (
        <Switch>
            <Match when={props.part.type === 'text'}>
                <Markdown text={props.part.text || ''} open={open} />
            </Match>
            <Match when={props.part.type === 'reasoning'}>
                <details class="thinking">
                    <summary>Thinking{props.part.state === 'streaming' ? '…' : ''}</summary>
                    <Markdown text={props.part.text || ''} open={open} />
                </details>
            </Match>
            <Match when={props.part.type === 'file'}>
                <AttachmentPart part={props.part} actions={props.actions} />
            </Match>
            <Match when={props.part.type === 'dynamic-tool' || props.part.type.startsWith('tool-')}>
                <ToolPart part={props.part} actions={props.actions} />
            </Match>
            <Match when={props.part.type === 'source-url' || props.part.type === 'source-document'}>
                <small>{props.part.title || props.part.url || props.part.sourceId}</small>
            </Match>
            <Match when={props.part.type.startsWith('data-')}>
                <details>
                    <summary>{props.part.type.slice(5)}</summary>
                    <JsonBlock data={props.part.data} />
                </details>
            </Match>
        </Switch>
    );
}
function ChatRow(props: { entry: Entry; last: boolean; generating: boolean; actions: Actions }) {
    const row = props.entry.row;
    const indexes = createMemo(() => Array.from({ length: row().message.parts.length }, (_, i) => i));
    return (
        <article class={'message ' + (row().message.role === 'user' ? 'user' : 'assistant')}>
            <div class="label">{row().message.role === 'user' ? 'You' : 'Alma'}</div>
            <div class="content">
                <For each={indexes()}>{i => <MessagePart part={row().message.parts[i]} actions={props.actions} />}</For>
            </div>
            <Show when={props.last && !props.generating && row().message.role === 'assistant'}>
                <button class="message-action" onClick={() => props.actions.retry(row().id)}>
                    ↻ Retry
                </button>
            </Show>
        </article>
    );
}
function ChatTimeline(props: { state: ViewState; rows: Entry[]; actions: Actions }) {
    const [away, setAway] = createSignal(false);
    let scroll!: HTMLElement;
    const measure = () => setAway(scroll.scrollHeight - scroll.scrollTop - scroll.clientHeight > 70);
    createEffect(
        () => [props.rows.length, props.state.generating, props.state.changesOpen],
        () => {
            const frame = requestAnimationFrame(measure);
            return () => cancelAnimationFrame(frame);
        }
    );
    return (
        <div class="timeline-shell">
            <main id="scroll" ref={scroll} onScroll={measure}>
                <button id="older" hidden={!props.state.older} onClick={() => props.actions.older()}>
                    Load earlier messages
                </button>
                <div id="messages">
                    <Show
                        when={props.rows.length > 0}
                        fallback={<div class="empty">{props.state.active ? 'No messages yet.' : 'Select an existing Alma conversation.'}</div>}
                    >
                        <For each={props.rows}>
                            {entry => <ChatRow entry={entry} last={props.rows.at(-1) === entry} generating={props.state.generating} actions={props.actions} />}
                        </For>
                    </Show>
                </div>
                <div id="changes" hidden={!props.state.changesOpen}>
                    <strong>Recorded tool changes</strong>
                    <Show when={props.state.changes.length > 0} fallback={<p>No recorded changes</p>}>
                        <For each={props.state.changes}>
                            {c => (
                                <button onClick={() => props.actions.file(JSON.stringify(c), 'toolDiff')}>
                                    {c.excerpt ? 'Edit excerpt · ' : 'Write · '}
                                    {c.path}
                                </button>
                            )}
                        </For>
                    </Show>
                </div>
            </main>
            <button
                id="jumpLatest"
                class="jump-latest"
                hidden={!away()}
                onClick={() => {
                    scroll.scrollTop = scroll.scrollHeight;
                    measure();
                }}
            >
                ↓ Latest
            </button>
        </div>
    );
}
function ApprovalCard(props: { request: Approval; actions: Actions }) {
    return (
        <div class="card">
            <strong>{props.request.title || 'Tool approval needed'}</strong>
            <p>{props.request.message}</p>
            <div class="bar approval-buttons">
                <button onClick={() => props.actions.approve(props.request.requestId, 'allow_once')}>Allow once</button>
                <button onClick={() => props.actions.approve(props.request.requestId, 'allow_always')}>Allow always</button>
                <button onClick={() => props.actions.approve(props.request.requestId, 'deny')}>Deny</button>
            </div>
        </div>
    );
}
function QuestionCard(props: { request: QuestionRequest; actions: Actions }) {
    let root!: HTMLDivElement;
    function submit() {
        const answers: Answer[] = props.request.questions.map((q, i) => ({
            selected: Array.from(root.querySelectorAll<HTMLInputElement>('input[data-question="' + i + '"]:checked')).map(x => x.value),
            custom: q.allowCustomAnswer === false ? undefined : root.querySelector<HTMLInputElement>('input[data-custom="' + i + '"]')?.value,
        }));
        props.actions.answer(props.request.requestId, 'accept', answers);
    }
    return (
        <div ref={root} class="card">
            <For each={props.request.questions}>
                {(q, index) => (
                    <section>
                        <strong>{q.question || q.header}</strong>
                        <div class="options">
                            <For each={q.options || []}>
                                {opt => (
                                    <label>
                                        <input
                                            type={q.multiSelect ? 'checkbox' : 'radio'}
                                            name={props.request.requestId + '-' + index()}
                                            value={opt.label}
                                            data-question={index()}
                                        />
                                        {opt.label}
                                        <Show when={opt.description}>
                                            <small>{opt.description}</small>
                                        </Show>
                                    </label>
                                )}
                            </For>
                            <Show when={q.allowCustomAnswer !== false}>
                                <input type={q.isSecret ? 'password' : 'text'} placeholder="Other answer" data-custom={index()} />
                            </Show>
                        </div>
                    </section>
                )}
            </For>
            <button onClick={submit}>Submit</button>
            <button onClick={() => props.actions.answer(props.request.requestId, 'decline')}>Decline</button>
        </div>
    );
}
function Handoffs(props: { state: ViewState; actions: Actions }) {
    return (
        <section id="handoffs">
            <For each={props.state.approvals}>{request => <ApprovalCard request={request} actions={props.actions} />}</For>
            <For each={props.state.questions}>{request => <QuestionCard request={request} actions={props.actions} />}</For>
        </section>
    );
}
function AttachmentChip(props: { file: Attachment; actions: Actions }) {
    return (
        <div class="chip">
            <Show when={props.file.preview}>
                <img src={props.file.preview || ''} alt={props.file.name} />
            </Show>
            <span>
                {props.file.name}
                {props.file.uploading ? ' …' : ''}
            </span>
            <button title="Remove attachment" onClick={() => props.actions.removeAttachment(props.file)}>
                ×
            </button>
        </div>
    );
}
function Composer(props: { state: ViewState; actions: Actions }) {
    let input!: HTMLTextAreaElement;
    let composing = false;
    // Only programmatic updates assign the DOM value; native IME input stays in
    // the real textarea during composition and never causes an entire remount.
    createEffect(
        () => props.state.draft,
        value => {
            if (input.value !== value) input.value = value;
        }
    );
    function paste(e: ClipboardEvent) {
        const files = Array.from(e.clipboardData?.files || []);
        if (!files.length) return;
        e.preventDefault();
        const plain = e.clipboardData?.getData('text/plain');
        if (plain) props.actions.edit(input.value + (input.value ? '\n\n' : '') + plain);
        for (const f of files) props.actions.upload(f);
    }
    return (
        <footer>
            <div class="composer">
                <div id="attachments">
                    <For each={props.state.attachments}>{f => <AttachmentChip file={f} actions={props.actions} />}</For>
                </div>
                <textarea
                    id="draft"
                    ref={input}
                    aria-label="Message Alma"
                    rows="3"
                    disabled={!props.state.active}
                    placeholder="Ask Alma…  Drop or paste attachments"
                    onInput={e => props.actions.edit(e.currentTarget.value)}
                    onCompositionStart={() => {
                        composing = true;
                    }}
                    onCompositionEnd={() => {
                        composing = false;
                    }}
                    onPaste={paste}
                    onKeyDown={e => {
                        if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && !composing && !props.state.sendDisabled) {
                            e.preventDefault();
                            props.actions.send();
                        }
                    }}
                />
                <div class="bar controls">
                    <label class="attach" title="Attach files">
                        ＋
                        <input
                            id="files"
                            type="file"
                            multiple
                            aria-label="Attach files"
                            onChange={e => {
                                for (const f of Array.from(e.currentTarget.files || [])) props.actions.upload(f);
                                e.currentTarget.value = '';
                            }}
                        />
                    </label>
                    <Select
                        id="model"
                        label="Model"
                        placeholder="Current model"
                        value={props.state.model}
                        options={props.state.models}
                        onChange={props.actions.model}
                    />
                    <Select
                        id="effort"
                        label="Reasoning"
                        placeholder="Default"
                        value={props.state.effort}
                        options={props.state.efforts}
                        disabled={props.state.effortDisabled}
                        onChange={props.actions.effort}
                    />
                    <button id="changeButton" title="Recorded tool changes" disabled={!props.state.active} onClick={() => props.actions.changes()}>
                        Diff
                    </button>
                </div>
                <div class="bar send-row">
                    <small id="activity">{props.state.activity}</small>
                    <button id="restoreDraft" hidden={!props.state.recover} onClick={() => props.actions.recover()}>
                        Restore draft
                    </button>
                    <button id="stop" hidden={!props.state.generating} onClick={() => props.actions.stop()}>
                        Stop
                    </button>
                    <button id="send" class="primary" disabled={props.state.sendDisabled} onClick={() => props.actions.send()}>
                        {props.state.generating ? 'Steer' : 'Send'}
                    </button>
                </div>
            </div>
        </footer>
    );
}
export function mountView(actions: Actions) {
    const [state, setState] = createSignal(initialView);
    const [rows, setRows] = createSignal<Entry[]>([]);
    const pool = new Map<string, Entry>();
    function update(patch: Partial<ViewState>) {
        setState(s => ({ ...s, ...patch }));
    }
    function timeline(next: Row[]) {
        const sc = document.getElementById('scroll');
        const follow = sc && sc.scrollHeight - sc.scrollTop - sc.clientHeight < 70;
        const keep = new Set<string>();
        const entries = next.map(row => {
            keep.add(row.id);
            const key = JSON.stringify(row.message);
            let e = pool.get(row.id);
            if (!e) {
                const [read, write] = createSignal<Row>(structuredClone(row));
                e = { id: row.id, row: read, update: write, key };
                pool.set(row.id, e);
            } else if (e.key !== key) {
                e.key = key;
                e.update(structuredClone(row));
            }
            return e;
        });
        for (const id of pool.keys()) if (!keep.has(id)) pool.delete(id);
        setRows(entries);
        if (follow)
            requestAnimationFrame(() => {
                if (sc) sc.scrollTop = sc.scrollHeight;
            });
    }
    const root = document.getElementById('app')!;
    render(
        () => (
            <>
                <ProjectPicker state={state()} actions={actions} />
                <div id="notice" role="status" hidden={!state().notice}>
                    {state().notice}
                </div>
                <ChatTimeline state={state()} rows={rows()} actions={actions} />
                <button id="quote" hidden={!state().quotation} onMouseDown={e => e.preventDefault()} onClick={() => actions.quote()}>
                    Quote selection
                </button>
                <Handoffs state={state()} actions={actions} />
                <Composer state={state()} actions={actions} />
            </>
        ),
        root
    );
    return { update, timeline };
}
