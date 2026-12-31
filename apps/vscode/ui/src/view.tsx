import { ToolPart, ToolGroupLabel } from './tool-activity';
import { createSignal, createMemo, createEffect, For, Show, Switch, Match, type Accessor } from 'solid-js';
import { render } from '@solidjs/web';
import { Markdown, localFile } from './markdown';
import { ModelPicker, ReasoningPicker, ModelGlyph, ProviderGlyph, effortTitle } from './model-picker';
import { AnchoredPopup, composerWidth } from './anchored-popup';
import { SlashPicker, SkillWand, slashDomId, type SlashRow } from './slash-picker';
import { mergeSkills, pasteSkills, serializeSkills, slashRows } from './slash-draft';
import { deleteImageTokenAtCaret, imageToken } from './image-refs';
import { formatMessageTime, usageRows, usageSummary, workedForLabel } from './usage';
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
    type DraftSkill,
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
                <span class={['connection-dot', { online: props.state.connected }]} title={props.state.connected ? 'D-Alma connected' : 'Reconnecting to D-Alma'} />
                <div class="header-title" title={props.state.workspaceName + ' · ' + (props.state.activeTitle || 'D-Alma')}>
                    <span class="thread-title">{props.state.activeTitle || 'D-Alma'}</span>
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
function AttachmentPart(props: { part: Part; actions: Actions; onPreview?: (img: { title: string; url: string }) => void }) {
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
    const tok = () => imageToken(props.part.imageNumber);
    const label = () => {
        const name = props.part.filename || 'Attachment';
        return tok() ? `${tok()} · ${name}` : name;
    };
    const open = () => {
        const s = src();
        if (s && props.onPreview) props.onPreview({ title: label(), url: s });
    };
    return (
        <span class="attachment">
            <Show when={src()}>
                <button type="button" class="attachment-img-btn" aria-label={'Preview ' + label()} title={'Preview ' + label()} onClick={open}>
                    <img src={src() || ''} alt={label()} />
                </button>
            </Show>
            <span class="attachment-label">
                <Show when={tok()}>
                    <button type="button" class="image-ref-chip" title={'Preview ' + label()} onClick={open} disabled={!src()}>
                        {tok()}
                    </button>
                </Show>
                <span>{props.part.filename || 'Attachment'}</span>
            </span>
        </span>
    );
}
function MessagePart(props: { part: Part; actions: Actions; imageRefs?: Record<string, () => void>; onPreview?: (img: { title: string; url: string }) => void }) {
    const open = (file: string) => props.actions.file(file);
    return (
        <Switch>
            <Match when={props.part.type === 'text'}>
                <Markdown text={props.part.text || ''} open={open} copy={props.actions.copy} imageRefs={props.imageRefs} />
            </Match>
            <Match when={props.part.type === 'reasoning'}>
                <details class="thinking">
                    <summary>Thinking{props.part.state === 'streaming' ? '…' : ''}</summary>
                    <Markdown text={props.part.text || ''} open={open} copy={props.actions.copy} />
                </details>
            </Match>
            <Match when={props.part.type === 'file'}>
                <AttachmentPart part={props.part} actions={props.actions} onPreview={props.onPreview} />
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
function isToolPart(p?: Part) {
    return !!p && (p.type === 'dynamic-tool' || p.type.startsWith('tool-'));
}
function ToolGroup(props: { start: number; row: () => Row; open: boolean; onToggle: (open: boolean) => void; actions: Actions }) {
    const itemsKey = createMemo(() => {
        const parts = props.row().message.parts;
        const out: number[] = [];
        for (let j = props.start; j < parts.length && isToolPart(parts[j]); j++) out.push(j);
        return out.join(',');
    });
    const items = createMemo(() => {
        const k = itemsKey();
        return k ? k.split(',').map(Number) : [];
    });
    return (
        <details
            class="tools-group"
            open={props.open}
            onToggle={e => {
                if (e.target !== e.currentTarget) return;
                props.onToggle(e.currentTarget.open);
            }}
        >
            <ToolGroupLabel parts={items().map(j => props.row().message.parts[j])} />
            <For each={items()}>{j => <MessagePart part={props.row().message.parts[j]} actions={props.actions} />}</For>
        </details>
    );
}
function UsageBadge(props: { row: () => Row }) {
    const [open, setOpen] = createSignal(false);
    const [pinned, setPinned] = createSignal(false);
    let hideTimer: ReturnType<typeof setTimeout> | undefined;
    let wrap!: HTMLSpanElement;
    const summary = createMemo(() => usageSummary(props.row()));
    const rows = createMemo(() => usageRows(props.row()));
    const clearHide = () => {
        if (hideTimer) {
            clearTimeout(hideTimer);
            hideTimer = undefined;
        }
    };
    const scheduleHide = () => {
        if (pinned()) return;
        clearHide();
        hideTimer = setTimeout(() => setOpen(false), 100);
    };
    createEffect(
        () => open(),
        isOpen => {
            if (!isOpen) return;
            const onDown = (e: PointerEvent) => {
                if (e.target instanceof Node && !wrap?.contains(e.target)) {
                    setPinned(false);
                    setOpen(false);
                }
            };
            const onKey = (e: KeyboardEvent) => {
                if (e.key === 'Escape') {
                    setPinned(false);
                    setOpen(false);
                }
            };
            document.addEventListener('pointerdown', onDown);
            document.addEventListener('keydown', onKey);
            return () => {
                document.removeEventListener('pointerdown', onDown);
                document.removeEventListener('keydown', onKey);
            };
        }
    );
    return (
        <Show when={summary() && rows().length > 0}>
            <span class="usage-wrap" ref={wrap} onPointerEnter={() => { clearHide(); setOpen(true); }} onPointerLeave={scheduleHide}>
                <button
                    type="button"
                    class={'usage-trigger ' + (open() ? 'open' : '')}
                    aria-expanded={open() ? 'true' : 'false'}
                    onClick={() => {
                        const next = !pinned();
                        setPinned(next);
                        setOpen(next);
                    }}
                >
                    {summary()}
                </button>
                <Show when={open()}>
                    <div class="usage-popover" role="tooltip" onPointerEnter={clearHide} onPointerLeave={scheduleHide}>
                        <div class="usage-title">Usage</div>
                        <div class="usage-rows">
                            <For each={rows()}>
                                {r => (
                                    <div class="usage-row">
                                        <span>{r.label}</span>
                                        <code>{r.value}</code>
                                    </div>
                                )}
                            </For>
                        </div>
                    </div>
                </Show>
            </span>
        </Show>
    );
}
function ChatRow(props: { entry: Entry; last: boolean; generating: boolean; actions: Actions; onPreview?: (img: { title: string; url: string }) => void }) {
    const row = props.entry.row;
    const [groupOpen, setGroupOpen] = createSignal<Record<number, boolean>>({});
    const groupsKey = createMemo(() => {
        const parts = row().message.parts;
        const out: number[] = [];
        for (let i = 0; i < parts.length; i++) {
            if (!isToolPart(parts[i]) || i === 0 || !isToolPart(parts[i - 1])) out.push(i);
        }
        return out.join(',');
    });
    const groups = createMemo(() => {
        const k = groupsKey();
        return k ? k.split(',').map(Number) : [];
    });
    const toolGroupStarts = createMemo(() => groups().filter(i => isToolPart(row().message.parts[i])));
    const firstToolGroup = createMemo(() => toolGroupStarts()[0] ?? -1);
    const lastToolGroup = createMemo(() => toolGroupStarts().at(-1) ?? -1);
    const allToolsOpen = createMemo(() => {
        const starts = toolGroupStarts();
        if (!starts.length) return false;
        const saved = groupOpen();
        return starts.every(s => !!saved[s]);
    });
    const toggleAllTools = () => {
        const nextOpen = !allToolsOpen();
        const next: Record<number, boolean> = {};
        for (const s of toolGroupStarts()) next[s] = nextOpen;
        setGroupOpen(next);
    };
    const worked = createMemo(() => workedForLabel(row(), props.generating, props.last));
    const msgTime = createMemo(() => formatMessageTime(row()));
    const hasUsage = createMemo(() => !!usageSummary(row()));
    const imageRefKey = createMemo(() =>
        row()
            .message.parts.filter(p => p.type === 'file' && p.url && p.mediaType?.startsWith('image/') && p.imageNumber)
            .map(p => `${p.imageNumber}\t${p.url}\t${p.filename || ''}`)
            .join('\n')
    );
    const imageRefs = createMemo(() => {
        const k = imageRefKey();
        const map: Record<string, () => void> = {};
        const preview = props.onPreview;
        if (!preview || !k) return map;
        for (const line of k.split('\n')) {
            const [numStr, url, filename] = line.split('\t');
            const tok = imageToken(Number(numStr));
            if (!tok || !url || map[tok]) continue;
            const title = `${tok} · ${filename || 'Image'}`;
            map[tok] = () => {
                props.actions
                    .imageURL(url)
                    .then(src => {
                        if (src) preview({ title, url: src });
                    })
                    .catch(() => {});
            };
        }
        return map;
    });
    const isGroupOpen = (start: number) => {
        const saved = groupOpen();
        if (Object.prototype.hasOwnProperty.call(saved, start)) return saved[start];
        return false;
    };
    const setOneGroupOpen = (start: number, open: boolean) => {
        setGroupOpen(prev => (prev[start] === open ? prev : { ...prev, [start]: open }));
    };
    const isAssistant = () => row().message.role !== 'user';
    const showFooter = () => isAssistant() && !(props.generating && props.last) && (hasUsage() || props.last || !!msgTime());
    return (
        <article class={'message ' + (isAssistant() ? 'assistant' : 'user')}>
            <div class="label">{isAssistant() ? 'D-Alma' : 'You'}</div>
            <div class="content">
                <For each={groups()}>
                    {i => (
                        <>
                            <Show when={isAssistant() && i === firstToolGroup()}>
                                <div class="tools-controls">
                                    <button type="button" class="tools-toggle-all" onClick={toggleAllTools}>
                                        {allToolsOpen() ? 'Collapse all' : 'Expand all'}
                                    </button>
                                </div>
                            </Show>
                            <Show
                                when={isToolPart(row().message.parts[i])}
                                fallback={<MessagePart part={row().message.parts[i]} actions={props.actions} imageRefs={imageRefs()} onPreview={props.onPreview} />}
                            >
                                <ToolGroup start={i} row={row} open={isGroupOpen(i)} onToggle={open => setOneGroupOpen(i, open)} actions={props.actions} />
                            </Show>
                            <Show when={isAssistant() && i === lastToolGroup() && worked()}>
                                <div class="worked-for-divider">
                                    <span>{worked()}</span>
                                </div>
                            </Show>
                        </>
                    )}
                </For>
            </div>
            <Show when={showFooter()}>
                <div class="message-footer">
                    <UsageBadge row={row} />
                    <Show when={props.last && !props.generating}>
                        <button class="message-action" onClick={() => props.actions.retry(row().id)}>
                            ↻ Retry
                        </button>
                    </Show>
                    <Show when={msgTime()}>
                        <span class="message-time">{msgTime()}</span>
                    </Show>
                </div>
            </Show>
        </article>
    );
}
function ChatTimeline(props: { state: ViewState; rows: Entry[]; actions: Actions }) {
    const [away, setAway] = createSignal(false);
    const [msgPreview, setMsgPreview] = createSignal<{ title: string; url: string } | null>(null);
    let previewClose!: HTMLButtonElement;
    let scroll!: HTMLElement;
    const openPreview = (img: { title: string; url: string }) => {
        setMsgPreview(img);
        requestAnimationFrame(() => previewClose?.focus());
    };
    const closePreview = () => setMsgPreview(null);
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
                            <p>{props.state.active ? 'Ask about your code, attach a file, or use @ to reference the workspace.' : props.state.remote ? 'A compatible local server cannot use remote workspace paths.' : props.state.workspaceReady ? 'Chats and history are tied to the current project.' : 'Open a local project to use its D-Alma history.'}</p>
                            <Show when={!props.state.active && props.state.workspaceReady && props.state.connected}><button class="primary empty-new" onClick={() => props.actions.newThread()}>New chat</button></Show>
                        </div>}
                    >
                        <For each={props.rows}>
                            {entry => <ChatRow entry={entry} last={props.rows.at(-1) === entry} generating={props.state.generating} actions={props.actions} onPreview={openPreview} />}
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
            <Show when={msgPreview()}>
                {img => (
                    <div
                        id="messageImagePreview"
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
                            aria-label={'Preview ' + img().title}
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
                                <span title={img().title}>{img().title}</span>
                                <button
                                    ref={previewClose}
                                    class="icon-btn"
                                    title="Close preview"
                                    aria-label="Close preview"
                                    onClick={closePreview}
                                >
                                    ×
                                </button>
                            </div>
                            <img src={img().url} alt={img().title} />
                        </div>
                    </div>
                )}
            </Show>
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
                            : props.state.reviewCount + ' pending'}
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
    const attachmentLabel = (file: Attachment) => {
        const tok = imageToken(file.imageNumber);
        return tok ? `${tok} · ${file.name}` : file.name;
    };
    return (
        <>
            <div id="attachments" class="draft-chips" hidden={!files().length && !props.state.reviewCount}>
                <ReviewChip state={props.state} actions={props.actions} />
                <For each={visible()}>
                    {file => (
                        <div class="attachment-tile" data-attachment-id={file.id} title={attachmentLabel(file)}>
                            <button class="attachment-open" aria-label={'Preview ' + attachmentLabel(file)} onClick={() => showPreview(file)}>
                                {thumb(file)}
                                <Show when={file.imageNumber}>
                                    <span class="attachment-ref">{imageToken(file.imageNumber)}</span>
                                </Show>
                                <Show when={file.uploading}>
                                    <span class="uploading-dot" title="Uploading">
                                        …
                                    </span>
                                </Show>
                            </button>
                            <button
                                class="attachment-remove"
                                aria-label={'Remove ' + attachmentLabel(file)}
                                title={'Remove ' + attachmentLabel(file)}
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
                <AnchoredPopup
                    id="attachmentPopup"
                    class="popup attachment-popup"
                    anchor={()=>overflowButton}
                    width={composerWidth(420)} maxHeight={360} align="end"
                    label="Draft attachments"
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
                                        title={attachmentLabel(file)}
                                        aria-label={'Preview ' + attachmentLabel(file)}
                                        onClick={() => showPreview(file)}
                                    >
                                        {thumb(file)}
                                        <span>
                                            {attachmentLabel(file)}
                                            {file.uploading ? ' · Uploading…' : ''}
                                        </span>
                                    </button>
                                    <button
                                        class="icon-btn attachment-list-remove"
                                        title={'Remove ' + attachmentLabel(file)}
                                        aria-label={'Remove ' + attachmentLabel(file)}
                                        onClick={() => props.actions.removeAttachment(file)}
                                    >
                                        ×
                                    </button>
                                </div>
                            )}
                        </For>
                    </div>
                </AnchoredPopup>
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
    const [modelOpen, setModelOpen] = createSignal(false), [effortOpen,setEffortOpen]=createSignal(false), [moreOpen,setMoreOpen]=createSignal(false), [moreAnchor,setMoreAnchor]=createSignal('composerAdd'), [mention,setMention]=createSignal<{start:number;end:number;query:string;kind:"file"|"slash"}|null>(null);
    let filesInput!: HTMLInputElement;
    const [slashExpanded,setSlashExpanded]=createSignal<string[]>([]),[slashChoice,setSlashChoice]=createSignal(''),[fileChoice,setFileChoice]=createSignal(0);
    const rows=createMemo(()=>slashRows(props.state.slashes,mention()?.query||'',slashExpanded()) as SlashRow[]);
    const pickable=()=>rows().filter(r=>r.kind!=='header');
    const selectedSlash=()=>pickable().find(r=>r.rowId===slashChoice())||pickable()[0];
    type SkillEdit={text:string;skills:DraftSkill[];start:number;end:number};
    type SkillAction={thread:string;before:SkillEdit;after:SkillEdit};
    let chipUndo:SkillAction|null=null,chipRedo:SkillAction|null=null;
    function draftSnapshot():SkillEdit{return{text:input.value,skills:[...props.state.draftSkills],start:input.selectionStart,end:input.selectionEnd};}
    function sameDraft(x:SkillEdit){return input.value===x.text&&JSON.stringify(props.state.draftSkills.map(s=>s.id))===JSON.stringify(x.skills.map(s=>s.id));}
    function applySkillEdit(x:SkillEdit){input.value=x.text;props.actions.editSkills(x.text,x.skills);setMention(null);input.focus();input.setSelectionRange(x.start,x.end);growFallback();}
    function changeSkills(text:string,skills:DraftSkill[],caret:number){const before=draftSnapshot(),after={text,skills,start:caret,end:caret};chipUndo={thread:props.state.active,before,after};chipRedo=null;applySkillEdit(after);}
    // Solid 2 effects re-run after a dependency write even if their computed
    // result is equal. Stabilize primitive keys before resetting local UI:
    // an asynchronous catalog update is not a conversation change.
    const activeThreadKey=createMemo(()=>props.state.active);
    const selectedSlashKey=createMemo(()=>selectedSlash()?.rowId);
    createEffect(activeThreadKey,()=>{setMention(null);setSlashChoice('');setSlashExpanded([]);chipUndo=null;chipRedo=null;});
    createEffect(selectedSlashKey,id=>{if(id&&mention()?.kind==='slash'){const f=requestAnimationFrame(()=>document.getElementById(slashDomId(id))?.scrollIntoView({block:'nearest'}));return()=>cancelAnimationFrame(f);}});
    createEffect(()=>!!mention(),open=>{if(!open)return;const dismiss=(e:PointerEvent)=>{if(e.target instanceof Node && !input.contains(e.target)&&!['slashPopup','mentionPopup'].some(id=>document.getElementById(id)?.contains(e.target as Node)))setMention(null);};document.addEventListener('pointerdown',dismiss);return()=>document.removeEventListener('pointerdown',dismiss);});
    createEffect(
        () => modelOpen() || moreOpen() || effortOpen(),
        open => {
            if (!open) return;
            const closeOutside = (e: PointerEvent) => {
                if (e.target instanceof Node && !document.querySelector('.composer-toolbar')?.contains(e.target) && !['composerMore','modelPopup','effortPopup'].some(id=>document.getElementById(id)?.contains(e.target as Node))) {setModelOpen(false);setMoreOpen(false);setEffortOpen(false);}
            };
            document.addEventListener('pointerdown', closeOutside);
            return () => document.removeEventListener('pointerdown', closeOutside);
        }
    );
    const currentModel = () => props.state.models.find(m => m.id === props.state.model);
    const modelLabel = () => currentModel()?.title || 'Select model…';
    const effortLabel = () => effortTitle(props.state.efforts.find(e => e.id === props.state.effort)?.title || props.state.effort,true);
    function openMore(id:string){const same=moreOpen()&&moreAnchor()===id;setMoreAnchor(id);setModelOpen(false);setEffortOpen(false);setMoreOpen(!same);}
    function closeMore(){setMoreOpen(false);queueMicrotask(()=>document.getElementById(moreAnchor())?.focus());}
    function closeModel(){setModelOpen(false);queueMicrotask(()=>document.getElementById('modelButton')?.focus());}
    function closeEffort(){setEffortOpen(false);queueMicrotask(()=>document.getElementById('effortButton')?.focus());}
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
        const pos=input.selectionStart, match=input.value.slice(0,pos).match(/(?:^|[\s\u3000])([@/])([^\s@/]*)$/);
        if (!match) {setMention(null);return;}
        const q=match[2],kind=match[1]==='@'?'file':'slash';
        const at={start:pos-q.length-1,end:pos,query:q,kind:kind as 'file'|'slash'};
        const prev=mention();
        if(prev&&prev.kind===kind&&prev.query===q&&prev.start===at.start&&prev.end===at.end)return;
        setMention(at);setSlashChoice('');setSlashExpanded([]);setFileChoice(0);
        kind==='file'?props.actions.mention(q):props.actions.slash(q);
    }
    function chooseMention(file:{path:string;name:string}) {
        const found=mention(); if(!found)return;
        const v=file.path.includes(' ') ? '"'+file.path+'"' : file.path;
        insertCompletion(v,found);
    }
    function insertCompletion(v:string,found:{start:number;end:number}) {
        const next=input.value.slice(0,found.start)+v+' '+input.value.slice(found.end);
        input.value=next;props.actions.edit(next);setMention(null);input.focus();input.setSelectionRange(found.start+v.length+1,found.start+v.length+1);growFallback();
    }
    function pickSlash(row:SlashRow){
        const at=mention();if(!at||at.kind!=='slash')return;
        if(row.kind==='more'){setSlashExpanded([...slashExpanded(),row.section!]);setSlashChoice('');input.focus();return;}
        if(row.kind==='skill'){
            const sk=props.state.skillOptions.find(x=>x.id===row.id);
            if(!sk){setMention(null);return;}
            const found=props.state.draftSkills.some(x=>x.id===sk.id), nextSkills=found?props.state.draftSkills.filter(x=>x.id!==sk.id):mergeSkills(props.state.draftSkills,[sk]);
            const head=input.value.slice(0,at.start),tail=input.value.slice(at.end);
            changeSkills(head+tail,nextSkills,head.length);return;
        }
        // ACP literal/saved prompt/built-in remains editable draft text.
        // Enter while the picker is open never sends a generation.
        insertCompletion(row.value,at);
    }
    function removeSkill(id:string){changeSkills(input.value,props.state.draftSkills.filter(x=>x.id!==id),input.selectionStart);}
    function handleDraftKey(e:KeyboardEvent){
        if(composing||e.isComposing)return;
        const at=mention(),ctrl=e.ctrlKey||e.metaKey,k=e.key.toLowerCase();
        if(e.key==='Escape'){setMention(null);setModelOpen(false);setMoreOpen(false);setEffortOpen(false);return;}
        if(at){
            const moving=e.key==='ArrowDown'||e.key==='ArrowUp'||e.key==='Tab'||e.ctrlKey&&(k==='n'||k==='p');
            if(moving){
                const delta=e.key==='ArrowUp'||e.key==='Tab'&&e.shiftKey||e.ctrlKey&&k==='p'?-1:1;
                if(at.kind==='slash'&&pickable().length){e.preventDefault();const list=pickable(),i=list.findIndex(r=>r.rowId===selectedSlash()?.rowId);setSlashChoice(list[(i+delta+list.length)%list.length].rowId!);return;}
                if(at.kind==='file'&&props.state.mentions.length){e.preventDefault();const n=(fileChoice()+delta+props.state.mentions.length)%props.state.mentions.length;setFileChoice(n);requestAnimationFrame(()=>document.getElementById('mention-choice-'+n)?.scrollIntoView({block:'nearest'}));return;}
            }
            if(e.key==='Enter'&&!e.shiftKey){
                if(at.kind==='slash'){e.preventDefault();if(selectedSlash())pickSlash(selectedSlash()!);else if(!props.state.slashPending)setMention(null);return;}
                if(at.kind==='file'&&props.state.mentions.length){e.preventDefault();chooseMention(props.state.mentions[fileChoice()]||props.state.mentions[0]);return;}
            }
        }
        if(ctrl&&k==='z'&&!e.shiftKey&&chipUndo?.thread===props.state.active&&sameDraft(chipUndo.after)){
            e.preventDefault();const action=chipUndo;chipRedo=action;chipUndo=null;applySkillEdit(action.before);return;
        }
        if(ctrl&&(k==='z'&&e.shiftKey||k==='y')&&chipRedo?.thread===props.state.active&&sameDraft(chipRedo.before)){
            e.preventDefault();const action=chipRedo;chipUndo=action;chipRedo=null;applySkillEdit(action.after);return;
        }
        if((e.key==='Backspace'||e.key==='Delete')&&!ctrl&&!e.altKey&&!e.shiftKey&&input.selectionStart===input.selectionEnd){
            const hit=deleteImageTokenAtCaret(input.value,props.state.attachments,input.selectionStart,e.key==='Backspace');
            if(hit){
                e.preventDefault();
                input.value=hit.text;
                props.actions.edit(hit.text);
                input.focus();
                input.setSelectionRange(hit.caret,hit.caret);
                growFallback();
                return;
            }
        }
        if((e.key==='Backspace'||e.key==='Delete')&&props.state.draftSkills.length&&input.selectionStart===0){
            if(input.selectionEnd===input.value.length&&input.value.length){e.preventDefault();changeSkills('',[],0);return;}
            if(e.key==='Backspace'&&input.selectionEnd===0){e.preventDefault();removeSkill(props.state.draftSkills.at(-1)!.id);return;}
        }
        if(e.key==='Enter'&&!e.shiftKey&&!props.state.sendDisabled){e.preventDefault();props.actions.send(ctrl);}
    }
    function copyChips(e:ClipboardEvent,cut=false){
        if(!props.state.draftSkills.length||input.selectionStart!==0||input.selectionEnd!==input.value.length||!e.clipboardData)return;
        e.preventDefault();e.clipboardData.setData('text/plain',serializeSkills(input.value,props.state.draftSkills));
        if(cut)changeSkills('',[],0);
    }
    function paste(e: ClipboardEvent) {
        const files = Array.from(e.clipboardData?.files || []);
        if (!files.length) {
            const plain=e.clipboardData?.getData('text/plain')||'', parsed=pasteSkills(plain,mergeSkills(props.state.skillOptions,props.state.draftSkills));
            if(parsed.skills.length){
                e.preventDefault();const st=input.selectionStart,en=input.selectionEnd;
                changeSkills(input.value.slice(0,st)+parsed.text+input.value.slice(en),mergeSkills(props.state.draftSkills,parsed.skills),st+parsed.text.length);
            }
            return;
        }
        e.preventDefault();
        const plain = e.clipboardData?.getData('text/plain');
        if (plain) props.actions.edit(input.value + (input.value ? '\n\n' : '') + plain);
        const sel: [number, number] = [input.selectionStart, input.selectionEnd];
        files.forEach((f, i) => props.actions.upload(f, i === 0 ? { inline: true, selection: sel } : { inline: true }));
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
                    <AnchoredPopup id="mentionPopup" class="popup mention-popup" anchor={()=>input} width={composerWidth(740)} maxHeight={220} role="listbox" label="Workspace files"><For each={props.state.mentions}>{(f,i)=><button id={'mention-choice-'+i()} class={'popup-item '+(fileChoice()===i()?'chosen':'')} role="option" aria-selected={fileChoice()===i()?'true':'false'} onPointerMove={()=>setFileChoice(i())} onMouseDown={e=>e.preventDefault()} onClick={()=>chooseMention(f)}>{f.name}</button>}</For></AnchoredPopup>
                </Show>
                <Show when={mention()?.kind==='slash'}>
                    <SlashPicker rows={rows()} selected={selectedSlash()?.rowId||''} pending={props.state.slashPending} anchor={()=>input} pick={pickSlash} highlight={setSlashChoice}/>
                </Show>
                <AttachmentTray state={props.state} actions={props.actions} />
                <div class={'draft-editor '+(props.state.draftSkills.length?'has-skills':'')}>
                    <Show when={props.state.draftSkills.length}>
                        <div id="draftSkills" class="draft-skills" aria-label="Selected skills">
                            <For each={props.state.draftSkills}>{sk=><button type="button" class="skill-chip" title={'Remove '+sk.name} aria-label={'Remove skill '+sk.name} onClick={()=>removeSkill(sk.id)}><SkillWand/><span>{sk.name}</span><span class="skill-chip-remove">×</span></button>}</For>
                        </div>
                    </Show>
                    <textarea
                        id="draft" ref={input} aria-label="Message D-Alma" rows="1" disabled={!props.state.active}
                        aria-autocomplete="list" aria-controls={mention()?.kind==='slash'?'slashPopup':mention()?.kind==='file'?'mentionPopup':undefined}
                        aria-activedescendant={mention()?.kind==='slash'&&selectedSlash()?.rowId?slashDomId(selectedSlash()!.rowId!):mention()?.kind==='file'&&props.state.mentions.length?'mention-choice-'+fileChoice():undefined}
                        placeholder={props.state.active?(props.state.draftSkills.length?'':'Ask anything — @ for files, / for commands'):'Open or start a chat…'}
                        onInput={e=>{props.actions.edit(e.currentTarget.value);growFallback();if(!composing&&!e.isComposing)detectMention();}}
                        onClick={detectMention}
                        onCompositionStart={()=>{composing=true;setMention(null);}}
                        onCompositionEnd={()=>{composing=false;detectMention();}}
                        onCopy={e=>copyChips(e)} onCut={e=>copyChips(e,true)} onPaste={paste} onKeyDown={handleDraftKey}
                    />
                </div>
                <div class="bar composer-toolbar" onKeyDown={e=>{if(e.key==='Escape'&&(moreOpen()||modelOpen()||effortOpen())){e.preventDefault();if(moreOpen())closeMore();else if(modelOpen())closeModel();else closeEffort();}}}>
                    <button class="icon-btn add-action" id="composerAdd" title="Add attachments or choose tools" aria-label="Add attachments or choose tools" aria-haspopup="dialog" aria-expanded={moreOpen()&&moreAnchor()==='composerAdd'?'true':'false'} disabled={!props.state.active} onClick={()=>openMore('composerAdd')}><Icon name="plus"/></button>
                    <input id="files" ref={filesInput} type="file" multiple aria-label="Attach files" hidden onChange={e=>{for(const f of Array.from(e.currentTarget.files||[]))props.actions.upload(f);e.currentTarget.value='';}}/>
                    <Show when={moreOpen()}>
                        <AnchoredPopup id="composerMore" class="popup composer-more" anchor={()=>document.getElementById(moreAnchor())} width={composerWidth(260)} maxHeight={420} role="dialog" label="Attachments, tools and permission" onKeyDown={e=>{if(e.key==='Escape'){e.stopPropagation();closeMore();}}}>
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
                        </AnchoredPopup>
                    </Show>
                    <button id="modelButton" class="model-trigger"
                        title={modelLabel()+(currentModel()?.provider?' · '+currentModel()?.provider:'')}
                        aria-label="Choose model" aria-haspopup="dialog" aria-expanded={modelOpen()?'true':'false'} disabled={!props.state.active}
                        onClick={()=>{if(!modelOpen())props.actions.refreshModels();setModelOpen(!modelOpen());setMoreOpen(false);setEffortOpen(false);}}>
                        <Show when={currentModel()?.providerType}><ProviderGlyph model={currentModel()}/></Show><span>{modelLabel()}</span>
                        <ModelGlyph name="down"/>
                    </button>
                    <Show when={modelOpen()}><ModelPicker state={props.state} actions={props.actions} close={closeModel}/></Show>
                    <Show when={!props.state.effortDisabled||props.state.supportsFast}>
                        <button id="effortButton" class="effort-trigger" title={'Reasoning'+(effortLabel()?' · '+effortLabel():'')} aria-label="Reasoning" aria-haspopup="dialog" aria-expanded={effortOpen()?'true':'false'}
                            onClick={()=>{setEffortOpen(!effortOpen());setModelOpen(false);setMoreOpen(false);}}><ModelGlyph name="bulb"/><Show when={effortLabel()&&effortLabel()!=='Off'}><span>{effortLabel()}</span></Show><Show when={props.state.fast}><ModelGlyph name="zap" filled/></Show></button>
                        <Show when={effortOpen()}><ReasoningPicker state={props.state} actions={props.actions} close={closeEffort}/></Show>
                    </Show>
                    <Show when={props.state.permission && props.state.permission!=='ask'}><button id="permissionButton" class="permission-badge" title="Permission mode" aria-haspopup="dialog" aria-expanded={moreOpen()&&moreAnchor()==='permissionButton'?'true':'false'} onClick={()=>openMore('permissionButton')}>{props.state.permission}</button></Show>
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
