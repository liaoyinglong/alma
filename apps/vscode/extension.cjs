const vscode = require('vscode');
const fs = require('node:fs/promises');
const path = require('node:path');
const crypto = require('node:crypto');
const http = require('node:http');
const { execFile } = require('node:child_process');
const { promisify } = require('node:util');
const { HostTransport } = require('./transport.cjs');
const { directHTML } = require('./direct.cjs');
const { retry } = require('./bridge-mailbox.js');
const {jiraUrl}=require('./link-reference.cjs');
const jiraBase=()=>vscode.workspace.getConfiguration('alma').get('jiraBaseUrl','');
const { splitLocation, contained } = require('./review.cjs');
const { Reviews } = require('./native-review.cjs');
const { canonical, bindWorkspace, threadEvent, offeredSkills } = require('./workspace-scope.cjs');
const { slashCatalog } = require('./slash-catalog.cjs');
const git = promisify(execFile);
let skillPolicy;
try { skillPolicy=require('./media/lite-skill-policy.json'); } catch {
    try { skillPolicy={excluded:require('../../server-go/internal/liteprofile/excluded-skills.json'),optional:require('../../server-go/internal/liteprofile/optional-skills.json')}; } catch {}
}
function configuredPort() {
    const p = vscode.workspace.getConfiguration('alma').get('port', 23001);
    if (!Number.isInteger(p) || p < 1024 || p > 65535) throw Error('Invalid D-Alma port');
    return p;
}
function request(method, route, body) {
    return new Promise((resolve, reject) => {
        const data = body === undefined ? undefined : JSON.stringify(body);
        const r = http.request(
            {
                hostname: '127.0.0.1',
                port: configuredPort(),
                path: route,
                method,
                headers: data ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(data) } : {},
            },
            res => {
                let bytes = 0;
                const chunks = [];
                res.on('data', b => {
                    bytes += b.length;
                    if (bytes > 32 * 1024 * 1024) {
                        res.destroy(Error('Response too large'));
                        return;
                    }
                    chunks.push(b);
                });
                res.on('end', () => {
                    try {
                        const payload=Buffer.concat(chunks).toString();
                        const j = payload ? JSON.parse(payload) : {};
                        if (res.statusCode >= 400) reject(Error(j.error?.message || j.error || 'D-Alma HTTP ' + res.statusCode));
                        else resolve(j);
                    } catch (e) {
                        reject(e);
                    }
                });
                res.on('error', reject);
            }
        );
        r.setTimeout(10000, () => r.destroy(Error('D-Alma server unavailable')));
        r.on('error', reject);
        r.end(data);
    });
}
const localFolders = () => (vscode.env.remoteName ? [] : (vscode.workspace.workspaceFolders || []).filter(w => w.uri.scheme === 'file'));
const text = s => String(s ?? '');
class Chat {
    constructor(context) {
        this.context = context;
        this.projects = [];
        this.threads = [];
        this.active = '';
        this.project = '';
        this.waiters = new Map();
        this.ready = false;
        this.transport = null;
        this.refreshTimer = null;
        this.stages = [];
        this.workspaceRoot = '';
        this.workspaceName = '';
        this.refreshSeq = 0;
        this.opening = false;
        this.handoffIDs = new Map();
        this.modelSettings = {};
    }
    async resolveWebviewView(view) {
        this.view = view;
        view.webview.options = { enableScripts: true, localResourceRoots: [vscode.Uri.file(this.context.extensionPath)] };
        view.onDidDispose(() => {
            clearInterval(this.refreshTimer);
            this.transport?.dispose();
            this.view = null;
            this.ready = false;
            for (const w of this.waiters.values()) w(false);
            this.waiters.clear();
        });
        view.webview.onDidReceiveMessage(m => this.receive(m).catch(e => vscode.window.showErrorMessage('D-Alma: ' + e.message)));
        try {
            const dir = this.context.extensionPath;
            await fs.access(path.join(dir, 'media', 'chat.js'));
            this.transport = new HostTransport(configuredPort(), m => this.tell(m), this.transportPolicy());
            view.webview.html = directHTML(
                view.webview,
                dir,
                p => view.webview.asWebviewUri(vscode.Uri.file(p)).toString(),
                this.context.extensionMode === vscode.ExtensionMode.Test, !!jiraUrl(jiraBase(),"TEST-1")
            );
            const refresh = () => this.refresh().catch(() => this.tell({ kind: 'offline' }));
            view.onDidChangeVisibility(() => {
                if (view.visible) void refresh();
            });
            this.refreshTimer = setInterval(() => {
                if (view.visible) void refresh();
            }, 15000);
            await refresh();
        } catch (e) {
            view.webview.html =
                '<p style="font:13px sans-serif">D-Alma Webview assets or server are unavailable. Start a compatible Alma or D-Alma server, then use the build/install instructions in the extension README.</p>';
            vscode.window.showErrorMessage('D-Alma: ' + e.message);
        }
    }
    tell(m) {
        return this.view?.webview.postMessage(m);
    }
    async currentFolder() {
        const folders = localFolders();
        if (!folders.length) return null;
        const uri = vscode.window.activeTextEditor?.document.uri;
        const editor = uri?.scheme === 'file' ? vscode.workspace.getWorkspaceFolder(uri) : null;
        if (editor && folders.some(f => f.uri.toString() === editor.uri.toString())) return editor;
        // Webview/diff focus has no ordinary file; retain its current root only
        // if it is still one of this window's opened workspace folders.
        for (const f of folders) if (await canonical(f.uri.fsPath) === this.workspaceRoot) return f;
        return folders[0];
    }
    owns(id) { return typeof id === 'string' && this.threads.some(t => t.id === id); }
    transportPolicy() {
        return {
            request: (route, method, body) => {
                const p = decodeURIComponent(route.split('?')[0]);
                const m = p.match(/^\/api\/threads\/([^/]+)/);
                if (m && !this.owns(m[1])) return false;
                if (p === '/api/threads') return false; // global index is host-only
                if (method === 'POST' && p.startsWith('/api/handoff/')) {
                    const id = JSON.parse(body.toString()).requestId;
                    return this.handoffIDs.get(id) === this.active && this.owns(this.active);
                }
                return true;
            },
            response: (route, value) => {
                if (/^\/api\/handoff\/(tool-approvals|user-questions)$/.test(route.split('?')[0])) {
                    const rows = Array.isArray(value) ? value.filter(r => this.owns(r.threadId)) : [];
                    for (const r of rows) this.handoffIDs.set(r.requestId, r.threadId);
                    return rows;
                }
                return value;
            },
            event: (route, raw) => {
                if (route !== '/ws/threads') return JSON.stringify({ type: 'changed' });
                const frame = threadEvent(JSON.parse(raw), id => this.owns(id), new Set(this.projects.map(p => p.id)));
                return frame ? JSON.stringify(frame) : null;
            },
            send: raw => {
                const frame = JSON.parse(raw);
                return ['generate_response', 'steer_generation', 'stop_generation'].includes(frame.type) &&
                    frame.data?.threadId === this.active && this.owns(this.active);
            },
        };
    }
    async refresh() {
        // A server thread_created/update event can race the initiating REST
        // mutation. Await the newest index, not an obsolete request that
        // deliberately discarded its results. Auto-open happens afterwards
        // so a migration event during open cannot wait on itself.
        let task = this.refreshIndex();
        this.latestRefresh = task;
        for (;;) {
            try { await task; } catch (e) { if (task === this.latestRefresh) throw e; }
            if (task === this.latestRefresh) break;
            task = this.latestRefresh;
        }
        if (this.ready && this.view?.visible && !this.active && this.threads.length && !this.opening) {
            await this.open(this.threads[0].id);
        }
    }
    async refreshIndex() {
        const seq = ++this.refreshSeq;
        const folder = await this.currentFolder();
        const root = folder ? await canonical(folder.uri.fsPath) : '';
        if (seq !== this.refreshSeq) return;
        // Clear a different workspace before doing network I/O, never keep
        // showing an old project's history on an unsuccessful refresh.
        if (root !== this.workspaceRoot) {
            this.workspaceRoot = root;
            this.workspaceName = folder?.name || '';
            this.active = ''; this.project = ''; this.projects = []; this.threads = [];
            this.handoffIDs.clear();
            await this.onActive?.();
            this.sendCatalog();
        }
        if (!root) { this.sendCatalog(); return; }
        const [projects, threads] = await Promise.all([request('GET', '/api/workspaces?includeWorktrees=true'), request('GET', '/api/threads?fields=list')]);
        const scoped = await bindWorkspace(root, Array.isArray(projects) ? projects : [], Array.isArray(threads) ? threads : []);
        if (seq !== this.refreshSeq || root !== this.workspaceRoot) return;
        this.projects = scoped.projects;
        this.threads = scoped.threads;
        this.project = scoped.projects[0]?.id || '';
        if (this.active && !this.owns(this.active)) {
            this.active = '';
            await this.onActive?.();
        }
        this.sendCatalog();
    }
    sendCatalog() {
        this.tell({
            kind: 'catalog', workspaceName: this.workspaceName, workspaceReady: !!this.workspaceRoot,
            threads: this.threads.map(t => ({ id: t.id, title: t.title, busy: !!t.isGenerating, updatedAt: t.updatedAt })),
            project: this.project, active: this.active, remote: !!vscode.env.remoteName,
        });
    }
    async capabilities(id = this.active) {
        const [settings, mcp, grants] = await Promise.all([
            request('GET', '/api/settings').catch(() => null),
            request('GET', '/api/mcp-servers').catch(() => null),
            id && this.owns(id) ? request('GET', '/api/handoff/tool-approvals/grants?threadId=' + encodeURIComponent(id)).catch(() => null) : null
        ]);
        if (id !== this.active) return;
        this.modelSettings = { favorites: Array.isArray(settings?.favoriteModels) ? settings.favoriteModels.filter(v => typeof v === 'string') : [], defaultModel: typeof settings?.chat?.defaultModel === 'string' ? settings.chat.defaultModel : '' };
        this.tell({ kind: 'capabilities', threadId: id, ...this.modelSettings,
            mcp: Array.isArray(mcp) ? mcp.filter(s => s.enabled).map(s => ({ id: s.id, title: s.name || s.id })) : [],
            permission: grants?.modes && grants.asks ? (grants.modes[id] || grants.defaultMode || 'ask') : '',
        });
    }
    async ensureProject(expectedRoot='') {
        await this.refresh();
        const root = this.workspaceRoot;
        if (expectedRoot && expectedRoot !== root) throw Error('Switch to the original VS Code workspace first');
        if (!root) throw Error('Open a local VS Code workspace first');
        if (this.project) return this.project;
        const folder = await this.currentFolder();
        if (!folder || await canonical(folder.uri.fsPath) !== root) throw Error('VS Code workspace changed');
        try { await request('POST', '/api/workspaces', { path: await fs.realpath(folder.uri.fsPath), name: folder.name }); }
        catch(e) { await this.refresh(); if(!this.project || root!==this.workspaceRoot)throw e; }
        await this.refresh();
        if (!this.project || root !== this.workspaceRoot) throw Error('Could not bind the current VS Code workspace');
        return this.project;
    }
    async newChat(expectedRoot='') {
        const project = await this.ensureProject(expectedRoot);
        await this.capabilities();
        if(expectedRoot&&expectedRoot!==this.workspaceRoot)throw Error('Switch to the original VS Code workspace first');
        const t = await request('POST', '/api/threads', { title: 'New Chat', workspaceId: project, ...(this.modelSettings.defaultModel ? { model: this.modelSettings.defaultModel } : {}) });
        await this.refresh();
        if (!this.owns(t.id)) throw Error('VS Code workspace changed');
        await this.open(t.id);
    }
    async ensureInputChat(expectedRoot='') {
        if (expectedRoot) {
            const f=await this.currentFolder();
            if(!f||await canonical(f.uri.fsPath)!==expectedRoot)throw Error('Select the review editor in its original workspace first');
        }
        if (!this.view?.visible) await vscode.commands.executeCommand('alma.chat.focus');
        const deadline=Date.now()+10000;
        while ((!this.view?.visible||!this.ready||this.opening) && Date.now()<deadline) await new Promise(r=>setTimeout(r,100));
        if (!this.ready || !this.view?.visible) throw Error('Open the D-Alma chat view and try again');
        await this.refresh();
        if(expectedRoot&&expectedRoot!==this.workspaceRoot)throw Error('Switch to the original VS Code workspace first');
        if (!this.active) await this.newChat(expectedRoot);
        if (!this.owns(this.active) || expectedRoot&&expectedRoot!==this.workspaceRoot) throw Error('Open a local workspace chat first');
    }
    async openComments() {
        const commands = new Set(await vscode.commands.getCommands(false));
        for (const id of ['workbench.action.focusCommentsPanel', 'workbench.panel.comments.focus', 'workbench.action.comments.focus']) {
            if (!commands.has(id)) continue;
            try { await vscode.commands.executeCommand(id); return; } catch { /* older host: use next supported command */ }
        }
        // The native review QuickPick is still available, without depending
        // on an internal command that may not exist in this VS Code build.
        if (this.active) await this.reviews?.pick();
        else void vscode.window.showInformationMessage('Open a chat before selecting native review comments.');
    }
    async searchFiles(query, requestId) {
        const root = this.workspaceRoot;
        if (!root) return;
        const folder = await this.currentFolder();
        if (!folder || await canonical(folder.uri.fsPath) !== root) return;
        const files = await vscode.workspace.findFiles(new vscode.RelativePattern(folder, '**/*'), '**/{.git,node_modules,dist,build}/**', 5000);
        if (root !== this.workspaceRoot) return;
        const q = String(query || '').toLowerCase();
        const candidates = files.map(f => ({ path: f.fsPath, name: path.relative(folder.uri.fsPath, f.fsPath).split(path.sep).join('/') })).filter(f => f.name.toLowerCase().includes(q)).slice(0, 80);
        const found = (await Promise.all(candidates.map(async f => {
            const real=await fs.realpath(f.path).catch(()=>null);
            return real && contained(root, await canonical(real)) ? {...f,path:real} : null;
        }))).filter(Boolean).slice(0,30);
        if(root!==this.workspaceRoot)return;
        this.tell({ kind: 'mentionResults', requestId, files: found });
    }
    async searchCommands(query, requestId) {
        const id=this.active, root=this.workspaceRoot;
        if (!this.owns(id)||!root) return;
        const folder=await this.currentFolder();
        if (!folder || await canonical(folder.uri.fsPath)!==root) return;
        const provider=String(this.threads.find(t=>t.id===id)?.model||'').split(':')[0];
        const [skillReply,prompts,agent]=await Promise.all([
            request('GET','/api/skills?workspacePath='+encodeURIComponent(await fs.realpath(folder.uri.fsPath))).catch(()=>null),
            request('GET','/api/prompts').catch(()=>[]),
            provider?request('GET','/api/threads/'+encodeURIComponent(id)+'/providers/'+encodeURIComponent(provider)+'/acp-commands').catch(()=>null):null
        ]);
        if(id!==this.active || root!==this.workspaceRoot)return;
        const catalog=slashCatalog(offeredSkills(skillReply?.skills,skillPolicy),Array.isArray(prompts)?prompts:[],Array.isArray(agent?.commands)?agent.commands:[],query);
        this.tell({kind:'slashResults',requestId,...catalog});
    }
    async receive(m) {
        if (!m || typeof m !== 'object') return;
        switch (m.kind) {
            case 'transport':
                this.transport?.receive(m);
                break;
            case 'refresh':
                await this.refresh();
                break;
            case 'open':
                await this.refresh();
                if (this.owns(m.id)) await this.open(m.id);
                break;
            case 'new':
                await this.newChat();
                break;
            case 'rename': {
                if (!this.owns(m.id)) break;
                const t=this.threads.find(t=>t.id===m.id);
                const title=await vscode.window.showInputBox({title:'Rename conversation',value:t.title||'',validateInput:v=>v.trim()?'':'Enter a title'});
                if (title?.trim() && this.owns(m.id)) {await request('PUT','/api/threads/'+encodeURIComponent(m.id),{title:title.trim()});await this.refresh();}
                break;
            }
            case 'delete': {
                if (!this.owns(m.id)) break;
                const t=this.threads.find(t=>t.id===m.id);
                const action=await vscode.window.showWarningMessage('Delete "'+t.title+'" from the shared server?',{modal:true},'Delete');
                if(action==='Delete'&&this.owns(m.id)){await request('DELETE','/api/threads/'+encodeURIComponent(m.id));await this.refresh();}
                break;
            }
            case 'refreshCapabilities':
                await this.capabilities();
                break;
            case 'favorite': {
                if (!this.owns(this.active) || typeof m.id !== 'string' || m.id.length > 1024) break;
                await this.capabilities();
                const values = this.modelSettings.favorites || [];
                const favorites = values.includes(m.id) ? values.filter(v => v !== m.id) : [...values, m.id];
                await request('PUT', '/api/settings', { favoriteModels: favorites });
                await this.capabilities();
                break;
            }
            case 'permission':
                if (this.owns(m.threadId) && m.threadId === this.active && ['ask', 'auto', 'bypass'].includes(m.mode)) {
                    await request('PUT', '/api/handoff/tool-approvals/grants', { threadId: this.active, mode: m.mode });
                    await this.capabilities();
                }
                break;
            case 'slash':
                if(typeof m.requestId==='string'&&typeof m.query==='string')await this.searchCommands(m.query.slice(0,512),m.requestId);
                break;
            case 'mention':
                if (typeof m.requestId === 'string' && typeof m.query === 'string') await this.searchFiles(m.query.slice(0, 512), m.requestId);
                break;
            case 'copyText':
                if (m.threadId === this.active && this.owns(this.active) && typeof m.value === 'string' && m.value.length <= 200000) await vscode.env.clipboard.writeText(m.value);
                break;
            case 'copySession':
                if (m.threadId === this.active && this.active) await vscode.env.clipboard.writeText(this.active);
                break;
            case 'openComments':
                await this.openComments();
                break;
            case 'reviewPick':
                if (m.threadId === this.active) await this.reviews?.pick();
                break;
            case 'reviewClear':
                if (m.threadId === this.active) await this.reviews?.clearSelection(m.threadId);
                break;
            case 'reviewSent':
                if (typeof m.threadId === 'string') await this.reviews?.sent(m.threadId, m.references);
                break;
            case 'stage':
                if (['document-loaded', 'script-error', 'promise-rejection', 'bridge-received', 'bridge-ack'].includes(m.value)) {
                    this.stages.push(m.value);
                    if (this.stages.length > 40) this.stages.shift();
                }
                break;
            case 'ready': {
                // Restore a prior selection only once per Webview lifecycle.
                // Index first, while not yet eligible for automatic opening.
                // Otherwise refresh and ready can independently open different
                // chats during initial render or view restoration.
                const previous = this.active, view = this.view;
                this.ready = false;
                try {
                    await this.refresh();
                    if (this.view !== view) break;
                    this.ready = true;
                    const id = this.owns(previous) ? previous : this.threads[0]?.id;
                    this.active = '';
                    if (id && view?.visible) await this.open(id);
                    else await this.capabilities();
                    await this.reviews?.sync();
                } catch {
                    if (this.view === view) this.ready = true;
                    this.tell({ kind: 'offline' });
                }
                break;
            }
            case 'testState':
                if (this.context.extensionMode === vscode.ExtensionMode.Test) this.testState = m.state;
                break;
            case 'ack':
                if (typeof m.id === 'string') {
                    const resolve = this.waiters.get(m.id);
                    if (resolve) {
                        this.waiters.delete(m.id);
                        resolve(m.ok === true);
                    }
                }
                break;
            case 'toolDiff':
                if (m.threadId === this.active && typeof m.value === 'string' && m.value.length <= 2 * 1024 * 1024)
                    await openToolChange(this, JSON.parse(m.value));
                break;
            case 'file':
            case 'diff':
                if (m.threadId === this.active && this.owns(this.active) && typeof m.value === 'string' && m.value.length < 4096) {
                    if (m.kind === 'file' && m.value.startsWith('jira:')) {
                        const url=jiraUrl(jiraBase(),m.value.slice(5));
                        if (url) await this.openExternal(vscode.Uri.parse(url));
                    } else if (m.kind === 'file' && /^https?:\/\//i.test(m.value)) await this.openExternal(vscode.Uri.parse(m.value));
                    else await openLink(this, m.value, m.kind === 'diff');
                }
                break;
        }
    }
    openExternal(uri) { return vscode.env.openExternal(uri); }
    async command(kind, threadId, value) {
        if (!this.view) throw Error('Open D-Alma first');
        const view = this.view,
            id = crypto.randomUUID();
        let resolve,
            attempts = 0,
            accepted = 0;
        const outcome = new Promise(r => {
            resolve = r;
        });
        this.waiters.set(id, resolve);
        try {
            return await retry({
                outcome,
                available: () => this.view === view && view.visible && this.ready,
                send: async () => {
                    attempts++;
                    const ok = this.view === view ? await this.tell({ kind: 'bridge', payload: { id, kind, threadId, value } }) : false;
                    if (ok) accepted++;
                    return ok;
                },
            });
        } finally {
            this.waiters.delete(id);
            this.lastCommand = { kind, visible: view.visible, ready: this.ready, attempts, accepted, stages: this.stages.slice(-6) };
        }
    }
    async open(id) {
        if (!this.owns(id)) throw Error('Conversation is not in the current VS Code workspace');
        if (this.opening && this.openPromise) {
            await this.openPromise.catch(()=>{});
            if (this.active===id) return;
            if (!this.owns(id)) throw Error('VS Code workspace changed');
            return this.open(id);
        }
        if (this.active===id && this.ready) return;
        this.opening = true;
        const root = this.workspaceRoot;
        this.openPromise=(async()=>{
            if (!(await this.command('open', id, ''))) throw Error('D-Alma chat did not acknowledge selection');
            if (root !== this.workspaceRoot || !this.owns(id)) throw Error('VS Code workspace changed');
            this.active = id;
            await this.onActive?.();
            this.tell({ kind: 'active', id, project: this.project });
            await this.capabilities(id);
        })();
        try { await this.openPromise; } finally { this.opening = false; this.openPromise=null; }
    }
    async insert(value, thread = this.active) {
        if (!thread || thread !== this.active) throw Error('Select the review’s original D-Alma chat first');
        if (!this.view) throw Error('Open D-Alma first');
        if (!this.view.visible) this.view.show(true);
        if (this.active !== thread) throw Error('Selected chat changed');
        if (!(await this.command('draft', thread, value)))
            throw Error(
                'Draft not changed; select the target chat and try again' +
                    (this.context.extensionMode === vscode.ExtensionMode.Test ? ' ' + JSON.stringify(this.lastCommand) : '')
            );
    }
    async scope() {
        if (vscode.env.remoteName) throw Error('Editor file operations require local VS Code; SSH/WSL paths cannot be mapped to a compatible local server');
        const t = this.threads.find(t => t.id === this.active),
            w = this.projects.find(w => w.id === t?.workspaceId && !w.remoteHostId);
        if (!w) throw Error('The selected D-Alma chat does not belong to a local project');
        const root = await fs.realpath(w.path);
        const current=await this.currentFolder();
        if(!current || await canonical(current.uri.fsPath)!==await canonical(root))throw Error('Switch to the original VS Code workspace first');
        const editorRoots = await Promise.all(localFolders().map(f => canonical(f.uri.fsPath)));
        if (!editorRoots.includes(await canonical(root))) throw Error('Open the selected worktree as a VS Code workspace first');
        return root;
    }
}
const before = new Map();
async function resolveFile(chat, raw) {
    const root = await chat.scope(),
        loc = splitLocation(raw);
    if (!loc) throw Error('Unsupported link');
    const candidate = path.resolve(root, loc.value),
        file = await fs.realpath(candidate);
    if (!contained(root, file)) throw Error('File is outside the selected worktree');
    return { ...loc, file, root };
}
async function openLink(chat, raw, diff) {
    const loc = await resolveFile(chat, raw);
    if (diff) {
        const rel = path.relative(loc.root, loc.file).split(path.sep).join('/');
        let old;
        await git('git', ['-C', loc.root, 'rev-parse', '--verify', 'HEAD'], { timeout: 4000 });
        const exists = await git('git', ['-C', loc.root, 'ls-tree', '-z', 'HEAD', '--', rel], { timeout: 4000 });
        old = exists.stdout ? (await git('git', ['-C', loc.root, 'show', 'HEAD:' + rel], { maxBuffer: 4 * 1024 * 1024, timeout: 4000 })).stdout : '';

        const id = crypto.randomUUID();
        const uri = vscode.Uri.from({ scheme: 'alma-before', path: '/' + path.basename(loc.file), query: id });
        before.set(id, { text: old, file: loc.file, root: loc.root, side: 'before' });
        if (before.size > 64) before.delete(before.keys().next().value);
        await vscode.commands.executeCommand('vscode.diff', uri, vscode.Uri.file(loc.file), 'D-Alma: ' + rel);
        return;
    }
    const doc = await vscode.workspace.openTextDocument(vscode.Uri.file(loc.file));
    const editor = await vscode.window.showTextDocument(doc);
    const line = Math.min(doc.lineCount - 1, loc.line - 1),
        col = Math.min(doc.lineAt(line).text.length, loc.col - 1);
    const end = loc.endLine ? Math.max(line,Math.min(doc.lineCount-1,loc.endLine-1)) : line;
    const endCol = loc.endLine ? Math.min(doc.lineAt(end).text.length,loc.endCol ? loc.endCol-1 : Infinity) : col;
    editor.selection = new vscode.Selection(line, col, end, end===line?Math.max(col,endCol):endCol);
    editor.revealRange(editor.selection);
}
async function openToolChange(chat, m) {
    if (!m || typeof m.path !== 'string' || typeof m.after !== 'string' || (m.before !== null && typeof m.before !== 'string'))
        throw Error('Malformed recorded tool change');
    const root = await chat.scope(),
        loc = splitLocation(m.path);
    if (!loc) throw Error('Invalid tool file reference');
    const file = path.resolve(root, loc.value);
    if (!contained(root, file)) throw Error('Tool change outside selected worktree');
    const parent = await fs.realpath(path.dirname(file));
    if (!contained(root, parent)) throw Error('Tool change path resolves outside selected worktree');
    const label = m.excerpt ? 'excerpt' : 'recorded content';
    const make = (content, side) => {
        const id = crypto.randomUUID();
        before.set(id, { text: content, file, root, side: 'tool ' + side + ' ' + label, excerpt: !!m.excerpt });
        if (before.size > 64) before.delete(before.keys().next().value);
        return vscode.Uri.from({ scheme: 'alma-before', path: '/' + path.basename(file), query: id });
    };
    const next = make(m.after, 'after');
    if (m.before === null) {
        await vscode.window.showTextDocument(await vscode.workspace.openTextDocument(next));
        vscode.window.showInformationMessage('Only the recorded write is available; no previous content was recorded.');
        return;
    }
    await vscode.commands.executeCommand('vscode.diff', make(m.before, 'before'), next, 'D-Alma tool change (' + label + '): ' + path.relative(root, file));
}
async function selection(chat) {
    const e = vscode.window.activeTextEditor;
    if (!e) throw Error('Open an editor first');
    const root = await chat.scope(),
        uri = e.document.uri,
        old = uri.scheme === 'alma-before' ? before.get(uri.query) : null;
    if (uri.scheme !== 'file' && !old) throw Error('Select code in a local editor or D-Alma diff');
    const file = old?.file || (await fs.realpath(uri.fsPath));
    if (!contained(root, file)) throw Error('Selected file belongs to a different project');
    const sel = e.selection;
    let start = sel.start.line,
        end = sel.end.line;
    if (end > start && sel.end.character === 0) end--;
    const code = sel.isEmpty ? e.document.lineAt(start).text : e.document.getText(sel);
    return {
        threadId: chat.active,
        path: path.relative(root, file).split(path.sep).join('/'),
        line: start + 1,
        endLine: end + 1,
        code: code.slice(0, 20000),
        side: old?.side || 'current',
    };
}
function activate(ctx) {
    const chat = new Chat(ctx),
        reviews = new Reviews(ctx, chat, before);
    chat.reviews = reviews;
    chat.onActive = () => reviews.sync();
    const updateScope = () => { if (chat.view?.visible) void chat.refresh().catch(() => chat.tell({ kind: 'offline' })); };
    ctx.subscriptions.push(
        vscode.window.onDidChangeActiveTextEditor(updateScope),
        vscode.workspace.onDidChangeWorkspaceFolders(() => { updateScope(); void reviews.restore().catch(e => vscode.window.showErrorMessage('D-Alma: ' + e.message)); }),
        vscode.window.registerWebviewViewProvider('alma.chat', chat, { webviewOptions: { retainContextWhenHidden: true } }),
        vscode.workspace.registerTextDocumentContentProvider('alma-before', { provideTextDocumentContent: uri => before.get(uri.query)?.text || '' })
    );
    const cmd = (id, fn) =>
        ctx.subscriptions.push(
            vscode.commands.registerCommand(id, (...args) =>
                Promise.resolve()
                    .then(() => fn(...args))
                    .catch(e => {
                        if (ctx.extensionMode === vscode.ExtensionMode.Test) throw e;
                        void vscode.window.showErrorMessage('D-Alma: ' + e.message);
                    })
            )
        );
    cmd('alma.addSelection', async () => {
        await chat.ensureInputChat();
        const c = await selection(chat);
        await chat.insert(c.path + ':' + c.line + '-' + c.endLine + ' (' + c.side + ')\n\n' + c.code);
    });
    cmd('alma.addFile', async uri => {
        uri = uri || vscode.window.activeTextEditor?.document.uri;
        await chat.ensureInputChat();
        if (!uri || uri.scheme !== 'file') throw Error('Select a local file');
        const loc = await resolveFile(chat, uri.fsPath);
        const mt = { '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.webp': 'image/webp', '.gif': 'image/gif' }[
            path.extname(loc.file).toLowerCase()
        ];
        if (mt) {
            const st = await fs.stat(loc.file);
            if (st.size > 10 * 1024 * 1024) throw Error('Select an image under 10 MB or paste it inside D-Alma');
            const value = JSON.stringify({ Name: path.basename(loc.file), MediaType: mt, Base64: (await fs.readFile(loc.file)).toString('base64') });
            if (!chat.view) throw Error('Open D-Alma first');
            if (!chat.view.visible) chat.view.show(true);
            if (!(await chat.command('image', chat.active, value))) throw Error('Image not attached');
        } else await chat.insert(loc.file.includes(' ') ? '"' + loc.file + '"' : loc.file);
    });
    cmd('alma.diff', async () => {
        const c = await selection(chat);
        await openLink(chat, c.path, true);
    });
    cmd('alma.review.copyAll', () => reviews.copyAll());
    cmd('alma.review.add', () => reviews.start());
    cmd('alma.review.reply', reply => reviews.reply(reply));
    cmd('alma.review.edit', comment => reviews.edit(comment));
    cmd('alma.review.save', comment => reviews.saveEdit(comment));
    cmd('alma.review.cancel', comment => reviews.cancelEdit(comment));
    cmd('alma.review.remove', comment => reviews.remove(comment));
    cmd('alma.review.removeThread', thread => reviews.removeThread(thread));
    cmd('alma.review.insert', comment => reviews.select(comment));
    cmd('alma.review.insertAll', () => reviews.selectAll());
    ctx.subscriptions.push({
        dispose: () => {
            clearInterval(chat.refreshTimer);
            chat.transport?.dispose();
        },
    });
    void reviews.restore().catch(e => vscode.window.showErrorMessage('D-Alma: ' + e.message));
    if (ctx.extensionMode === vscode.ExtensionMode.Test) return { chat, reviews };
}
module.exports = { activate, deactivate() {} };
