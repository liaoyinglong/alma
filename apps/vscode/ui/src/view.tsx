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
// Small consistent line icons, no icon font or external asset.
function Icon(props: { name: 'history' | 'copy' | 'plus' | 'more' | 'chevron' | 'review' | 'send' | 'stop' | 'attach' }) {
    const d = () =>
        ({
            history: 'M3 12a9 9 0 1 0 3-6.7M3 3v6h6M12 7v5l3 2',
            copy: 'M8 8h12v12H8zM4 16V4h12',
            plus: 'M12 5v14M5 12h14',
            more: 'M5 12h.1M12 12h.1M19 12h.1',
            chevron: 'm7 10 5 5 5-5',
            review: 'M4 5h16v11H9l-5 4zM8 9h8M8 12h5',
            send: 'M12 20V4M5 11l7-7 7 7',
            stop: 'M7 7h10v10H7z',
            attach: 'M7 12v5a5 5 0 0 0 10 0V7a3 3 0 0 0-6 0v9a1 1 0 0 0 2 0V8',
        })[props.name];
    return (
        <svg
            aria-hidden="true"
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.55"
            stroke-linecap="round"
            stroke-linejoin="round"
        >
            <path d={d()} />
        </svg>
    );
}
function ChatHeader(props: { state: ViewState; actions: Actions }) {
    const [panel, setPanel] = createSignal<'history' | 'more' | null>(null),
        [query, setQuery] = createSignal('');
    const toggle = (p: 'history' | 'more') => setPanel(panel() === p ? null : p);
    createEffect(
        () => panel(),
        p => {
            if (!p) return;
            const closeOutside = (e: PointerEvent) => {
                if (e.target instanceof Node && !document.querySelector('.toolbar')?.contains(e.target)) setPanel(null);
            };
            document.addEventListener('pointerdown', closeOutside);
            return () => document.removeEventListener('pointerdown', closeOutside);
        }
    );
    const items = () => props.state.threads.filter(t => t.title.toLowerCase().includes(query().toLowerCase()));
    const close = () => setPanel(null);
    return (
        <header class="toolbar">
            <div class="bar toolbar-row">
                <span class={['connection-dot', { online: props.state.connected }]} title={props.state.connected ? 'Alma connected' : 'Reconnecting to Alma'} />
                <div class="header-title" title={props.state.workspaceName + ' · ' + (props.state.activeTitle || 'Alma')}>
                    <span class="thread-title">{props.state.activeTitle || 'Alma'}</span>
                    <Show when={props.state.workspaceName}><span class="workspace-tag">{props.state.workspaceName}</span></Show>
                </div>
                <button
                    id="copySession"
                    class="icon-btn"
                    title="Copy session ID"
                    aria-label="Copy session ID"
                    disabled={!props.state.active}
                    onClick={() => props.actions.copySession()}
                >
                    <Icon name="copy" />
                </button>
                <button
                    id="historyButton"
                    class="icon-btn"
                    title="Session history"
                    aria-label="Session history"
                    aria-expanded={panel() === 'history' ? 'true' : 'false'}
                    onClick={() => toggle('history')}
                >
                    <Icon name="history" />
                </button>
                <button
                    id="new"
                    class="icon-btn"
                    title="New chat"
                    aria-label="New chat"
                    disabled={!props.state.workspaceReady || !props.state.connected}
                    onClick={() => {
                        close();
                        props.actions.newThread();
                    }}
                >
                    <Icon name="plus" />
                </button>
                <button
                    id="moreButton"
                    class="icon-btn"
                    title="More actions"
                    aria-label="More actions"
                    aria-expanded={panel() === 'more' ? 'true' : 'false'}
                    onClick={() => toggle('more')}
                >
                    <Icon name="more" />
                </button>
            </div>
            <Show when={panel() === 'history'}>
                <div
                    id="historyPopup"
                    class="popup history-popup"
                    onKeyDown={e => {
                        if (e.key === 'Escape') close();
                    }}
                >
                    <div class="popup-title">{props.state.workspaceName || 'Current workspace'} · History</div>
                    <input
                        class="search"
                        aria-label="Search conversations"
                        placeholder="Search conversations…"
                        value={query()}
                        onInput={e => setQuery(e.currentTarget.value)}
                    />
                    <div class="popup-list">
                        <For each={items()} fallback={<div class="muted">No matching conversations</div>}>
                            {t => (
                                <div class="history-row">
                                    <button data-thread-id={t.id} class={'popup-item history-open ' + (props.state.active === t.id ? 'chosen' : '')} onClick={() => {props.actions.open(t.id);close();}}>
                                        {t.title}
                                    </button>
                                    <button class="history-action" title="Rename conversation" aria-label={'Rename '+t.title} onClick={()=>props.actions.rename(t.id)}>✎</button>
                                    <button class="history-action" title="Delete conversation" aria-label={'Delete '+t.title} onClick={()=>props.actions.deleteThread(t.id)}>×</button>
                                </div>
                            )}
                        </For>
                    </div>
                </div>
            </Show>
            <Show when={panel() === 'more'}>
                <div
                    class="popup more-popup"
                    onKeyDown={e => {
                        if (e.key === 'Escape') close();
                    }}
                >
                    <button
                        id="changeButton"
                        class="popup-item"
                        disabled={!props.state.active}
                        onClick={() => {
                            close();
                            props.actions.changes();
                        }}
                    >
                        Recorded changes
                    </button>
                    <button
                        id="refresh"
                        class="popup-item"
                        onClick={() => {
                            close();
                            props.actions.refresh();
                        }}
                    >
                        Refresh connection
                    </button>
                    <button
                        id="nativeComments"
                        class="popup-item"
                        onClick={() => {
                            close();
                            props.actions.openComments();
                        }}
                    >
                        Open native Comments
                    </button>
                </div>
            </Show>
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
            <button class="message-action" onClick={()=>props.actions.copy(JSON.stringify(props.part,null,2))}>Copy details</button>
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
                <Markdown text={props.part.text || ''} open={open} copy={props.actions.copy} />
            </Match>
            <Match when={props.part.type === 'reasoning'}>
                <details class="thinking">
                    <summary>Thinking{props.part.state === 'streaming' ? '…' : ''}</summary>
                    <Markdown text={props.part.text || ''} open={open} copy={props.actions.copy} />
                </details>
            </Match>
            <Match when={props.part.type === 'file'}>
                <AttachmentPart part={props.part} actions={props.actions} />
            </Match>
            <Match when={props.part.type === 'dynamic-tool' || props.part.type.startsWith('tool-')}>
                <ToolPart part={props.part} actions={props.actions} />
            </Match>
            <Match when={props.part.type === 'source-url' || props.part.type === 'source-document'}>
                <Show when={props.part.url && /^https?:\/\//i.test(props.part.url)} fallback={<small>{props.part.title || props.part.url || props.part.sourceId}</small>}><button class="filelink" onClick={()=>props.actions.file(props.part.url!)}>{props.part.title || props.part.url}</button></Show>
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
    const isTool=(i:number)=>{const p=row().message.parts[i];return !!p&&(p.type==='dynamic-tool'||p.type.startsWith('tool-'));};
    const groups=createMemo(()=>row().message.parts.map((_,i)=>i).filter(i=>!isTool(i)||i===0||!isTool(i-1)));
    const groupItems=(start:number)=>{const indexes=[start];for(let i=start+1;i<row().message.parts.length&&isTool(i);i++)indexes.push(i);return indexes;};
    return (
        <article class={'message ' + (row().message.role === 'user' ? 'user' : 'assistant')}>
            <div class="label">{row().message.role === 'user' ? 'You' : 'Alma'}</div>
            <div class="content">
                <For each={groups()}>{i=><Show when={isTool(i)} fallback={<MessagePart part={row().message.parts[i]} actions={props.actions}/>}><details class="tools-group" open={props.generating&&props.last}>
                    <summary>Used {groupItems(i).length} {groupItems(i).length===1?'tool':'tools'} <span class="tool-count">{props.generating&&props.last?'Working…':''}</span></summary>
                    <For each={groupItems(i)}>{j=><MessagePart part={row().message.parts[j]} actions={props.actions}/>}</For>
                </details></Show>}</For>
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
        () => [props.rows.length, props.state.generating, props.state.changesOpen, props.state.approvals.length, props.state.questions.length],
        () => {
            const frame = requestAnimationFrame(() => {
                if (props.state.approvals.length || props.state.questions.length) scroll.scrollTop = scroll.scrollHeight;
                measure();
            });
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
                        fallback={<div class="empty chat-empty">
                            <strong>{props.state.active ? 'What can I help with?' : props.state.workspaceReady ? 'Start a conversation' : 'Open a VS Code folder'}</strong>
                            <p>{props.state.active ? 'Ask about your code, attach a file, or use @ to reference the workspace.' : props.state.remote ? 'A local Alma server cannot use remote workspace paths.' : props.state.workspaceReady ? 'Chats and history are tied to the current project.' : 'Open a local project to use its Alma history.'}</p>
                            <Show when={!props.state.active && props.state.workspaceReady && props.state.connected}><button class="primary empty-new" onClick={() => props.actions.newThread()}>New chat</button></Show>
                        </div>}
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
                <Handoffs state={props.state} actions={props.actions} />
            </main>
            <button id="quote" hidden={!props.state.quotation} onMouseDown={e => e.preventDefault()} onClick={() => props.actions.quote()}>
                Quote selection
            </button>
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
    const [showReason,setShowReason]=createSignal(false),[reason,setReason]=createSignal('');
    return (
        <div class={'card approval-card '+(props.request.type==='danger'?'danger':'')}>
            <strong>{props.request.title || 'Tool approval needed'}</strong>
            <p>{props.request.message}</p>
            <div class="bar approval-buttons">
                <button onClick={() => props.actions.approve(props.request.requestId, 'allow_once')}>{props.request.confirmLabel || 'Allow once'}</button>
                <button onClick={() => props.actions.approve(props.request.requestId, 'allow_always')}>Allow in this chat</button>
                <button onClick={() => props.actions.approve(props.request.requestId, 'deny')}>{props.request.cancelLabel || 'Deny'}</button>
                <button onClick={()=>setShowReason(!showReason())}>Deny with reason</button>
            </div>
            <Show when={showReason()}><input aria-label="Denial reason" value={reason()} onInput={e=>setReason(e.currentTarget.value)}/><button disabled={!reason().trim()} onClick={()=>props.actions.approve(props.request.requestId,'deny_with_reason',reason().trim())}>Send denial</button></Show>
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
function ReviewChip(props: { state: ViewState; actions: Actions }) {
    return (
        <Show when={props.state.reviewCount > 0}>
            <div
                class={['review-chip', { selected: props.state.selectedReviews.length > 0 }]}
                title={props.state.selectedReviews.map(r => r.label).join(', ') || 'Choose native review comments'}
            >
                <button
                    id="reviewChip"
                    class="review-pick"
                    aria-label={props.state.selectedReviews.length + ' selected of ' + props.state.reviewCount + ' pending reviews'}
                    onClick={() => props.actions.reviewPick()}
                >
                    <Icon name="review" />
                    <span>
                        {props.state.selectedReviews.length
                            ? props.state.selectedReviews.length + ' review' + (props.state.selectedReviews.length === 1 ? '' : 's')
                            : props.state.reviewCount + ' review' + (props.state.reviewCount === 1 ? '' : 's')}
                    </span>
                </button>
                <Show when={props.state.selectedReviews.length > 0}>
                    <button
                        id="reviewClear"
                        class="clear-review"
                        title="Remove reviews from draft"
                        aria-label="Remove reviews from draft"
                        onClick={() => props.actions.reviewClear()}
                    >
                        ×
                    </button>
                </Show>
            </div>
        </Show>
    );
}
function AttachmentTray(props: { state: ViewState; actions: Actions }) {
    const [overflow, setOverflow] = createSignal(false),
        [previewId, setPreviewId] = createSignal('');
    const files = () => props.state.attachments,
        visible = () => files().slice(0, 2),
        hidden = () => Math.max(0, files().length - 2);
    const preview = () => files().find(f => f.id === previewId());
    let previousFocus: HTMLElement | null = null,
        previewClose!: HTMLButtonElement,
        overflowButton!: HTMLButtonElement;
    function showPreview(file: Attachment) {
        previousFocus = document.activeElement as HTMLElement;
        setPreviewId(file.id);
        requestAnimationFrame(() => previewClose?.focus());
    }
    function closePreview() {
        setPreviewId('');
        queueMicrotask(() => (previousFocus?.isConnected ? previousFocus.focus() : overflowButton?.focus()));
    }
    function closeOverflow() {
        setOverflow(false);
        queueMicrotask(() => overflowButton?.isConnected && overflowButton.focus());
    }
    createEffect(
        () => [hidden(), preview()?.id] as const,
        ([n, id]) => {
            if (n === 0) setOverflow(false);
            if (previewId() && !id) setPreviewId('');
        }
    );
    createEffect(
        () => overflow(),
        open => {
            if (!open) return;
            const onPointer = (e: PointerEvent) => {
                if (
                    e.target instanceof Node &&
                    !document.querySelector('#attachmentPopup')?.contains(e.target) &&
                    !overflowButton?.contains(e.target) &&
                    !document.querySelector('#attachmentPreview')?.contains(e.target)
                )
                    setOverflow(false);
            };
            document.addEventListener('pointerdown', onPointer);
            const frame = requestAnimationFrame(() => document.querySelector<HTMLElement>('.attachment-list-open')?.focus());
            return () => {
                document.removeEventListener('pointerdown', onPointer);
                cancelAnimationFrame(frame);
            };
        }
    );
    function thumb(file: Attachment, large = false) {
        return (
            <Show when={file.preview} fallback={<span class="file-placeholder">⌑</span>}>
                <img class={large ? 'preview-img' : 'attachment-thumb'} src={file.preview || ''} alt={file.name} />
            </Show>
        );
    }
    return (
        <>
            <div id="attachments" class="draft-chips" hidden={!files().length && !props.state.reviewCount}>
                <ReviewChip state={props.state} actions={props.actions} />
                <For each={visible()}>
                    {file => (
                        <div class="attachment-tile" data-attachment-id={file.id} title={file.name}>
                            <button class="attachment-open" aria-label={'Preview ' + file.name} onClick={() => showPreview(file)}>
                                {thumb(file)}
                                <Show when={file.uploading}>
                                    <span class="uploading-dot" title="Uploading">
                                        …
                                    </span>
                                </Show>
                            </button>
                            <button
                                class="attachment-remove"
                                aria-label={'Remove ' + file.name}
                                title={'Remove ' + file.name}
                                onClick={() => props.actions.removeAttachment(file)}
                            >
                                ×
                            </button>
                        </div>
                    )}
                </For>
                <Show when={hidden() > 0}>
                    <button
                        id="attachmentMore"
                        ref={overflowButton}
                        class="attachment-more"
                        title={hidden() + ' more attachments'}
                        aria-label={hidden() + ' more attachments'}
                        aria-expanded={overflow() ? 'true' : 'false'}
                        onClick={() => setOverflow(!overflow())}
                    >
                        +{hidden()}
                    </button>
                </Show>
            </div>
            <Show when={overflow()}>
                <div
                    id="attachmentPopup"
                    class="popup attachment-popup"
                    aria-label="Draft attachments"
                    onKeyDown={e => {
                        if (e.key === 'Escape') {
                            e.stopPropagation();
                            closeOverflow();
                        }
                    }}
                >
                    <div class="attachment-panel-title">
                        <strong>{files().length} attachments</strong>
                        <button class="icon-btn" title="Close attachments" aria-label="Close attachments" onClick={closeOverflow}>
                            ×
                        </button>
                    </div>
                    <div class="attachment-list">
                        <For each={files()}>
                            {file => (
                                <div class="attachment-list-row" data-overflow-id={file.id}>
                                    <button
                                        class="attachment-list-open"
                                        title={file.name}
                                        aria-label={'Preview ' + file.name}
                                        onClick={() => showPreview(file)}
                                    >
                                        {thumb(file)}
                                        <span>
                                            {file.name}
                                            {file.uploading ? ' · Uploading…' : ''}
                                        </span>
                                    </button>
                                    <button
                                        class="icon-btn attachment-list-remove"
                                        title={'Remove ' + file.name}
                                        aria-label={'Remove ' + file.name}
                                        onClick={() => props.actions.removeAttachment(file)}
                                    >
                                        ×
                                    </button>
                                </div>
                            )}
                        </For>
                    </div>
                </div>
            </Show>
            <Show when={preview()}>
                {file => (
                    <div
                        id="attachmentPreview"
                        class="image-preview-backdrop"
                        role="presentation"
                        onClick={e => {
                            if (e.target === e.currentTarget) closePreview();
                        }}
                    >
                        <div
                            class="image-preview"
                            role="dialog"
                            aria-modal="true"
                            aria-label={'Preview ' + file().name}
                            onKeyDown={e => {
                                if (e.key === 'Escape') {
                                    e.stopPropagation();
                                    closePreview();
                                } else if (e.key === 'Tab') {
                                    e.preventDefault();
                                    previewClose?.focus();
                                }
                            }}
                        >
                            <div class="image-preview-title">
                                <span title={file().name}>{file().name}</span>
                                <button
                                    id="attachmentPreviewClose"
                                    ref={previewClose}
                                    class="icon-btn"
                                    title="Close preview"
                                    aria-label="Close preview"
                                    onClick={closePreview}
                                >
                                    ×
                                </button>
                            </div>
                            <Show when={file().preview} fallback={<div class="preview-unavailable">Preview unavailable.</div>}>
                                <img src={file().preview || ''} alt={file().name} />
                            </Show>
                        </div>
                    </div>
                )}
            </Show>
        </>
    );
}
function ModelPicker(props: { state: ViewState; actions: Actions; close():void }) {
    const [query,setQuery]=createSignal(''), [folded,setFolded]=createSignal<Set<string>>(new Set());
    const matches = () => {
        const q=query().trim().toLowerCase();
        return props.state.models.filter(m=>[m.title,m.id,m.provider,m.description].some(v=>v?.toLowerCase().includes(q)));
    };
    const groups=createMemo(()=>{
        const result = new Map<string,{name:string;models:Option[]}>();
        for (const m of matches()) {
            const key=m.providerId || m.provider || 'other';
            if(!result.has(key))result.set(key,{name:m.provider || 'Models',models:[]});
            result.get(key)!.models.push(m);
        }
        return [...result.entries()].sort((a,b)=>Number(b[1].models.some(m=>m.id===props.state.model))-Number(a[1].models.some(m=>m.id===props.state.model)));
    });
    const favorites=()=>matches().filter(m=>props.state.favorites.includes(m.id));
    function Row(p:{model:Option}) {
        return <div class={'model-option '+(p.model.id===props.state.model?'chosen':'')}>
            <button class="model-select" data-model-id={p.model.id} title={p.model.description || p.model.id}
                onClick={()=>props.actions.model(p.model.id)}>
                <span class="model-name">{p.model.title}</span>
                <Show when={p.model.id===props.state.model}><span class="model-check" aria-label="Selected">✓</span></Show>
            </button>
            <button class="model-star" title={props.state.favorites.includes(p.model.id)?'Remove favorite':'Favorite model'} aria-label={'Favorite '+p.model.title}
                onClick={()=>props.actions.favorite(p.model.id)}>{props.state.favorites.includes(p.model.id)?'★':'☆'}</button>
        </div>;
    }
    return <div id="modelPopup" class="popup model-popup" onKeyDown={e=>{if(e.key==='Escape')props.close()}}>
        <div class="model-search-row"><input type="search" aria-label="Search models" placeholder="Search models…" value={query()} onInput={e=>setQuery(e.currentTarget.value)} ref={el=>queueMicrotask(()=>el.focus())}/></div>
        <div class="model-results">
            <Show when={favorites().length}><div class="model-group-title">Favorites</div><For each={favorites()}>{m=><Row model={m}/>}</For></Show>
            <For each={groups()} fallback={<div class="muted">No matching models. Configure a model in Alma.</div>}>{([key,g])=>
                <section class="model-group">
                    <button class="model-group-title" aria-expanded={!folded().has(key)||!!query()?"true":"false"} onClick={()=>{const n=new Set(folded());n.has(key)?n.delete(key):n.add(key);setFolded(n)}}><span>{g.name}</span><span class="model-count">{g.models.length} {folded().has(key)?'›':'⌄'}</span></button>
                    <Show when={!folded().has(key)||!!query()}><For each={g.models}>{m=><Row model={m}/>}</For></Show>
                </section>
            }</For>
        </div>
        <Show when={!props.state.effortDisabled}>
            <div class="reasoning-row"><span>Reasoning</span><div class="reasoning-options"><For each={props.state.efforts}>{e=>
                <button class={e.id===props.state.effort?'chosen':''} data-effort-id={e.id} onClick={()=>props.actions.effort(e.id)}>{e.title}</button>
            }</For></div></div>
        </Show>
        <Show when={props.state.supportsFast}><button class="popup-item" onClick={()=>props.actions.fast()}>Fast mode <span class="right">{props.state.fast?'On':'Off'}</span></button></Show>
        <button class="model-done" id="modelDone" onClick={props.close}>Done</button>
    </div>;
}
function Composer(props: { state: ViewState; actions: Actions }) {
    let input!: HTMLTextAreaElement;
    let composing = false;
    const [modelOpen, setModelOpen] = createSignal(false), [moreOpen,setMoreOpen]=createSignal(false), [mention,setMention]=createSignal<{start:number;end:number;query:string;kind:"file"|"slash"}|null>(null);
    let filesInput!: HTMLInputElement;
    createEffect(
        () => modelOpen() || moreOpen(),
        open => {
            if (!open) return;
            const closeOutside = (e: PointerEvent) => {
                if (e.target instanceof Node && !document.querySelector('.composer-toolbar')?.contains(e.target)) {setModelOpen(false);setMoreOpen(false);}
            };
            document.addEventListener('pointerdown', closeOutside);
            return () => document.removeEventListener('pointerdown', closeOutside);
        }
    );
    const modelLabel = () => props.state.models.find(m => m.id === props.state.model)?.title || 'Model';
    const effortLabel = () => props.state.efforts.find(e => e.id === props.state.effort)?.title || props.state.effort;
    function growFallback() {
        if (CSS.supports('field-sizing', 'content')) return;
        input.style.height = 'auto';
        const cap = Math.min(window.innerHeight * 0.34, 280);
        input.style.height = Math.min(input.scrollHeight, cap) + 'px';
    }
    createEffect(
        () => props.state.draft,
        value => {
            if (input.value !== value) input.value = value;
            growFallback();
        }
    );
    createEffect(
        () => true,
        () => {
            window.addEventListener('resize', growFallback);
            return () => window.removeEventListener('resize', growFallback);
        }
    );
    function detectMention() {
        const pos=input.selectionStart, match=input.value.slice(0,pos).match(/(?:^|\s)([@/])([^\s@/]*)$/);
        if (!match) {setMention(null);return;}
        const q=match[2],kind=match[1]==='@'?'file':'slash';setMention({start:pos-q.length-1,end:pos,query:q,kind});kind==='file'?props.actions.mention(q):props.actions.slash(q);
    }
    function chooseMention(file:{path:string;name:string}) {
        const found=mention(); if(!found)return;
        const v=file.path.includes(' ') ? '"'+file.path+'"' : file.path;
        insertCompletion(v,found);
    }
    function insertCompletion(v:string,found: {start:number;end:number}) {
        const next=input.value.slice(0,found.start)+v+' '+input.value.slice(found.end);
        props.actions.edit(next);setMention(null);queueMicrotask(()=>{input.focus();input.setSelectionRange(found.start+v.length+1,found.start+v.length+1)});
    }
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
            <Show when={props.state.queue.length}>
                <div class="queue-tray"><div class="queue-title">{props.state.queue.length} queued {props.state.queue.length===1?'message':'messages'}</div>
                    <For each={props.state.queue}>{q=><div class="queue-row"><span title={q.text}>{q.text || q.fileCount+' attachment(s)'}</span>
                        <button title="Send now / steer" onClick={()=>props.actions.queueAction(q.id,'steer')}>↗</button>
                        <button title="Restore draft" onClick={()=>props.actions.queueAction(q.id,'restore')}>↩</button>
                        <button title="Remove from queue" onClick={()=>props.actions.queueAction(q.id,'remove')}>×</button></div>}</For>
                </div>
            </Show>
            <div class="composer">
                <Show when={mention()?.kind==='file' && props.state.mentions.length}>
                    <div class="popup mention-popup" role="listbox" aria-label="Workspace files"><For each={props.state.mentions}>{f=><button class="popup-item" onMouseDown={e=>e.preventDefault()} onClick={()=>chooseMention(f)}>{f.name}</button>}</For></div>
                </Show>
                <Show when={mention()?.kind==='slash' && props.state.slashes.length}>
                    <div class="popup mention-popup slash-popup" role="listbox" aria-label="Alma slash commands"><For each={props.state.slashes}>{c=><button class="popup-item slash-option" onMouseDown={e=>e.preventDefault()} onClick={()=>{const at=mention();if(at)insertCompletion(c.value,at)}}><strong>{c.label}</strong><small>{c.kind==='agent'?'Agent command':c.description}</small></button>}</For></div>
                </Show>
                <AttachmentTray state={props.state} actions={props.actions} />
                <textarea
                    id="draft"
                    ref={input}
                    aria-label="Message Alma"
                    rows="1"
                    disabled={!props.state.active}
                    placeholder={props.state.active ? 'Ask anything — @ for files, / for commands' : 'Open or start a chat…'}
                    onInput={e => {
                        props.actions.edit(e.currentTarget.value);
                        growFallback();
                        detectMention();
                    }}
                    onCompositionStart={() => {
                        composing = true;
                    }}
                    onCompositionEnd={() => {
                        composing = false;
                    }}
                    onPaste={paste}
                    onKeyDown={e => {
                        if(e.key==='Escape') {setMention(null);setModelOpen(false);setMoreOpen(false);}
                        if(e.key==='Enter' && !e.isComposing && !composing) {
                            const at=mention();
                            if(at?.kind==='file' && props.state.mentions.length){e.preventDefault();chooseMention(props.state.mentions[0]);return;}
                            if(at?.kind==='slash' && props.state.slashes.length){e.preventDefault();insertCompletion(props.state.slashes[0].value,at);return;}
                        }
                        if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && !composing && !props.state.sendDisabled) {
                            e.preventDefault();
                            props.actions.send(e.ctrlKey || e.metaKey);
                        }
                    }}
                />
                <div class="bar composer-toolbar">
                    <button class="icon-btn add-action" id="composerAdd" title="Add attachments or choose tools" aria-label="Add attachments or choose tools" disabled={!props.state.active} onClick={()=>{setMoreOpen(!moreOpen());setModelOpen(false);}}><Icon name="plus"/></button>
                    <input id="files" ref={filesInput} type="file" multiple aria-label="Attach files" hidden onChange={e=>{for(const f of Array.from(e.currentTarget.files||[]))props.actions.upload(f);e.currentTarget.value='';}}/>
                    <Show when={moreOpen()}>
                        <div class="popup composer-more">
                            <button class="popup-item" onClick={()=>{setMoreOpen(false);filesInput.click()}}>Attach files or images</button>
                            <button class="popup-item" onClick={()=>{setMoreOpen(false);props.actions.reviewPick()}}>Native review comments</button>
                            <div class="popup-title">Tools</div>
                            <button class={'popup-item '+(props.state.toolMode==='auto'?'chosen':'')} onClick={()=>props.actions.toolMode('auto')}>Auto tools</button>
                            <button class={'popup-item '+(props.state.toolMode==='none'?'chosen':'')} onClick={()=>props.actions.toolMode('none')}>No tools</button>
                            <Show when={props.state.toolMode==='auto'&&props.state.mcp.length}>
                                <div class="popup-title">MCP servers</div><For each={props.state.mcp}>{m=><label class="mcp-row"><input type="checkbox" checked={props.state.enabledMcp.includes(m.id)} onChange={()=>props.actions.toggleMcp(m.id)}/>{m.title}</label>}</For>
                            </Show>
                            <Show when={props.state.permission}>
                                <div class="popup-title">Permission mode</div>
                                <For each={['ask','auto','bypass']}>{mode=><button class={'popup-item '+(props.state.permission===mode?'chosen':'')} onClick={()=>{props.actions.permission(mode);setMoreOpen(false)}}>{mode==='ask'?'Ask before running':mode==='auto'?'Auto: dangerous commands ask':'Bypass: no tool approval'}</button>}</For>
                            </Show>
                        </div>
                    </Show>
                    <button
                        id="modelButton"
                        class="model-trigger"
                        title={modelLabel() + (effortLabel() ? ' · ' + effortLabel() : '') + ' · Model and reasoning'}
                        aria-label="Model and reasoning"
                        aria-expanded={modelOpen() ? 'true' : 'false'}
                        disabled={!props.state.active}
                        onClick={() => {if(!modelOpen())props.actions.refreshModels();setModelOpen(!modelOpen());setMoreOpen(false);}}
                    >
                        <span>
                            {modelLabel()}
                            {effortLabel() ? ' · ' + effortLabel() : ''}
                        </span>
                        <Icon name="chevron" />
                    </button>
                    <Show when={modelOpen()}><ModelPicker state={props.state} actions={props.actions} close={()=>setModelOpen(false)}/></Show>
                    <Show when={props.state.permission && props.state.permission!=='ask'}><button class="permission-badge" title="Permission mode" onClick={()=>setMoreOpen(!moreOpen())}>{props.state.permission}</button></Show>
                    <span class="toolbar-spacer" />
                    <Show when={props.state.contextUsage}><span class="context-usage" title={props.state.contextUsage!.totalTokens.toLocaleString()+' / '+props.state.contextUsage!.contextWindow.toLocaleString()+' context tokens'} aria-label="Context usage">{Math.round(props.state.contextUsage!.usagePercent)}%</span></Show>
                    <Show when={props.state.recover}>
                        <button id="restoreDraft" class="subtle" onClick={() => props.actions.recover()}>
                            Restore
                        </button>
                    </Show>
                    <Show when={props.state.generating}>
                        <button id="stop" class="stop-action" title="Stop generation" aria-label="Stop generation" onClick={() => props.actions.stop()}>
                            <Icon name="stop" />
                            <span>Stop</span>
                        </button>
                    </Show>
                    <button
                        id="send"
                        class="send-icon primary"
                        title={props.state.generating ? 'Queue follow-up (Ctrl/⌘+Enter to steer)' : 'Send'}
                        aria-label={props.state.generating ? 'Queue follow-up' : 'Send'}
                        disabled={props.state.sendDisabled}
                        onClick={() => {
                            setModelOpen(false);
                            props.actions.send();
                        }}
                    >
                        <Icon name="send" />
                        <span>{props.state.generating ? 'Queue' : 'Send'}</span>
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
                <ChatHeader state={state()} actions={actions} />
                <div id="notice" role="status" hidden={!state().notice}>
                    {state().notice}
                </div>
                <ChatTimeline state={state()} rows={rows()} actions={actions} />
                <Composer state={state()} actions={actions} />
            </>
        ),
        root
    );
    return { update, timeline };
}
