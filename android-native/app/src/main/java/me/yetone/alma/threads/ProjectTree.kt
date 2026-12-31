package me.yetone.alma.threads

import me.yetone.alma.chat.Workspace
import me.yetone.alma.networking.FolderListing

/** IDs stay opaque, and parentage comes only from server metadata (not names). */
internal data class PickerEntry(val id: String, val title: String, val path: String, val branch: String?, val parent: String?)
internal data class PickerGroup(val root: PickerEntry, val children: List<PickerEntry>)
internal fun projectEntries(rows: List<Workspace>, order: List<String>): List<PickerEntry> {
    val visible = ThreadGrouping.ordered(rows.filter { !it.isSession && !it.isTemporary }, order, { it.id }, { it.displayName })
    val byId = visible.associateBy { it.id }
    val localRoots = visible.filter { it.remoteHostId == null }.associateBy { it.path }
    return visible.map { w ->
        val parent = w.parentWorkspaceId?.let(byId::get)?.takeIf { it.remoteHostId == w.remoteHostId && it.id != w.id }
            ?: w.gitRoot?.takeIf { w.remoteHostId == null && it != w.path }?.let(localRoots::get)
        PickerEntry(w.id, w.displayName, w.path, w.gitBranch ?: w.worktreeBranch, parent?.id)
    }
}
internal fun folderEntries(list: FolderListing): List<PickerEntry> {
    val paths = list.entries.map { it.path }.toSet()
    return list.entries.map { PickerEntry(it.path, it.name, it.path, it.gitBranch, it.gitRoot?.takeIf { p -> p != it.path && p in paths }) }
}

/** Keep orphan or cyclic metadata selectable. An ancestor remains in search results when children match. */
internal fun pickerGroups(entries: List<PickerEntry>, query: String = ""): List<PickerGroup> {
    val byId = entries.associateBy { it.id }
    fun rootOf(e: PickerEntry): String {
        val seen = hashSetOf(e.id)
        var r = e
        while (true) {
            val p = r.parent?.let(byId::get) ?: return r.id
            if (!seen.add(p.id)) return e.id
            r = p
        }
    }
    val groups = entries.groupBy(::rootOf)
    val q = query.trim()
    fun match(e: PickerEntry) = q.isEmpty() || listOf(e.title, e.path, e.branch.orEmpty()).any { it.contains(q, ignoreCase = true) }
    return entries.mapNotNull { root ->
        val g = groups[root.id] ?: return@mapNotNull null
        val children = g.filter { it.id != root.id }
        val matching = if (match(root)) children else children.filter(::match)
        if (match(root) || matching.isNotEmpty()) PickerGroup(root, matching) else null
    }
}
