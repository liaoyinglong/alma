// Native VS Code Comments are the review editor and review center. The
// Webview receives only the selected draft references and pending count.
const vscode = require('vscode');
const fs = require('node:fs/promises');
const path = require('node:path');
const crypto = require('node:crypto');
const { contained, formatReview } = require('./review.cjs');
const { canonical } = require('./workspace-scope.cjs');
const rootKey = root => !root ? '' : process.platform === 'win32' ? path.normalize(root).toLowerCase() : path.normalize(root);
const localFolders = () => vscode.env.remoteName ? [] : (vscode.workspace.workspaceFolders || []).filter(f => f.uri.scheme === 'file');

class Reviews {
    constructor(ctx, chat, snapshots) {
        this.ctx = ctx;
        this.chat = chat;
        this.snapshots = snapshots;
        this.items = ctx.workspaceState
            .get('alma.review', [])
            .map(item => ({ ...item, revision: item.revision || 1, selected: !!item.selected, sent: !!item.sent }));
        this.native = new Map();
        this.drafts = new Set();
        this.activation = 0;
        this.writes = Promise.resolve();
        this.copying = new Set();
        this.controller = vscode.comments.createCommentController('almaReview', 'D-Alma Review');
        this.controller.options = { prompt: 'Leave a code review comment', placeHolder: 'Add review comment (not sent)' };
        this.controller.commentingRangeProvider = {
            provideCommentingRanges: async doc => {
                try {
                    await this.reviewableLocation(doc.uri);
                    return [new vscode.Range(0, 0, doc.lineCount - 1, doc.lineAt(doc.lineCount - 1).text.length)];
                } catch {
                    return [];
                }
            },
        };
        ctx.subscriptions.push(this.controller);
    }
    activeItems() {
        const { active, workspaceRoot } = this.chat;
        if (!active || !workspaceRoot || vscode.env.remoteName || !this.chat.owns(active)) return [];
        return this.items.filter(i => rootKey(i.root) === workspaceRoot && (!i.threadId || i.threadId === active));
    }
    pending() {
        return this.activeItems().filter(i => !i.sent);
    }
    // Gutter availability is an editor/workspace property, not a server
    // conversation property. The editor may ask before the Alma view loads.
    // No network, new chat, or persisted review occurs merely on hover.
    async reviewableLocation(uri) {
        if (vscode.env.remoteName) throw Error('Review requires a local VS Code workspace');
        if (uri.scheme === 'alma-before') {
            const old = this.snapshots.get(uri.query);
            if (!old) throw Error('Unknown D-Alma recorded diff');
            const root = await canonical(old.root);
            if (!root || !(await Promise.all(localFolders().map(f => canonical(f.uri.fsPath)))).includes(root) || !contained(root, old.file)) throw Error('Historical document belongs to a different checkout');
            return { root, file: old.file, old };
        }
        if (uri.scheme !== 'file') throw Error('Use a local code editor or D-Alma recorded diff');
        const folder = vscode.workspace.getWorkspaceFolder(uri);
        if (!folder || folder.uri.scheme !== 'file') throw Error('Review target is outside the local workspace');
        const root = await fs.realpath(folder.uri.fsPath), file = await fs.realpath(uri.fsPath);
        if (!contained(root, file)) throw Error('Review target is outside the selected worktree');
        return { root, file, old: null };
    }
    async itemFor(thread, body) {
        const uri = thread.uri, range = thread.range;
        if (!range) throw Error('Select code in a workspace editor first');
        const { root, file, old } = await this.reviewableLocation(uri);
        const previous = thread.comments.map(c => this.items.find(i => i.id === c.id)).filter(Boolean);
        if (previous.some(i => rootKey(i.root) !== rootKey(root))) throw Error('Review belongs to another worktree');
        // Saving never opens, focuses or creates a conversation. Preserve legacy
        // thread ownership; an offline review can later be selected into a draft.
        const chatId = this.chat.active && this.chat.owns(this.chat.active) && this.chat.workspaceRoot === rootKey(root) ? this.chat.active : '';
        const id = previous.length ? previous[0].threadId : chatId;
        const doc = await vscode.workspace.openTextDocument(uri);
        const start = Math.max(0, Math.min(range.start.line, doc.lineCount - 1));
        const end = Math.max(start, Math.min(range.end.line - (range.end.line > start && range.end.character === 0 ? 1 : 0), doc.lineCount - 1));
        const code = doc.getText(new vscode.Range(start, 0, end, doc.lineAt(end).text.length)).slice(0, 20000);
        return {
            id: crypto.randomUUID(),
            threadId: id,
            path: path.relative(root, file).split(path.sep).join('/'),
            root,
            line: start + 1,
            endLine: end + 1,
            code,
            side: old?.side || 'current',
            comment: body,
            revision: 1,
            selected: !!id,
            sent: false,
            ...(old ? { snapshot: { uri: uri.toString(), text: old.text, side: old.side, excerpt: !!old.excerpt } } : {}),
        };
    }
    comment(item, thread) {
        const comment = {
            id: item.id,
            body: new vscode.MarkdownString().appendText(item.comment),
            mode: vscode.CommentMode.Preview,
            author: { name: 'You' },
            contextValue: 'almaReviewComment',
            label: this.label(item),
        };
        this.native.set(item.id, { thread, comment });
        return comment;
    }
    label(item) {
        return item.sent ? 'Sent to D-Alma' : item.selected ? 'Selected in D-Alma draft' : 'Pending review';
    }
    updateNative(item) {
        const entry = this.native.get(item.id);
        if (!entry) return;
        entry.comment.label = this.label(item);
        entry.thread.comments = [...entry.thread.comments];
        entry.thread.state = entry.thread.comments.every(c => this.items.find(i => i.id === c.id)?.sent)
            ? vscode.CommentThreadState.Resolved
            : vscode.CommentThreadState.Unresolved;
    }
    sync() {
        const pending = this.pending(),
            selected = pending.filter(i => i.selected);
        return this.chat.tell({
            kind: 'reviews',
            threadId: this.chat.active,
            count: pending.length,
            selected: selected.map(i => ({ id: i.id, revision: i.revision, label: i.path + ':' + i.line })),
            text: formatReview(selected),
        });
    }
    // Serialize every read-modify-persist, and publish native/UI changes only
    // after persistence succeeds. A failed write must not poison the next one.
    change(mutate, committed) {
        const work = this.writes.then(async () => {
            const next = this.items.map(i => ({ ...i }));
            const result = mutate(next);
            await this.ctx.workspaceState.update('alma.review', next);
            this.items = next;
            // A disposed editor/Webview cannot undo an acknowledged Memento write.
            try {
                if (committed) committed(result);
                for (const i of next) this.updateNative(i);
                await this.sync();
            } catch (error) { console.warn('D-Alma: could not refresh review UI:', error.message); }
            return result;
        });
        this.writes = work.catch(() => {});
        return work;
    }
    async restore() {
        const version = ++this.activation;
        const roots = new Set((await Promise.all(localFolders().map(f => canonical(f.uri.fsPath)))).filter(Boolean));
        if (version !== this.activation) return;
        for (const [id, entry] of this.native) {
            if (!roots.has(rootKey(this.items.find(i => i.id === id)?.root))) {
                entry.thread.dispose();
                this.native.delete(id);
            }
        }
        for (const draft of this.drafts) {
            if (!vscode.workspace.getWorkspaceFolder(draft.uri) && !(draft.uri.scheme === 'alma-before' && roots.has(rootKey(this.snapshots.get(draft.uri.query)?.root)))) {
                draft.dispose();
                this.drafts.delete(draft);
            }
        }
        for (const item of this.items) {
            if (version !== this.activation) return;
            const root = rootKey(item.root);
            if (!roots.has(root) || this.native.has(item.id)) continue;
            const file = path.resolve(root, item.path);
            if (!contained(root, file)) continue;
            let uri;
            if (item.snapshot) {
                // Snapshots are captured only from verified Alma virtual diffs.
                // Preserve the exact text instead of mapping excerpt lines into a current file.
                const u = vscode.Uri.parse(item.snapshot.uri);
                if (u.scheme !== 'alma-before' || !u.query) continue;
                this.snapshots.set(u.query, { root, file, text: item.snapshot.text, side: item.snapshot.side, excerpt: item.snapshot.excerpt });
                uri = u;
            } else if (item.side === 'current') {
                const real = await fs.realpath(file).catch(() => null);
                if (!real || !contained(root, real)) continue;
                uri = vscode.Uri.file(real);
            } else continue; // legacy historical rows without a recorded snapshot cannot be safely revealed
            let doc;
            try {
                doc = await vscode.workspace.openTextDocument(uri);
            } catch {
                continue;
            }
            if (version !== this.activation) return;
            const start = Math.max(0, Math.min(item.line - 1, doc.lineCount - 1)),
                end = Math.max(start, Math.min(item.endLine - 1, doc.lineCount - 1));
            const latest = this.items.find(i => i.id === item.id);
            if (!latest || this.native.has(item.id)) continue;
            const t = this.controller.createCommentThread(uri, new vscode.Range(start, 0, end, doc.lineAt(end).text.length), []);
            t.label = 'D-Alma Review';
            t.canReply = true;
            t.comments = [this.comment(latest, t)];
            t.collapsibleState = vscode.CommentThreadCollapsibleState.Collapsed;
            this.updateNative(item);
        }
    }
    async start() {
        const editor = vscode.window.activeTextEditor;
        if (!editor) throw Error('Open an editor first');
        await this.reviewableLocation(editor.document.uri);
        const s = editor.selection,
            range = s.isEmpty
                ? new vscode.Range(s.start.line, 0, s.start.line, editor.document.lineAt(s.start.line).text.length)
                : new vscode.Range(s.start, s.end);
        const t = this.controller.createCommentThread(editor.document.uri, range, []);
        t.label = 'D-Alma Review';
        t.canReply = true;
        t.collapsibleState = vscode.CommentThreadCollapsibleState.Expanded;
        this.drafts.add(t);
        return t;
    }
    async reply(reply) {
        if (!reply?.thread || typeof reply.text !== 'string' || !reply.text.trim()) return;
        const item = await this.itemFor(reply.thread, reply.text.trim());
        const t = reply.thread;
        await this.change(next => next.push(item), () => {
            this.drafts.delete(t);
            t.label = 'D-Alma Review';
            t.canReply = true;
            t.comments = [...t.comments, this.comment(item, t)];
            t.collapsibleState = vscode.CommentThreadCollapsibleState.Expanded;
        });
        return item;
    }
    get(comment) {
        const item = this.items.find(i => i.id === comment?.id);
        if (!item || !this.native.has(item.id)) throw Error('This review is no longer available');
        return item;
    }
    edit(comment) {
        const item = this.get(comment),
            e = this.native.get(item.id);
        if (!e) return;
        e.comment.mode = vscode.CommentMode.Editing;
        e.comment.body = item.comment;
        e.thread.comments = [...e.thread.comments];
    }
    async saveEdit(comment) {
        const item = this.get(comment),
            e = this.native.get(item.id);
        if (!e) return;
        const value = typeof comment.body === 'string' ? comment.body : comment.body?.value;
        if (typeof value !== 'string' || !value.trim()) throw Error('Review cannot be blank');
        await this.change(next => {
            const row = next.find(i => i.id === item.id);
            if (!row) throw Error('This review is no longer available');
            if (row.comment !== value.trim()) {
                row.comment = value.trim();
                row.revision++;
                row.sent = false;
            }
        }, () => {
            e.comment.body = new vscode.MarkdownString().appendText(value.trim());
            e.comment.mode = vscode.CommentMode.Preview;
        });
    }
    cancelEdit(comment) {
        const item = this.get(comment),
            e = this.native.get(item.id);
        if (!e) return;
        e.comment.body = new vscode.MarkdownString().appendText(item.comment);
        e.comment.mode = vscode.CommentMode.Preview;
        e.thread.comments = [...e.thread.comments];
    }
    disposeRows(rows) {
        const ids = new Set(rows.map(i => i.id));
        const threads = new Set();
        for (const id of ids) {
            const entry = this.native.get(id);
            if (entry) threads.add(entry.thread);
            this.native.delete(id);
        }
        for (const t of threads) {
            const rest = t.comments.filter(c => !ids.has(c.id));
            if (rest.length) t.comments = rest;
            else { this.drafts.delete(t); t.dispose(); }
        }
    }
    consume(matches) {
        return this.change(next => {
            const removed = next.filter(matches);
            const ids = new Set(removed.map(i => i.id));
            for (let n = next.length - 1; n >= 0; n--) if (ids.has(next[n].id)) next.splice(n, 1);
            return removed;
        }, removed => this.disposeRows(removed));
    }
    async remove(comment) {
        const item = this.get(comment);
        await this.consume(i => i.id === item.id);
    }
    async removeThread(thread) {
        if (!thread) return;
        const ids = new Set(thread.comments.map(c => this.get(c).id));
        if (ids.size) await this.consume(i => ids.has(i.id));
        else { this.drafts.delete(thread); thread.dispose(); }
    }
    async select(comment) {
        const item = this.get(comment), id = this.chat.active;
        if (!this.activeItems().some(i => i.id === item.id)) throw Error('Open a D-Alma chat in the same worktree or use Copy All Reviews');
        await this.change(next => {
            const row = next.find(i => i.id === item.id && !i.sent);
            if (row && (!row.threadId || row.threadId === id)) { row.threadId = id; row.selected = true; }
        });
    }
    async selectAll() {
        const id = this.chat.active, ids = new Set(this.pending().map(i => i.id));
        await this.change(next => {
            for (const i of next) if (ids.has(i.id) && (!i.threadId || i.threadId === id)) { i.threadId = id; i.selected = true; }
        });
    }
    async pick() {
        const id = this.chat.active;
        if (!id) throw Error('Select a D-Alma conversation first');
        const choices = this.pending().map(i => ({
            label: i.path + ':' + i.line + (i.endLine !== i.line ? '-' + i.endLine : ''),
            description: i.side,
            detail: i.comment.slice(0, 500),
            picked: i.selected,
            id: i.id,
        }));
        if (!choices.length) {
            await vscode.commands.executeCommand('workbench.action.focusCommentsPanel');
            return;
        }
        const chosen = await vscode.window.showQuickPick(choices, {
            canPickMany: true,
            placeHolder: 'Choose code reviews to include in this draft. Nothing is sent yet.',
            matchOnDetail: true,
        });
        if (chosen === undefined || this.chat.active !== id) return;
        const selected = new Set(chosen.map(c => c.id));
        const offered = new Set(choices.map(c => c.id));
        await this.change(next => {
            for (const i of next) if (offered.has(i.id) && (!i.threadId || i.threadId === id)) {
                i.selected = selected.has(i.id);
                if (i.selected) i.threadId = id;
            }
        });
    }
    async clearSelection(threadId) {
        if (!threadId || threadId !== this.chat.active) return;
        await this.change(next => { for (const i of next) if (i.threadId === threadId) i.selected = false; });
    }
    async sent(threadId, references) {
        if (!threadId || !Array.isArray(references) || !references.length || references.length > 1000) return;
        const refs = new Map(references.map(r => [r.id, r.revision]));
        await this.consume(i => i.threadId === threadId && refs.get(i.id) === i.revision);
    }
    async copyRoot() {
        if (vscode.env.remoteName) throw Error('Review export requires a local VS Code workspace');
        const folders = localFolders();
        const uri = vscode.window.activeTextEditor?.document.uri;
        if (uri?.scheme === 'alma-before') return (await this.reviewableLocation(uri)).root;
        const active = uri?.scheme === 'file' && vscode.workspace.getWorkspaceFolder(uri);
        const folder = active || (folders.length === 1 ? folders[0] : folders.length > 1 ?
            (await vscode.window.showQuickPick(folders.map(f => ({ label: f.name, description: f.uri.fsPath, folder: f })),
                { placeHolder: 'Copy reviews from which worktree?' }))?.folder : undefined);
        if (!folders.length) throw Error('Open a local workspace to copy its reviews');
        if (!folder) return '';
        const root = await canonical(folder.uri.fsPath);
        if (!root) throw Error('Review workspace is no longer available');
        return root;
    }
    async copyAll() {
        const root = rootKey(await this.copyRoot());
        if (!root || this.copying.has(root)) return;
        this.copying.add(root);
        try {
            await this.writes;
            const snapshot = this.items.filter(i => !i.sent && rootKey(i.root) === root);
            if (!snapshot.length) {
                void vscode.window.showInformationMessage('No pending D-Alma reviews in this worktree.');
                return;
            }
            const refs = new Map(snapshot.map(i => [i.id, i.revision]));
            await vscode.env.clipboard.writeText(formatReview(snapshot));
            let removed;
            try {
                removed = await this.consume(i => rootKey(i.root) === root && refs.get(i.id) === i.revision &&
                    this.native.get(i.id)?.comment.mode !== vscode.CommentMode.Editing);
            } catch (error) {
                throw Error('Copied reviews, but could not clear the local queue: ' + error.message);
            }
            // Non-blocking: command completion means clipboard + queue are done,
            // not that the user has dismissed a notification.
            const message = 'Copied ' + snapshot.length + ' D-Alma review' + (snapshot.length === 1 ? '' : 's') + ' from ' + path.basename(root) + '.';
            if (removed.length) {
                void vscode.window.showInformationMessage(message, 'Undo Clear').then(async action => {
                    if (action !== 'Undo Clear') return;
                    await this.change(next => {
                        const existing = new Set(next.map(i => i.id));
                        next.push(...removed.filter(i => !existing.has(i.id)));
                    });
                    await this.restore();
                }).catch(e => vscode.window.showErrorMessage('D-Alma: ' + e.message));
            } else void vscode.window.showInformationMessage(message);
            return snapshot.length;
        } finally { this.copying.delete(root); }
    }

}
module.exports = { Reviews };
