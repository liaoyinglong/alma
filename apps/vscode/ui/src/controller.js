import { mergeSkills, serializeSkills } from './slash-draft';
import { imageToken, insertImageTokens, nextImageNumber, removedImageFiles, removeImageTokenText } from './image-refs';
/* A lightweight DOM projection of Alma's existing REST/WS protocol.
   No model API, history database, arbitrary navigation or remote command bridge. */
export function startChat(mountView) {
    const $ = s => document.getElementById(s),
        { request, socket, emit } = AlmaBridge,
        { Store, draftAppend, fileChange } = AlmaState;
    const store = new Store(),
        drafts = new Map(),
        pendingTurns = new Map(),
        images = new Map(),
        activeRequests = new Map();
    let catalog = {},
        active = '',
        thread = null,
        models = [],
        modelSettings = {favorites: [], defaultModel: '', mcp: [], permission: ''},
        mentionRequest = '', slashRequest = '', skillCatalog = [], agentNames = [], mentionTimer = 0, slashTimer = 0,
        connected = false,
        ws = null,
        loadVersion = 0,
        loading = false,
        queued = [],
        snapshotTimer = 0,
        renderTimer = 0,
        olderCount = 80,
        changesOpen = false,
        selectedText = '';
    let view;
    const test = document.body.dataset.test === 'true';
    const notice = s => view.update({ notice: s || '' });
    const error = e => notice(e?.message || 'D-Alma request failed');
    const read = async (path, options) => {
        const r = await request(path, options);
        if (!r.ok) {const data=await r.json().catch(()=>null);throw Error(data?.error?.message || data?.error || 'D-Alma HTTP '+r.status);}
        return r.json();
    };
    const post = (path, body, method = 'POST') => read(path, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    const threadPath = () => '/api/threads/' + encodeURIComponent(active);
    const draftOf = (id = active) => {
        if (!drafts.has(id)) drafts.set(id, { text: '', skills: [], files: [], imageSeq: 0, reviews: { count: 0, selected: [], text: '' }, queue: [], toolMode: 'auto', mcp: null, fast: null });
        return drafts.get(id);
    };
    const status = () => {
        const d = draftOf(),
            pending = pendingTurns.has(active);
        view.update({
            active,
            connected,
            generating: !!thread?.isGenerating,
            awaiting: pending,
            activity: thread?.isGenerating ? 'Generating…' : pending ? 'Waiting for server…' : '',
            threadReady: !!thread,
            queue: d.queue.map(q => ({id:q.id,text:[...q.skills.map(s=>'◆ '+s.name),q.text].filter(Boolean).join(' '),fileCount:q.files.length})),
            sendDisabled:
                !active ||
                !connected ||
                !thread ||
                pending ||
                d.reviewSyncPending ||
                d.files.some(f => f.uploading) ||
                !(d.text.trim() || d.skills.length || d.files.length || d.reviews.selected.length),
        });
    };
    function catalogDraw() {
        view.update({
            activeTitle: (catalog.threads || []).find(t => t.id === active)?.title || '',
            project: catalog.project || '',
            workspaceName: catalog.workspaceName || '',
            workspaceReady: !!catalog.workspaceReady,
            threads: (catalog.threads || []).map(t => ({ id: t.id, title: (t.busy ? '• ' : '') + t.title, updatedAt: t.updatedAt })),
            remote: !!catalog.remote,
        });
    }
    function modelDraw() {
        const model = thread?.model || modelSettings.defaultModel || '';
        const unique = new Map();
        for (const m of models) {
            const id = m.providerId + ':' + m.id;
            if (!unique.has(id)) unique.set(id, { id, title: m.name || m.id, provider: m.providerName || m.providerId, providerId: m.providerId, providerType: m.providerType, providerIcon: typeof m.providerIcon === 'string' ? m.providerIcon : '', modelId: m.id, capabilities: m.capabilities || {}, description: typeof m.description === 'string' ? m.description : '' });
        }
        const opts = [...unique.values()];
        if (model && !unique.has(model)) opts.push({ id: model, title: model, provider: 'Current model' });
        const current = models.find(m => m.providerId + ':' + m.id === model), caps = current?.capabilities || {};
        const levels = current?.providerType === 'acp' ? (caps.acpEffortLevels || []) : (caps.reasoningLevels || []);
        const efforts = levels.map(l => ({ id: typeof l === 'string' ? l : l.value || l.id, title: typeof l === 'string' ? l : l.label || l.name || l.value || l.id })).filter(l => l.id);
        const effort = thread?.reasoningEffort || '';
        if (effort && !efforts.some(o => o.id === effort)) efforts.push({ id: effort, title: effort });
        const supportsFast = !!(caps.acpFastMode || caps.serviceTiers?.includes('priority'));
        view.update({ model, models: opts, effort, efforts, effortDisabled: !active || !levels.length, favorites: modelSettings.favorites || [], permission: modelSettings.permission || '',
            mcp: modelSettings.mcp || [], enabledMcp: draftOf().mcp || (modelSettings.mcp || []).map(s => s.id), toolMode: draftOf().toolMode, supportsFast, fast: !!(draftOf().fast ?? thread?.fastMode) });
    }
    async function refreshUsage() {
        const id=active, model=thread?.model||modelSettings.defaultModel;
        if(!id||!model){view.update({contextUsage:null});return;}
        try {
            const r=await read('/api/threads/'+encodeURIComponent(id)+'/context-usage?model='+encodeURIComponent(model));
            if(id===active && model===(thread?.model||modelSettings.defaultModel) && Number.isFinite(r.usagePercent)&&Number.isFinite(r.contextWindow)&&r.contextWindow>0&&Number.isFinite(r.totalTokens))view.update({contextUsage:r});
        } catch { if(id===active)view.update({contextUsage:null}); }
    }
    const box = e => (e ? { w: e.clientWidth, sw: e.scrollWidth, h: e.clientHeight, sh: e.scrollHeight, right: e.getBoundingClientRect().right } : null);
    function layoutState() {
        const checks = {
            document: document.documentElement,
            body: document.body,
            app: $('app'),
            header: document.querySelector('header'),
            footer: document.querySelector('footer'),
            composer: document.querySelector('.composer'),
            tray: $('attachments'),
            draft: $('draft'),
            timeline: $('scroll'),
        };
        const boxes = Object.fromEntries(Object.entries(checks).map(([name, e]) => [name, box(e)]));
        const owners = [...document.querySelectorAll('#app,header,footer,.composer,#attachments,#draft,#scroll,#handoffs,pre,table')]
            .filter(e => {
                const style = getComputedStyle(e);
                return e.clientHeight > 0 && e.scrollHeight > e.clientHeight + 2 && /auto|scroll/.test(style.overflowY);
            })
            .map(e => e.id || e.tagName.toLowerCase());
        return {
            boxes,
            owners,
            theme: document.body.className,
            attachmentPreviewCount: document.querySelectorAll('.attachment-tile').length,
            overflowOpen: !!$('attachmentPopup'),
            overflowRows: document.querySelectorAll('.attachment-list-row').length,
            previewOpen: !!$('attachmentPreview'),
            previewLoaded: !!$('attachmentPreview')?.querySelector('img')?.naturalWidth,
            longContent: [...document.querySelectorAll('#messages pre,#messages table')].map(box),
        };
    }
    let stateTimer = 0, testClipboard = '';
    function snapshotState() {
        if (test) {
            clearTimeout(stateTimer);
            stateTimer = setTimeout(
                () =>
                    emit({
                        kind: 'testState',
                        state: {
                            active,
                            draft: $('draft').value,
                            draftSkills:draftOf().skills, skillChipTexts:[...document.querySelectorAll('.skill-chip')].map(e=>e.innerText), draftCaret:[$('draft').selectionStart,$('draft').selectionEnd], testClipboard, slashSelection:document.querySelector('#slashPopup [aria-selected=true]')?.textContent, slashVisible:[...document.querySelectorAll('#slashPopup [data-slash-row]')].map(e=>({label:e.dataset.slashLabel,selected:e.getAttribute('aria-selected')==='true'})),
                            selectedReviews: draftOf().reviews.selected,
                            reviewCount: draftOf().reviews.count,
                            reviewLabel: $('reviewChip')?.innerText || '',
                            viewport: {
                                width: window.innerWidth, height: window.innerHeight,
                                header: document.querySelector('header')?.getBoundingClientRect().height,
                                composer: document.querySelector('footer')?.getBoundingClientRect().height,
                                body: $('scroll')?.getBoundingClientRect().height,
                                composerLeft: document.querySelector('.composer')?.getBoundingClientRect().left,
                                composerRight: document.querySelector('.composer')?.getBoundingClientRect().right,
                                sendRight: $('send')?.getBoundingClientRect().right,
                                stopRight: $('stop')?.getBoundingClientRect().right,
                                reviewRight: $('reviewChip')?.getBoundingClientRect().right,
                                modelPopupRight: $('modelPopup')?.getBoundingClientRect().right,
                            },
                            layout: layoutState(),
                            historyOpen: !!$('historyPopup'),
                            historyTitles: [...document.querySelectorAll('#historyPopup .popup-item')].map(x=>x.textContent),
                            projectSelectorPresent: !!$('projects'),
                            workspaceName: catalog.workspaceName,
                            modelGroups: [...document.querySelectorAll('.model-group-title')].map(x=>x.textContent),
                            modelRows: [...document.querySelectorAll('.model-select')].map(x=>({id:x.dataset.modelId,text:x.innerText,selected:x.getAttribute('aria-selected')==='true',nameWidth:x.querySelector('.model-name')?.clientWidth,nameScroll:x.querySelector('.model-name')?.scrollWidth})),
                            modelSearchFocused: document.activeElement===$('modelSearch'),
                            modelStarCount:[...document.querySelectorAll('.model-star')].filter(x=>x.getAttribute('aria-pressed')==='true').length,
                            modelDonePresent: !!$('modelDone'),
                            modelPickerBounds: $('modelPopup')?.getBoundingClientRect().toJSON(),
                            anchoredPopups: [...document.querySelectorAll('[data-anchored-popup]')].map(el=>{
                                const r=el.getBoundingClientRect(),style=getComputedStyle(el);
                                const scroll=Array.from([el,...el.querySelectorAll('.model-results,.reasoning-levels,.attachment-list')]).filter(c=>c.scrollHeight>c.clientHeight+2);
                                return {id:el.id,side:el.dataset.popupSide,placed:el.dataset.popupPlaced==='true',rect:r.toJSON(),visibility:style.visibility,
                                    scroll:scroll.map(e=>({top:e.scrollTop,height:e.clientHeight,total:e.scrollHeight})),
                                    first:el.querySelector('button')?.textContent,
                                    rows:[...el.querySelectorAll('button,input[type=checkbox]')].map(e=>{const b=e.getBoundingClientRect(),x=b.left+b.width/2,y=b.top+b.height/2;return {label:e.getAttribute('aria-label')||e.textContent||e.closest('label')?.textContent,checked:e instanceof HTMLInputElement?e.checked:undefined,within:b.top>=r.top-1&&b.bottom<=r.bottom+1,hit:!!(document.elementFromPoint(x,y)&&e.contains(document.elementFromPoint(x,y)))};})};
                            }),
                            composerAdd: (()=>{const el=$('composerAdd'),r=el.getBoundingClientRect();return {rect:r.toJSON(),disabled:el.disabled,hit:el.contains(document.elementFromPoint(r.left+r.width/2,r.top+r.height/2))}})(),
                            reasoningOpen: !!$('effortPopup'),
                            modelFast: !!(draftOf().fast ?? thread?.fastMode),
                            modelHighlighted: $('modelSearch')?.getAttribute('aria-activedescendant'),
                            modelGroupPage: $('modelGroupPage')?.innerText || '',
                            permission:modelSettings.permission, favorites:modelSettings.favorites,
                            queue: draftOf().queue.map(q=>q.text),
                            modelOpen: !!$('modelPopup'),
                            attachments: draftOf().files.map(f => ({ id: f.id, name: f.name, uploaded: !!f.url })),
                            text: $('messages').innerText,
                            connected,
                            approvals: $('handoffs').innerText,
                            notice: $('notice')?.innerText || '',
                            model: thread?.model || '',
                            effort: thread?.reasoningEffort || '',
                        },
                    }),
                35
            );
        }
    }
    function nativeLink(target, kind = 'file') {
        emit({ kind, threadId: active, value: target });
    }
    const safeAttachment = url => {
        try {
            const u = new URL(url, 'http://127.0.0.1');
            if (!['127.0.0.1', 'localhost', 'alma.invalid'].includes(u.hostname) || !/^\/api\/(?:attachments|gallery)\//.test(u.pathname)) return null;
            return u.pathname + u.search;
        } catch {
            return null;
        }
    };
    async function imageURL(url) {
        const route = safeAttachment(url);
        if (!route) return null;
        if (images.has(route)) return images.get(route);
        const pending = (async () => {
            const r = await request(route);
            if (!r.ok) return null;
            const blob = await r.blob();
            return /^image\/(?:png|jpeg|gif|webp|bmp)$/i.test(blob.type) ? URL.createObjectURL(blob) : null;
        })();
        images.set(route, pending);
        if (images.size > 64) {
            const key = images.keys().next().value;
            const old = images.get(key);
            images.delete(key);
            old.then(src => {
                if (src) URL.revokeObjectURL(src);
            }).catch(() => {});
        }
        return pending;
    }
    function render() {
        renderTimer = 0;
        view.timeline(store.values());
        status();
        snapshotState();
    }
    function scheduleRender() {
        if (!renderTimer) renderTimer = setTimeout(render, 40);
    }
    function drawDraft() {
        const d = draftOf();
        view.update({ draft: d.text, draftSkills:d.skills, attachments: d.files.map(f => ({ ...f })), reviewCount: d.reviews.count, selectedReviews: d.reviews.selected });
        status();
        snapshotState();
    }
    function updateDraft(value) {
        const d = draftOf();
        const prev = d.text;
        d.text = value;
        const dropped = removedImageFiles(d.files, prev, value);
        if (dropped.length) {
            const ids = new Set(dropped.map(f => f.id));
            d.files = d.files.filter(f => !ids.has(f.id));
            for (const f of dropped) if (f.preview) URL.revokeObjectURL(f.preview);
            drawDraft();
            return;
        }
        view.update({ draft: value });
        status();
        snapshotState();
    }
    function editSkills(value,skills){const d=draftOf();d.text=value;d.skills=mergeSkills([],skills);drawDraft();}
    async function upload(blob, name, target = active, options = {}) {
        if (!target) throw Error('Choose a D-Alma conversation');
        if (!blob.size || blob.size > 16 * 1024 * 1024) throw Error('Attachment must be under 16 MB');
        const d = draftOf(target),
            image = /^image\/(png|jpeg|webp|gif|bmp)$/i.test(blob.type),
            imageNumber = image ? nextImageNumber(d.files, d.imageSeq, d.text) : 0,
            f = { id: crypto.randomUUID(), name, uploading: true, preview: image ? URL.createObjectURL(blob) : null, ...(imageNumber ? { imageNumber } : {}) };
        if (imageNumber) d.imageSeq = Math.max(d.imageSeq || 0, imageNumber);
        d.files.push(f);
        if (imageNumber && options?.inline) {
            const sel = Array.isArray(options.selection) ? options.selection : [d.text.length, d.text.length];
            const res = insertImageTokens(d.text, sel[0], sel[1], imageToken(imageNumber));
            d.text = res.text;
        }
        if (target === active) drawDraft();
        try {
            const r = await read('/api/attachments/' + (image ? 'image' : 'file'), {
                method: 'POST',
                headers: { 'Content-Type': blob.type || 'application/octet-stream', ...(image ? {} : { 'X-Alma-Filename': encodeURIComponent(name) }) },
                body: blob,
            });
            if (!image) {
                if (!r.filePath) throw Error('D-Alma did not return a file path');
                d.files = d.files.filter(x => x !== f);
                d.text = draftAppend(d.text, r.filePath.includes(' ') ? '"' + r.filePath + '"' : r.filePath);
                return;
            }
            if (!r.url) throw Error('D-Alma did not return an attachment');
            Object.assign(f, { url: r.url, mediaType: r.mediaType || blob.type || 'application/octet-stream', name: r.filename || name, uploading: false });
        } catch (e) {
            d.files = d.files.filter(x => x !== f);
            if (f.imageNumber) d.text = removeImageTokenText(d.text, imageToken(f.imageNumber));
            if (f.preview) URL.revokeObjectURL(f.preview);
            throw e;
        } finally {
            if (active === target) drawDraft();
        }
    }
    function ackPending(row) {
        const p = pendingTurns.get(row.threadId || active);
        const id = row.metadata?.optimisticId || row.message?.metadata?.optimisticId;
        if (p && id === p.id) {
            const target = row.threadId || active;
            pendingTurns.delete(target);
            if (p.references?.length) {
                draftOf(target).reviewSyncPending = true;
                emit({ kind: 'reviewSent', threadId: target, references: p.references });
            }
            if (target === active) {
                const d = draftOf();
                const ids = new Set(p.references?.map(r => r.id + '|' + r.revision) || []);
                d.reviews.selected = d.reviews.selected.filter(r => !ids.has(r.id + '|' + r.revision));
                drawDraft();
            }

            if ((row.threadId || active) === active) {
                view.update({ recover: false });
                notice('');
            }
        }
    }
    function applyEvent(frame) {
        const d = frame.data || {};
        const id = d.threadId || d.id;
        if (frame.type === 'thread_deleted' && d.id === active) {
            active = '';
            thread = null;
            loadVersion++;
            loading = false;
            store.reset([]);
            view.timeline([]);
            drawDraft();
            render();
            notice('Conversation was removed on the shared server. Its local draft is retained in this window.');
        }
        if (frame.type === 'catalog_changed' || frame.type === 'thread_created' || frame.type === 'thread_deleted' || frame.type === 'thread_updated') {
            emit({ kind: 'refresh' });
            if (d.id === active && frame.type === 'thread_updated') {
                thread = { ...thread, ...d };
                modelDraw();
            }
        }
        if (frame.type === 'thread_generating' && d.id === active) {
            thread = { ...thread, isGenerating: !!d.isGenerating };
            scheduleRender();
            return;
        }
        if (['generation_completed', 'generation_stopped', 'generation_error'].includes(frame.type) && id === active) {
            if (thread) thread.isGenerating = false;
            resnapshot();
            if (frame.type !== 'generation_completed') { notice(frame.type === 'generation_error' ? 'Generation failed on D-Alma. Queued messages were retained.' : 'Generation stopped. Queued messages were retained.'); draftOf().queuePaused = true; }
            status();
            return;
        }
        if (frame.type === 'message_added' || frame.type === 'message_updated') {
            const row = d.message?.parts ? d : d.message?.message ? d.message : d;
            ackPending(row);
            if (row.threadId !== active) return;
            if (frame.type === 'message_added' && store.rows.has(row.id)) return;
            if (store.upsert(row)) scheduleRender();
        } else if (d.threadId !== active) return;
        else if (frame.type === 'message_deleted') {
            store.delete(d.messageId || d.id);
            scheduleRender();
        } else if (frame.type === 'message_delta') {
            for (const delta of d.deltas || [d]) {
                const r = store.delta(delta);
                if (r === 'gap') {
                    resnapshot();
                    break;
                } else if (r === 'applied') scheduleRender();
            }
        }
    }
    async function loadSnapshot(target = active) {
        if (!target) return;
        const version = ++loadVersion;
        loading = true;
        queued = [];
        try {
            const t = await read('/api/threads/' + encodeURIComponent(target) + '?tail=' + olderCount);
            if (version !== loadVersion || target !== active) return;
            thread = t;
            store.reset(t.messages);
            for (const row of t.messages || []) ackPending(row);
            const wait = queued;
            queued = [];
            loading = false;
            // Authoritative live snapshots include streamEpoch/streamSeq. Replay only
            // marked known deltas; unmarked buffered deltas trigger another snapshot.
            for (const frame of wait) {
                if (frame.type === 'message_delta') {
                    const d = frame.data || {};
                    if (!(d.deltas || [d]).every(x => store.marks.get(x.messageId)?.known)) {
                        resnapshot();
                        continue;
                    }
                }
                applyEvent(frame);
            }
            view.update({ older: t.messagesOffset > 0 });
            modelDraw();
            render();
            void refreshUsage();
            flushQueue();
            if (changesOpen) loadChanges().catch(error);
            if (pendingTurns.has(target) && !thread.isGenerating && connected) {
                notice('Previous send not confirmed. It will not be resent automatically.');
                view.update({ recover: true });
            }
        } catch (e) {
            if (version === loadVersion) {
                loading = false;
                error(e);
            }
            throw e;
        }
    }
    function resnapshot() {
        clearTimeout(snapshotTimer);
        snapshotTimer = setTimeout(() => loadSnapshot().catch(() => {}), 180);
    }
    function connect(path, onMessage, onOpen) {
        let delay = 500;
        function start() {
            const s = socket(path);
            if (path === '/ws/threads') ws = s;
            s.addEventListener('open', () => {
                delay = 500;
                onOpen?.();
            });
            s.addEventListener('message', e => {
                try {
                    onMessage(JSON.parse(e.data));
                } catch {
                    notice('Invalid response from the server');
                }
            });
            s.addEventListener('close', () => {
                if (path === '/ws/threads') {
                    connected = false;
                    status();
                    notice(
                        pendingTurns.has(active) ? 'Connection lost. The previous send will not be repeated automatically.' : 'Connection lost; reconnecting…'
                    );
                }
                setTimeout(start, delay);
                delay = Math.min(8000, delay * 2);
            });
        }
        start();
    }
    async function openThread(id) {
        if (id === active && thread) return;
        active = id;
        skillCatalog=[];agentNames=[];view.update({slashes:[],mentions:[],skillOptions:[],slashPending:false});
        thread = null;
        olderCount = 80;
        view.update({ recover: pendingTurns.has(id), changes: [], contextUsage:null });
        store.reset([]);
        view.timeline([]);
        catalogDraw();
        drawDraft();
        render();
        drawHandoffs();
        refreshHandoffs();
        await loadSnapshot(id);
        requestAnimationFrame(() => {
            $('scroll').scrollTop = $('scroll').scrollHeight;
        });
    }
    function captureDraft() {
        const d = draftOf();
        return { id: crypto.randomUUID(), text: d.text, skills:d.skills.slice(), files: d.files.slice(),
            references: d.reviews.selected.map(r => ({ id: r.id, revision: r.revision })),
            reviewText: d.reviews.text || '', reviews: d.reviews.selected.slice() };
    }
    function clearDraft(d) {
        d.text = ''; d.skills=[]; d.files = []; d.imageSeq = 0;
        if (d.reviews.selected.length) {
            d.reviewSyncPending = true;
            d.reviews.selected = []; d.reviews.text = '';
            emit({ kind: 'reviewClear', threadId: active });
        }
        drawDraft();
    }
    async function send(retry = false, messageId = null, forceSteer = false, queuedItem = null) {
        if (!active || !thread || !connected || ws?.readyState !== 1) throw Error('Connect to the server first');
        if (pendingTurns.has(active)) throw Error('Previous send has not been confirmed; inspect the conversation first');
        const d = draftOf(), item = queuedItem || captureDraft();
        const plain=serializeSkills(item.text,item.skills);
        const outgoing = item.reviewText ? draftAppend(plain, item.reviewText) : plain;
        if(!retry&&!queuedItem&&outgoing.trim()==='/compact'&&!agentNames.includes('compact')&&!item.files.length) {
            const target=active;
            if(thread.isGenerating)throw Error('Wait for the active response before compacting');
            notice('Compacting conversation…');
            const result=await post(threadPath()+'/compact',thread.model?{model:thread.model}:{});
            if(result.success===false)throw Error(result.error||'Compaction failed');
            if(target===active){d.text='';drawDraft();notice('Conversation compacted');await loadSnapshot(target);}
            return;
        }
        const selectedSkills=mergeSkills([...new Set(Array.from(outgoing.matchAll(/<([^>\n]+)>/g),x=>x[1].trim()))].map(name=>skillCatalog.find(s=>s.name===name)).filter(Boolean),item.skills||[]).map(s=>({id:s.id,name:s.name}));
        const parts = item.files.filter(f => f.url).map(f => ({ type: 'file', url: f.url, mediaType: f.mediaType, filename: f.name, ...(f.imageNumber ? { imageNumber: f.imageNumber } : {}) }));
        if (!retry) {
            if (item.files.some(f => f.uploading)) throw Error('Wait for attachments');
            if (!outgoing.trim() && !parts.length) return;
            if (thread.isGenerating && !forceSteer && !queuedItem) {
                d.queue.push(item); d.queuePaused = false; clearDraft(d); return;
            }
            parts.push({ type: 'text', text: outgoing });
        }
        const id = crypto.randomUUID();
        const data = {
            threadId: active, model: thread.model || modelSettings.defaultModel || undefined,
            tools: d.toolMode === 'none' ? [] : ['__auto__'],
            enabledMCPServerIds: d.toolMode === 'none' ? [] : (d.mcp || (modelSettings.mcp || []).map(s => s.id)),
            userMessage: retry ? null : { role: 'user', parts },
            retryOfMessageId: retry ? messageId : null, replaceMessageId: null,
            reasoningEffort: thread.reasoningEffort || undefined,
            ...(typeof (d.fast ?? thread.fastMode) === 'boolean' ? {fastMode: d.fast ?? thread.fastMode} : {}),
            userMessageMetadata: { ...(retry ? {} : { optimisticId: id }), sentAtTimeZone: Intl.DateTimeFormat().resolvedOptions().timeZone, ...(selectedSkills.length?{slashSelectedSkills:selectedSkills}:{}) },
            fromQuickChat: false,
        };
        // Keep a queued row unless transmission reached the socket. Like
        // other pending turns, never automatically repeat an unconfirmed send.
        ws.send(JSON.stringify({ type: !retry && thread.isGenerating ? 'steer_generation' : 'generate_response', data }));
        if (!retry) {
            pendingTurns.set(active, { ...item, id });
            if (queuedItem) d.queue = d.queue.filter(q => q.id !== queuedItem.id);
            else { d.text = ''; d.skills=[]; d.files = []; d.imageSeq = 0; }
            drawDraft();
            setTimeout(() => {
                if (pendingTurns.get(data.threadId)?.id === id && active === data.threadId) {
                    notice('Send not yet confirmed by the server. Check the conversation or restore the draft.');
                    view.update({ recover: true }); resnapshot();
                }
            }, 5000);
        }
        status();
    }
    function flushQueue() {
        const d = draftOf();
        if (!active || !thread || thread.isGenerating || !connected || pendingTurns.has(active) || d.queuePaused || !d.queue.length) return;
        void send(false, null, false, d.queue[0]).catch(e=>{d.queuePaused=true;error(e);});
    }
    function queueAction(id, action) {
        const d = draftOf(), item = d.queue.find(q => q.id === id);
        if (!item) return;
        if (action === 'steer') return send(false, null, true, item);
        d.queue = d.queue.filter(q => q.id !== id);
        if (action === 'restore') {
            d.text = draftAppend(d.text, item.text);
            d.skills=mergeSkills(d.skills,item.skills);
            d.files.push(...item.files);
            d.imageSeq = Math.max(d.imageSeq || 0, ...item.files.map(f => f.imageNumber || 0));
            if (item.reviewText) {
                // Restored references carry exact original id/revision even
                // though their native selection was cleared at enqueue.
                d.reviews.selected.push(...(item.reviews || []));
                d.reviews.text = draftAppend(d.reviews.text, item.reviewText);
            }
        }
        if (action === 'remove') for (const f of item.files) if(f.preview) URL.revokeObjectURL(f.preview);
        d.queuePaused = false;
        drawDraft();
    }
    function recoverDraft() {
        const p = pendingTurns.get(active);
        if (!p) return;
        const d = draftOf();
        d.text = draftAppend(d.text, p.text);
        d.skills=mergeSkills(d.skills,p.skills);
        d.files.push(...p.files);
        d.imageSeq = Math.max(d.imageSeq || 0, ...p.files.map(f => f.imageNumber || 0));
        if (p.reviewText && !d.reviews.text) { d.reviews.text = p.reviewText; d.reviews.selected = p.reviews || []; }
        pendingTurns.delete(active);
        drawDraft();
        view.update({ recover: false });
        notice('Draft restored. Verify the server did not already receive the prior message before sending again.');
    }
    async function loadChanges() {
        if (!active) return;
        const id = active,
            reply = await read(threadPath() + '/file-writes');
        if (id !== active) return;
        const changes = (reply.fileWrites || []).map(fileChange).filter(Boolean);
        view.update({ changes, changesOpen });
    }
    const handoffs = { approvals: '/api/handoff/tool-approvals', questions: '/api/handoff/user-questions' };
    async function reloadHandoff(kind) {
        const list = await read(handoffs[kind]);
        activeRequests.set(kind, Array.isArray(list) ? list : []);
        drawHandoffs();
    }
    function refreshHandoffs() {
        for (const k of Object.keys(handoffs)) reloadHandoff(k).catch(() => {});
    }
    function drawHandoffs() {
        view.update({
            approvals: (activeRequests.get('approvals') || []).filter(r => r.threadId === active),
            questions: (activeRequests.get('questions') || []).filter(r => r.threadId === active),
        });
        snapshotState();
    }
    async function respond(kind, requestId, response) {
        await post(handoffs[kind], { requestId, response });
        await reloadHandoff(kind);
    }
    const mailbox = AlmaMailbox.inbox(async m => {
        emit({ kind: 'stage', value: 'bridge-received' });
        let ok = false;
        try {
            if (m.kind === 'open') {
                await openThread(m.threadId);
                ok = true;
            } else if (m.threadId === active && m.kind === 'draft' && typeof m.value === 'string') {
                updateDraft(draftAppend(draftOf().text, m.value));
                ok = true;
            } else if (m.threadId === active && m.kind === 'image') {
                const v = JSON.parse(m.value),
                    bytes = Uint8Array.from(atob(v.Base64), c => c.charCodeAt(0));
                await upload(new Blob([bytes], { type: v.MediaType }), v.Name, m.threadId);
                ok = true;
            }
        } catch (e) {
            error(e);
        } finally {
            mailbox.ack({ kind: 'ack', id: m.id, ok });
            emit({ kind: 'stage', value: 'bridge-ack' });
        }
    }, emit);
    AlmaBridge.listen = m => {
        if (m.kind === 'catalog') {
            catalog = m;
            if (active && !(m.threads || []).some(t => t.id === active)) {
                active = ''; thread = null; loadVersion++; loading = false; queued = [];
                modelSettings.permission = ''; skillCatalog=[];agentNames=[];view.update({slashes:[],mentions:[],skillOptions:[],slashPending:false,contextUsage:null});store.reset([]); view.timeline([]); drawDraft(); modelDraw(); drawHandoffs();
            }
            catalogDraw();
        } else if (m.kind === 'capabilities' && (!m.threadId || m.threadId === active)) {
            modelSettings = m; modelDraw(); snapshotState();
        } else if (m.kind === 'mentionResults' && m.requestId === mentionRequest) {
            view.update({mentions:m.files || []}); snapshotState();
        } else if (m.kind === 'slashResults' && m.requestId === slashRequest) {
            skillCatalog = m.skills || []; agentNames=m.agentNames||[]; view.update({slashes:m.items||[],skillOptions:skillCatalog,slashPending:false}); snapshotState();
        } else if (m.kind === 'active') {
            catalog.active = m.id;
            catalog.project = m.project;
            catalogDraw();
        } else if (m.kind === 'reviews' && typeof m.threadId === 'string') {
            const d = draftOf(m.threadId);
            d.reviewSyncPending = false;
            d.reviews = { count: m.count || 0, selected: Array.isArray(m.selected) ? m.selected : [], text: typeof m.text === 'string' ? m.text : '' };
            if (m.threadId === active) drawDraft();
        } else if (m.kind === 'bridge') mailbox.receive(m.payload);
        else if (m.kind === 'offline') notice('Start a compatible Alma or D-Alma server, then refresh.');
        else if (test && m.kind === 'testProbe') {
            snapshotState();
        } else if (test && m.kind === 'testClick') {
            const target = m.target;
            if (target === 'replyReferenceGroup') {
                const group=[...$('messages').querySelectorAll('.tools-group')].find(g=>g.querySelector('.activity-title')?.textContent==='shell');
                if(group && !group.open) group.querySelector('summary').click();
            } else if (target === 'replyReference') [...$('messages').querySelectorAll('.filelink')].find(b=>b.textContent===m.value && b.checkVisibility())?.click();
            else if (target === 'link') [...$('messages').querySelectorAll('.filelink')].find(b => b.textContent.endsWith(':2'))?.click();
            else if (target === 'changes') {
                if (!$('changeButton')) $('moreButton').click();
                setTimeout(() => $('changeButton')?.click(), 50);
            } else if (target === 'recorded') $('changes').querySelector('button')?.click();
            else if (target === 'send') $('send').click();
            else if (target === 'history') $('historyButton').click();
            else if (target === 'historyThread') [...document.querySelectorAll('.history-open')].find(n=>n.dataset.threadId===m.value)?.click();
            else if (target === 'newChat') $('new').click();
            else if (target === 'nativeComments') { $('moreButton').click();setTimeout(()=>$('nativeComments')?.click(),70); }
            else if (target === 'modelSearch') {const el=$('modelPopup')?.querySelector('input');if(el){el.value=m.value;el.dispatchEvent(new InputEvent('input',{bubbles:true}));}}
            else if (target === 'favorite') [...document.querySelectorAll('.model-star')].find(x=>x.getAttribute('aria-label')==='Favorite '+m.value)?.click();
            else if (target === 'toolFixture') {
                const group=[...document.querySelectorAll('.tools-group')].findLast(g=>g.querySelector('summary') && [...g.querySelectorAll('.activity-title')].some(x=>x.textContent==='mcp__tracker__lookup'));
                if (group) {
                    const row=group.querySelectorAll('.activity-row')[Number(m.index)||0];
                    if((m.value==='open' && group.open)||(m.value==='close' && !group.open)) return;
                    const el=['open','close'].includes(m.value)?group.querySelector(':scope > summary'):m.value==='row'?row?.querySelector('summary'): [...(row?.querySelectorAll('button')||[])].find(b=>b.getAttribute('aria-label')===m.value||b.textContent===m.value);
                    if(el){el.click();(['open','close'].includes(m.value)?group:row)?.scrollIntoView({block:'center'});}
                }
            }
            else if (target === 'toolsMenu') $('composerAdd')?.click();
            else if (target === 'popupScroll') {const el=$(m.value);if(el){const owner=[el,...el.querySelectorAll('.model-results,.reasoning-levels,.attachment-list')].find(c=>c.scrollHeight>c.clientHeight+2);owner?.scrollTo(0,owner.scrollHeight);}}
            else if (target === 'popupClick') {const el=$(m.popup);const target=[...(el?.querySelectorAll('button,input[type=checkbox]')||[])].find(e=>(e.getAttribute('aria-label')||e.textContent||e.closest('label')?.textContent)===m.value);if(target){const r=target.getBoundingClientRect(),hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);if(hit&&target.contains(hit))target.click();}}
            else if (target === 'popupReveal') {const el=$(m.popup);[...(el?.querySelectorAll('button,input[type=checkbox]')||[])].find(e=>(e.getAttribute('aria-label')||e.textContent||e.closest('label')?.textContent)===m.value)?.scrollIntoView({block:'nearest'});}
            else if (target === 'draftEscape') $('draft').dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true,cancelable:true}));
            else if (target === 'draftKey') $('draft').dispatchEvent(new KeyboardEvent('keydown',{key:m.value,ctrlKey:!!m.ctrl,shiftKey:!!m.shift,bubbles:true,cancelable:true}));
            else if(target==='draftType'){const el=$('draft');el.setRangeText(m.value,el.selectionStart,el.selectionEnd,'end');el.dispatchEvent(new InputEvent('input',{inputType:'insertText',data:m.value,bubbles:true}));}
            else if(target==='copyDraft'){const el=$('draft'),dt=new DataTransfer();el.select();el.dispatchEvent(new ClipboardEvent('copy',{clipboardData:dt,bubbles:true,cancelable:true}));testClipboard=dt.getData('text/plain');}
            else if(target==='pasteDraft'){const el=$('draft'),dt=new DataTransfer();dt.setData('text/plain',m.value);el.dispatchEvent(new ClipboardEvent('paste',{clipboardData:dt,bubbles:true,cancelable:true}));}
            else if(target==='skillChip') [...document.querySelectorAll('.skill-chip')].find(e=>e.getAttribute('aria-label')==='Remove skill '+m.value)?.click();
            else if(target==='draftStart') $('draft').setSelectionRange(0,0);
            else if (target === 'popupEscape') {const el=$(m.value);el?.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true,cancelable:true}));}
            else if (target === 'permission') [...document.querySelectorAll('.composer-more button')].find(x=>x.textContent===m.value)?.click();
            else if (target === 'modelOpen') $('modelButton').click();
            else if (target === 'modelDone') $('modelSearch')?.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true,cancelable:true}));
            else if (target === 'modelKey') $('modelSearch')?.dispatchEvent(new KeyboardEvent('keydown',{key:m.value,bubbles:true,cancelable:true}));
            else if (target === 'modelGroup') [...document.querySelectorAll('[data-model-group]')].find(x=>x.dataset.modelGroup===m.value)?.click();
            else if (target === 'modelOutside') $('draft').dispatchEvent(new PointerEvent('pointerdown',{bubbles:true}));
            else if (target === 'effortOpen') $('effortButton')?.click();
            else if (target === 'fast') document.querySelector('.reasoning-fast')?.click();
            else if (target === 'copySession') $('copySession').click();
            else if (target === 'reviewPick') $('reviewChip')?.click();
            else if (target === 'reviewClear') $('reviewClear')?.click();
            else if (target === 'setDraft') {
                const input = $('draft');
                input.value = String(m.value || '');
                input.focus();
                input.setSelectionRange(input.value.length,input.value.length);
                input.dispatchEvent(new InputEvent('input', { bubbles: true }));
            } else if (target === 'attachmentMore') $('attachmentMore')?.click();
            else if (target === 'previewHidden') document.querySelectorAll('.attachment-list-open')[2]?.click();
            else if (target === 'previewVisible') document.querySelector('.attachment-open')?.click();
            else if (target === 'previewEscape')
                $('attachmentPreviewClose')?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
            else if (target === 'removeHidden') [...document.querySelectorAll('.attachment-list-remove')].at(-1)?.click();
            else if (target === 'allow') $('handoffs').querySelector('button')?.click();
            else if (target === 'latest') $('jumpLatest').click();
            else if (target === 'question') {
                const card = $('handoffs').querySelector('.card');
                card?.querySelector('input[type=radio]')?.click();
                card?.querySelector('button')?.click();
            } else if (target === 'composition') {
                const input = $('draft');
                input.dispatchEvent(new CompositionEvent('compositionstart', { bubbles: true }));
                input.value = draftAppend(input.value, '中文输入测试');
                input.dispatchEvent(new InputEvent('input', { bubbles: true, data: '中文输入测试', isComposing: true }));
                input.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'Enter', cancelable: true }));
                input.dispatchEvent(new CompositionEvent('compositionend', { bubbles: true }));
            } else if (target === 'quote') {
                const text = [...$('messages').querySelectorAll('.assistant .markdown p')].find(n => n.textContent === 'Use the existing shared type.');
                if (text) {
                    const r = document.createRange();
                    r.selectNodeContents(text);
                    window.getSelection().removeAllRanges();
                    window.getSelection().addRange(r);
                    document.dispatchEvent(new Event('selectionchange'));
                    setTimeout(() => $('quote').click(), 60);
                }
            } else if (target === 'pasteFile') {
                const dt = new DataTransfer();
                dt.items.add(new File(['fixture notes'], 'review notes.txt', { type: 'text/plain' }));
                $('draft').dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
            } else if (target === 'dropImage') {
                const bytes = Uint8Array.from(atob(m.value), c => c.charCodeAt(0)),
                    dt = new DataTransfer();
                dt.items.add(new File([bytes], 'dropped.png', { type: 'image/png' }));
                document.body.dispatchEvent(new DragEvent('drop', { dataTransfer: dt, bubbles: true, cancelable: true }));
            } else if (target === 'model' || target === 'effort') {
                const choice = [...document.querySelectorAll('[data-' + target + '-id]')].find(n => n.dataset[target+'Id'] === m.value);
                choice?.click();
            }
            snapshotState();
        }
    };
    // Solid view actions. The protocol controller owns Alma IDs/drafts/events;
    // presentation components do not know about the REST / WS transport.
    const act =
        fn =>
        (...args) =>
            Promise.resolve()
                .then(() => fn(...args))
                .catch(error);
    view = mountView({
        refresh: () => {
            emit({ kind: 'refresh' });
            resnapshot();
            refreshHandoffs();
        },
        copySession: () => emit({ kind: 'copySession', threadId: active }),
        copy: value=>emit({kind:'copyText',threadId:active,value}),
        reviewPick: () => emit({ kind: 'reviewPick', threadId: active }),
        reviewClear: () => {
            draftOf().reviewSyncPending = true;
            status();
            emit({ kind: 'reviewClear', threadId: active });
        },
        openComments: () => emit({ kind: 'openComments' }),
        open: id => {
            if (id) emit({ kind: 'open', id });
        },
        newThread: () => emit({ kind: 'new' }),
        rename: id=>emit({kind:'rename',id}),
        deleteThread: id=>emit({kind:'delete',id}),
        edit: updateDraft,
        editSkills,
        send: act(steer => send(false, null, !!steer)),
        queueAction: act(queueAction),
        favorite: id => emit({kind:'favorite',id}),
        refreshModels: act(async()=>{const r=await read('/api/models');models=r.data||[];modelDraw();emit({kind:'refreshCapabilities'});}),
        permission: mode => emit({kind:'permission',mode,threadId:active}),
        toolMode: mode => {draftOf().toolMode=mode; modelDraw();},
        toggleMcp: id => {const d=draftOf(),v=d.mcp || (modelSettings.mcp||[]).map(s=>s.id); d.mcp=v.includes(id)?v.filter(x=>x!==id):[...v,id]; modelDraw();},
        fast: act(async()=>{if(!active)return; const v=!(draftOf().fast ?? thread?.fastMode); await post(threadPath(),{fastMode:v},'PUT');draftOf().fast=v;await loadSnapshot();}),
        mention: query => {clearTimeout(mentionTimer);mentionRequest=crypto.randomUUID();view.update({mentions:[]});mentionTimer=setTimeout(()=>emit({kind:'mention',requestId:mentionRequest,query}),120);},
        slash: query => {clearTimeout(slashTimer);slashRequest=crypto.randomUUID();view.update({slashes:[],slashPending:true});slashTimer=setTimeout(()=>emit({kind:'slash',requestId:slashRequest,query}),120);},
        retry: act(id => send(true, id)),
        recover: recoverDraft,
        stop: act(() => {
            if (!connected) throw Error('Not connected');
            draftOf().queuePaused = true;
            ws.send(JSON.stringify({ type: 'stop_generation', data: { threadId: active } }));
        }),
        model: act(async id => {
            if (active && id) {
                await post(threadPath(), { model: id }, 'PUT');
                await loadSnapshot();
            }
        }),
        effort: act(async value => {
            if (active) {
                await post(threadPath(), { reasoningEffort: value || null }, 'PUT');
                await loadSnapshot();
            }
        }),
        older: act(async () => {
            const sc = $('scroll'),
                prev = sc.scrollHeight;
            olderCount = Math.min(2000, olderCount + 80);
            await loadSnapshot();
            requestAnimationFrame(() => {
                sc.scrollTop = sc.scrollHeight - prev;
            });
        }),
        changes: act(async () => {
            changesOpen = !changesOpen;
            view.update({ changesOpen });
            if (changesOpen) await loadChanges();
        }),
        upload: (f, options) => upload(f, f.name, active, options).catch(error),
        removeAttachment: f => {
            const d = draftOf();
            const item = d.files.find(x => x.id === f.id);
            d.files = d.files.filter(x => x.id !== f.id);
            if (item?.imageNumber) d.text = removeImageTokenText(d.text, imageToken(item.imageNumber));
            if (item?.preview) URL.revokeObjectURL(item.preview);
            drawDraft();
        },
        file: nativeLink,
        imageURL,
        approve: act((id, action, reason) => respond('approvals', id, { action, ...(reason?{reason}:{}) })),
        answer: act((id, action, answers) => respond('questions', id, { action, answers })),
        quote: () => {
            if (selectedText)
                updateDraft(
                    draftAppend(
                        draftOf().text,
                        selectedText
                            .split('\n')
                            .map(l => '> ' + l)
                            .join('\n')
                    )
                );
            selectedText = '';
            view.update({ quotation: '' });
            $('draft').focus();
        },
        selection: text => {
            selectedText = text;
            view.update({ quotation: text });
        },
    });
    document.body.addEventListener('dragover', e => {
        if (e.dataTransfer.types.includes('Files')) {
            e.preventDefault();
            document.body.classList.add('dragging');
        }
    });
    document.body.addEventListener('dragleave', () => document.body.classList.remove('dragging'));
    document.body.addEventListener('drop', e => {
        if (e.dataTransfer.files.length) {
            e.preventDefault();
            const target = active;
            for (const f of e.dataTransfer.files) upload(f, f.name, target).catch(error);
        }
        document.body.classList.remove('dragging');
    });
    document.addEventListener('selectionchange', () => {
        const s = window.getSelection(),
            messages = $('messages');
        selectedText = s && messages.contains(s.anchorNode) && messages.contains(s.focusNode) ? s.toString().slice(0, 20000) : '';
        view.update({ quotation: selectedText });
    });
    addEventListener('error', () => emit({ kind: 'stage', value: 'script-error' }));
    addEventListener('unhandledrejection', () => emit({ kind: 'stage', value: 'promise-rejection' }));
    emit({ kind: 'stage', value: 'document-loaded' });
    emit({ kind: 'ready' });
    read('/api/models')
        .then(r => {
            models = r.data || [];
            modelDraw();
        })
        .catch(error);
    connect(
        '/ws/threads',
        frame => {
            if (loading) {
                if (queued.length < 512) queued.push(frame);
                else resnapshot();
            } else applyEvent(frame);
        },
        () => {
            connected = true;
            notice('');
            status();
            if (active) resnapshot();
            emit({ kind: 'refresh' });
        }
    );
    for (const [kind, route] of Object.entries(handoffs))
        connect(
            route.replace('/api/', '/ws/'),
            () => reloadHandoff(kind).catch(() => {}),
            () => reloadHandoff(kind).catch(() => {})
        );
}
