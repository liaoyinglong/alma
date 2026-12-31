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
function ProjectPicker(props: { state: ViewState; actions: Actions }) {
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
                <span class="thread-title" title={props.state.activeTitle || 'Alma'}>
                    {props.state.activeTitle || 'Alma'}
                </span>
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
                    disabled={!props.state.project}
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
                    <div class="popup-title">Session history</div>
                    <Select
                        id="projects"
                        label="Alma project or worktree"
                        placeholder="Choose project"
                        value={props.state.project}
                        options={props.state.projects}
                        onChange={props.actions.project}
                    />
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
                                <button
                                    class={'popup-item ' + (props.state.active === t.id ? 'chosen' : '')}
                                    onClick={() => {
                                        props.actions.open(t.id);
                                        close();
                                    }}
                                >
                                    {t.title}
                                </button>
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
                        id="addProject"
                        class="popup-item"
                        disabled={props.state.remote}
                        onClick={() => {
                            close();
                            props.actions.addProject();
                        }}
                    >
                        Add VS Code workspace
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
function Composer(props: { state: ViewState; actions: Actions }) {
    let input!: HTMLTextAreaElement;
    let composing = false;
    const [modelOpen, setModelOpen] = createSignal(false);
    createEffect(
        () => modelOpen(),
        open => {
            if (!open) return;
            const closeOutside = (e: PointerEvent) => {
                if (e.target instanceof Node && !document.querySelector('.composer-toolbar')?.contains(e.target)) setModelOpen(false);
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
                <AttachmentTray state={props.state} actions={props.actions} />
                <textarea
                    id="draft"
                    ref={input}
                    aria-label="Message Alma"
                    rows="1"
                    disabled={!props.state.active}
                    placeholder="Message Alma…"
                    onInput={e => {
                        props.actions.edit(e.currentTarget.value);
                        growFallback();
                    }}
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
                <div class="bar composer-toolbar">
                    <label class="attach icon-btn" title="Attach files">
                        <Icon name="plus" />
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
                    <button
                        id="modelButton"
                        class="model-trigger"
                        title={modelLabel() + (effortLabel() ? ' · ' + effortLabel() : '') + ' · Model and reasoning'}
                        aria-label="Model and reasoning"
                        aria-expanded={modelOpen() ? 'true' : 'false'}
                        onClick={() => setModelOpen(!modelOpen())}
                    >
                        <span>
                            {modelLabel()}
                            {effortLabel() ? ' · ' + effortLabel() : ''}
                        </span>
                        <Icon name="chevron" />
                    </button>
                    <Show when={modelOpen()}>
                        <div
                            id="modelPopup"
                            class="popup model-popup"
                            onKeyDown={e => {
                                if (e.key === 'Escape') setModelOpen(false);
                            }}
                        >
                            <div class="popup-title">Model</div>
                            <Select
                                id="model"
                                label="Model"
                                placeholder="Current model"
                                value={props.state.model}
                                options={props.state.models}
                                onChange={props.actions.model}
                            />
                            <div class="popup-title">Reasoning</div>
                            <Select
                                id="effort"
                                label="Reasoning"
                                placeholder="Default"
                                value={props.state.effort}
                                options={props.state.efforts}
                                disabled={props.state.effortDisabled}
                                onChange={props.actions.effort}
                            />
                            <button class="popup-item" id="modelDone" onClick={() => setModelOpen(false)}>
                                Done
                            </button>
                        </div>
                    </Show>
                    <span class="toolbar-spacer" />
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
                        title={props.state.generating ? 'Steer' : 'Send'}
                        aria-label={props.state.generating ? 'Steer' : 'Send'}
                        disabled={props.state.sendDisabled}
                        onClick={() => {
                            setModelOpen(false);
                            props.actions.send();
                        }}
                    >
                        <Icon name="send" />
                        <span>{props.state.generating ? 'Steer' : 'Send'}</span>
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
                <Composer state={state()} actions={actions} />
            </>
        ),
        root
    );
    return { update, timeline };
}
