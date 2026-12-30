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
const { splitLocation, contained } = require('./review.cjs');
const { Reviews } = require('./native-review.cjs');
const git = promisify(execFile);
function configuredPort() {
    const p = vscode.workspace.getConfiguration('alma').get('port', 23001);
    if (!Number.isInteger(p) || p < 1024 || p > 65535) throw Error('Invalid Alma port');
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
                        const j = JSON.parse(Buffer.concat(chunks).toString());
                        if (res.statusCode >= 400) reject(Error(j.error?.message || j.error || 'Alma HTTP ' + res.statusCode));
                        else resolve(j);
                    } catch (e) {
                        reject(e);
                    }
                });
                res.on('error', reject);
            }
        );
        r.setTimeout(10000, () => r.destroy(Error('Alma server unavailable')));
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
        view.webview.onDidReceiveMessage(m => this.receive(m).catch(e => vscode.window.showErrorMessage('Alma: ' + e.message)));
        try {
            const dir = this.context.extensionPath;
            await fs.access(path.join(dir, 'media', 'chat.js'));
            this.transport = new HostTransport(configuredPort(), m => this.tell(m));
            view.webview.html = directHTML(
                view.webview,
                dir,
                p => view.webview.asWebviewUri(vscode.Uri.file(p)).toString(),
                this.context.extensionMode === vscode.ExtensionMode.Test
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
                '<p style="font:13px sans-serif">Alma Webview assets or server are unavailable. Run Alma, then use the build/install instructions in the extension README.</p>';
            vscode.window.showErrorMessage('Alma: ' + e.message);
        }
    }
    tell(m) {
        return this.view?.webview.postMessage(m);
    }
    async refresh() {
        const [projects, threads] = await Promise.all([request('GET', '/api/workspaces?includeWorktrees=true'), request('GET', '/api/threads?fields=list')]);
        this.projects = Array.isArray(projects) ? projects : [];
        this.threads = Array.isArray(threads) ? threads : [];
        const roots = await Promise.all(localFolders().map(w => fs.realpath(w.uri.fsPath).catch(() => '')));
        const matched = [];
        for (const w of this.projects) {
            if (w.remoteHostId || !w.path) continue;
            const real = await fs.realpath(w.path).catch(() => null);
            if (real && roots.includes(real)) matched.push(w.id);
        }
        if (!this.projects.some(w => w.id === this.project)) this.project = matched[0] || '';
        if (this.active && !this.threads.some(t => t.id === this.active)) {
            this.active = '';
            await this.onActive?.();
        }
        this.tell({
            kind: 'catalog',
            projects: this.projects
                .filter(w => !w.remoteHostId)
                .map(w => ({ id: w.id, name: w.name, path: w.path, branch: w.worktreeBranch, parent: w.parentWorkspaceId })),
            threads: this.threads.map(t => ({ id: t.id, title: t.title, workspaceId: t.workspaceId || '', busy: !!t.isGenerating })),
            project: this.project,
            active: this.active,
            remote: !!vscode.env.remoteName,
        });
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
            case 'project':
                if (m.id === '' || this.projects.some(w => w.id === m.id && !w.remoteHostId)) {
                    this.project = m.id;
                    await this.refresh();
                }
                break;
            case 'open':
                if (typeof m.id === 'string' && this.threads.some(t => t.id === m.id)) await this.open(m.id);
                break;
            case 'addProject': {
                const roots = localFolders();
                if (!roots.length) throw Error('Open a local workspace first');
                const choice = await vscode.window.showQuickPick(
                    roots.map(r => ({ label: r.name, description: r.uri.fsPath, uri: r.uri })),
                    { placeHolder: 'Add this VS Code folder to Alma' }
                );
                if (choice) {
                    const real = await fs.realpath(choice.uri.fsPath);
                    let w = this.projects.find(i => !i.remoteHostId && i.path === real);
                    if (!w) w = await request('POST', '/api/workspaces', { path: real, name: choice.label });
                    this.project = w.id;
                    await this.refresh();
                }
                break;
            }
            case 'new': {
                const w = this.projects.find(w => w.id === this.project && !w.remoteHostId);
                if (!w) throw Error('Choose a local Alma project first');
                const t = await request('POST', '/api/threads', { title: 'New Chat', workspaceId: w.id });
                await this.refresh();
                await this.open(t.id);
                break;
            }
            case 'copySession':
                if (m.threadId === this.active && this.active) await vscode.env.clipboard.writeText(this.active);
                break;
            case 'openComments':
                await vscode.commands.executeCommand('workbench.action.focusCommentsPanel');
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
            case 'ready':
                this.ready = true;
                try {
                    await this.refresh();
                    if (this.active) await this.open(this.active);
                    await this.reviews?.sync();
                } catch {
                    this.tell({ kind: 'offline' });
                }
                break;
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
                if (m.threadId === this.active && typeof m.value === 'string' && m.value.length < 4096) await openLink(this, m.value, m.kind === 'diff');
                break;
        }
    }
    async command(kind, threadId, value) {
        if (!this.view) throw Error('Open Alma first');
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
        const t = this.threads.find(t => t.id === id);
        if (!t || this.projects.find(w => w.id === t.workspaceId)?.remoteHostId) throw Error('Remote Alma projects are not supported in this version');
        if (!(await this.command('open', id, ''))) throw Error('Alma chat did not acknowledge selection');
        this.active = id;
        this.project = t.workspaceId || '';
        await this.onActive?.();
        this.tell({ kind: 'active', id, project: this.project });
    }
    async insert(value, thread = this.active) {
        if (!thread || thread !== this.active) throw Error('Select the review’s original Alma chat first');
        if (!this.view) throw Error('Open Alma first');
        if (!this.view.visible) this.view.show(true);
        if (this.active !== thread) throw Error('Selected Alma chat changed');
        if (!(await this.command('draft', thread, value)))
            throw Error(
                'Draft not changed; select the target chat and try again' +
                    (this.context.extensionMode === vscode.ExtensionMode.Test ? ' ' + JSON.stringify(this.lastCommand) : '')
            );
    }
    async scope() {
        if (vscode.env.remoteName) throw Error('Editor file operations require local VS Code; SSH/WSL paths cannot be mapped to a local Alma server');
        const t = this.threads.find(t => t.id === this.active),
            w = this.projects.find(w => w.id === t?.workspaceId && !w.remoteHostId);
        if (!w) throw Error('The selected Alma chat does not belong to a local project');
        const root = await fs.realpath(w.path);
        const editorRoots = await Promise.all(localFolders().map(f => fs.realpath(f.uri.fsPath).catch(() => '')));
        if (!editorRoots.includes(root)) throw Error('Open the selected Alma worktree as a VS Code workspace first');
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
    if (!contained(root, file)) throw Error('File is outside the selected Alma worktree');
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
        await vscode.commands.executeCommand('vscode.diff', uri, vscode.Uri.file(loc.file), 'Alma: ' + rel);
        return;
    }
    const doc = await vscode.workspace.openTextDocument(vscode.Uri.file(loc.file));
    const editor = await vscode.window.showTextDocument(doc);
    const line = Math.min(doc.lineCount - 1, loc.line - 1),
        col = Math.min(doc.lineAt(line).text.length, loc.col - 1);
    editor.selection = new vscode.Selection(line, col, line, col);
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
    await vscode.commands.executeCommand('vscode.diff', make(m.before, 'before'), next, 'Alma tool change (' + label + '): ' + path.relative(root, file));
}
async function selection(chat) {
    const e = vscode.window.activeTextEditor;
    if (!e) throw Error('Open an editor first');
    const root = await chat.scope(),
        uri = e.document.uri,
        old = uri.scheme === 'alma-before' ? before.get(uri.query) : null;
    if (uri.scheme !== 'file' && !old) throw Error('Select code in a local editor or Alma diff');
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
    chat.onActive = () => reviews.restore();
    ctx.subscriptions.push(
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
                        void vscode.window.showErrorMessage('Alma: ' + e.message);
                    })
            )
        );
    cmd('alma.addSelection', async () => {
        const c = await selection(chat);
        await chat.insert(c.path + ':' + c.line + '-' + c.endLine + ' (' + c.side + ')\n\n' + c.code);
    });
    cmd('alma.addFile', async uri => {
        uri = uri || vscode.window.activeTextEditor?.document.uri;
        if (!uri || uri.scheme !== 'file') throw Error('Select a local file');
        const loc = await resolveFile(chat, uri.fsPath);
        const mt = { '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.webp': 'image/webp', '.gif': 'image/gif' }[
            path.extname(loc.file).toLowerCase()
        ];
        if (mt) {
            const st = await fs.stat(loc.file);
            if (st.size > 10 * 1024 * 1024) throw Error('Select an image under 10 MB or paste it inside Alma');
            const value = JSON.stringify({ Name: path.basename(loc.file), MediaType: mt, Base64: (await fs.readFile(loc.file)).toString('base64') });
            if (!chat.view) throw Error('Open Alma first');
            if (!chat.view.visible) chat.view.show(true);
            if (!(await chat.command('image', chat.active, value))) throw Error('Image not attached');
        } else await chat.insert(loc.file.includes(' ') ? '"' + loc.file + '"' : loc.file);
    });
    cmd('alma.diff', async () => {
        const c = await selection(chat);
        await openLink(chat, c.path, true);
    });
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
    if (ctx.extensionMode === vscode.ExtensionMode.Test) return { chat, reviews };
}
module.exports = { activate, deactivate() {} };
