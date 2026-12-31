// Native VS Code Comments are the review editor and review center. The
// Webview receives only the selected draft references and pending count.
const vscode = require('vscode');
const fs = require('node:fs/promises');
const path = require('node:path');
const crypto = require('node:crypto');
const { contained, formatReview } = require('./review.cjs');
const { canonical } = require('./workspace-scope.cjs');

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
        return this.items.filter(i => i.threadId === this.chat.active);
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
            const root = await this.chat.scope();
            if (await canonical(old.root) !== await canonical(root) || !contained(root, old.file)) throw Error('Historical document belongs to a different checkout');
            return { root, file: old.file, old };
        }
        if (uri.scheme !== 'file') throw Error('Use a local code editor or D-Alma recorded diff');
        const folder = vscode.workspace.getWorkspaceFolder(uri);
        if (!folder || folder.uri.scheme !== 'file') throw Error('Review target is outside the local workspace');
        const root = await fs.realpath(folder.uri.fsPath), file = await fs.realpath(uri.fsPath);
        if (!contained(root, file)) throw Error('Review target is outside the selected worktree');
        return { root, file, old: null };
    }
    async location(uri) {
        const loc = await this.reviewableLocation(uri), root = await this.chat.scope();
        if (await canonical(root) !== await canonical(loc.root)) throw Error('Review target is outside the selected worktree');
        return loc;
    }
    async itemFor(thread, body) {
        const uri = thread.uri,
            range = thread.range;
        if (!range) throw Error('Select code in a D-Alma conversation first');
        const target = await this.reviewableLocation(uri);
        // Only saving an explicitly entered comment binds an Alma chat.
        // Preserve the conversation already attached to a saved native thread.
        const previous = thread.comments.map(c=>this.items.find(i=>i.id===c.id)).filter(Boolean);
        if (previous.some(i=>i.threadId!==this.chat.active)) throw Error('Select the original D-Alma conversation');
        const expectedRoot = await canonical(target.root);
        const alreadyBound = this.chat.active && await this.chat.scope().then(async root=>await canonical(root)===expectedRoot,()=>false);
        if (!alreadyBound) {
            // Opening the first chat restores its saved native threads. Do
            // not dispose this explicit, still-unsaved review during that
            // activation switch, then let reply() replace it normally.
            const tracked = this.drafts.delete(thread);
            try { await this.chat.ensureInputChat(expectedRoot); }
            catch(e) { if(tracked)this.drafts.add(thread);throw e; }
        }
        const id = this.chat.active;
        if (!id || previous.some(i=>i.threadId!==id)) throw Error('Select the original D-Alma conversation');
        const { root, file, old } = await this.location(uri);
        const doc = await vscode.workspace.openTextDocument(uri);
        if (this.chat.active !== id) throw Error('D-Alma conversation changed');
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
            selected: true,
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
    async save() {
        await this.ctx.workspaceState.update('alma.review', this.items);
        for (const i of this.activeItems()) this.updateNative(i);
        await this.sync();
    }
    async restore() {
        const version = ++this.activation;
        for (const t of new Set([...this.native.values()].map(e => e.thread).concat([...this.drafts]))) t.dispose();
        this.native.clear();
        this.drafts.clear();
        await this.sync();
        let root;
        try {
            root = await this.chat.scope();
        } catch {
            return;
        }
        for (const item of this.activeItems()) {
            if (version !== this.activation) return;
            if (item.root && item.root !== root) continue;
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
            const t = this.controller.createCommentThread(uri, new vscode.Range(start, 0, end, doc.lineAt(end).text.length), []);
            t.label = 'D-Alma Review';
            t.canReply = true;
            t.comments = [this.comment(item, t)];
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
        this.items.push(item);
        const t = reply.thread;
        this.drafts.delete(t);
        t.label = 'D-Alma Review';
        t.canReply = true;
        t.comments = [...t.comments, this.comment(item, t)];
        t.collapsibleState = vscode.CommentThreadCollapsibleState.Expanded;
        await this.save();
        return item;
    }
    get(comment) {
        const item = this.items.find(i => i.id === comment?.id);
        if (!item || item.threadId !== this.chat.active) throw Error('Select the original D-Alma conversation');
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
        if (item.comment !== value.trim()) {
            item.comment = value.trim();
            item.revision++;
            item.sent = false;
        }
        e.comment.body = new vscode.MarkdownString().appendText(item.comment);
        e.comment.mode = vscode.CommentMode.Preview;
        await this.save();
    }
    cancelEdit(comment) {
        const item = this.get(comment),
            e = this.native.get(item.id);
        if (!e) return;
        e.comment.body = new vscode.MarkdownString().appendText(item.comment);
        e.comment.mode = vscode.CommentMode.Preview;
        e.thread.comments = [...e.thread.comments];
    }
    async remove(comment) {
        const item = this.get(comment),
            e = this.native.get(item.id);
        this.items = this.items.filter(i => i.id !== item.id);
        this.native.delete(item.id);
        if (e) {
            const remaining = e.thread.comments.filter(c => c.id !== item.id);
            if (remaining.length) e.thread.comments = remaining;
            else e.thread.dispose();
        }
        await this.save();
    }
    async removeThread(thread) {
        if (!thread) return;
        const ids = new Set(thread.comments.map(c => c.id));
        for (const id of ids) {
            const item = this.get({ id });
            this.native.delete(item.id);
        }
        this.items = this.items.filter(i => !ids.has(i.id));
        this.drafts.delete(thread);
        thread.dispose();
        await this.save();
    }
    async select(comment) {
        const item = this.get(comment);
        if (!item.sent) item.selected = true;
        await this.save();
    }
    async selectAll() {
        for (const i of this.pending()) i.selected = true;
        await this.save();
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
        for (const i of this.pending()) i.selected = selected.has(i.id);
        await this.save();
    }
    async clearSelection(threadId) {
        if (threadId !== this.chat.active) return;
        for (const i of this.pending()) i.selected = false;
        await this.save();
    }
    async sent(threadId, references) {
        if (!Array.isArray(references) || references.length > 1000) return;
        // Remove and dispose acknowledged comments (matching vscode-chat's consumeComments)
        // so sent reviews clear from both the Comments panel and editor gutter.
        const sentIds = new Set();
        const affectedThreads = new Set();
        for (const ref of references) {
            const i = this.items.find(x => x.threadId === threadId && x.id === ref.id && x.revision === ref.revision);
            if (!i) continue;
            sentIds.add(i.id);
            const e = this.native.get(i.id);
            if (e) {
                affectedThreads.add(e.thread);
                this.native.delete(i.id);
            }
        }
        if (!sentIds.size) return;
        this.items = this.items.filter(i => !sentIds.has(i.id));
        for (const thread of affectedThreads) {
            const remaining = thread.comments.filter(c => !sentIds.has(c.id));
            if (remaining.length) thread.comments = remaining;
            else {
                this.drafts.delete(thread);
                thread.dispose();
            }
        }
        await this.save();
    }
}
module.exports = { Reviews };
