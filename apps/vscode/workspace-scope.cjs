// Project binding belongs to the extension host, never a selectable Webview list.
// Exact canonical paths preserve worktree identity and prevent parent/sibling leaks.
const path = require('node:path');
const fs = require('node:fs/promises');
const pathKey = p => process.platform === 'win32' ? path.normalize(p).toLowerCase() : path.normalize(p);
async function canonical(p) {
    if (typeof p !== 'string' || !path.isAbsolute(p)) return '';
    try { return pathKey(await fs.realpath(p)); } catch { return ''; }
}
async function bindWorkspace(root, projects, threads) {
    const key = await canonical(root);
    if (!key) return { root: '', projects: [], threads: [] };
    const matches = (await Promise.all(projects.map(async p =>
        !p.remoteHostId && await canonical(p.path) === key ? p : null))).filter(Boolean);
    const ids = new Set(matches.map(p => p.id));
    // No unassigned, parent, sibling, remote or global histories.
    return { root: key, projects: matches, threads: threads.filter(t => ids.has(t.workspaceId)) };
}
function threadEvent(frame, allowed, workspaces) {
    if (!frame || typeof frame !== 'object') return null;
    const d = frame.data || {};
    if (['thread_created', 'thread_deleted', 'thread_updated'].includes(frame.type)) {
        if (allowed(d.id) || workspaces.has(d.workspaceId)) return frame;
        // The host can refresh its scoped index without transmitting foreign metadata.
        return { type: 'catalog_changed', data: {} };
    }
    if (frame.type === 'generating_snapshot') {
        return { ...frame, data: {
            ids: (d.ids || d.threadIds || []).filter(allowed),
            compacting: (d.compacting || []).filter(allowed),
        }};
    }
    const tid = d.threadId || d.message?.threadId || (['thread_generating','generation_completed','generation_stopped','generation_error'].includes(frame.type) ? d.id : '');
    return tid && allowed(tid) ? frame : null;
}
function offeredSkills(skills, policy) {
    return (Array.isArray(skills)?skills:[]).filter(s => {
        if (!s.enabled || typeof s.name !== 'string' || typeof s.id !== 'string') return false;
        if (s.source !== 'bundled') return true;
        const name=s.name.trim().toLowerCase();
        // Fail closed for bundled entries if the packaged policy is absent.
        return !!policy && !policy.excluded.includes(name) && (!policy.optional.includes(name) || s.enabledExplicit===true);
    });
}
module.exports = { canonical, bindWorkspace, threadEvent, offeredSkills };
