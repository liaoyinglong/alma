package me.yetone.alma.threads

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import me.yetone.alma.chat.Workspace
import me.yetone.alma.design.*

@Composable
internal fun ProjectTreeSheet(rows: List<Workspace>, order: List<String>, selected: String?, onDismiss: () -> Unit, onPick: (String?) -> Unit) {
    IosSheet(onDismiss = onDismiss, grabber = false, page = true) {
        ProjectTreeContent(projectEntries(rows,order), selected,onDismiss,onPick)
    }
}

@Composable
internal fun ProjectTreeContent(entries: List<PickerEntry>, selected: String?, onDismiss: () -> Unit, onPick: (String?) -> Unit) {
    var query by remember { mutableStateOf("") }
    val expanded = remember { mutableStateMapOf<String, Boolean>() }
    val all = remember(entries) { pickerGroups(entries) }
    val groups = remember(entries, query) { pickerGroups(entries,query) }
    Column(Modifier.fillMaxSize().background(Theme.Surface.grouped).statusBarsPadding().navigationBarsPadding()) {
        Row(Modifier.fillMaxWidth().height(54.dp).padding(horizontal=16.dp), verticalAlignment=Alignment.CenterVertically) {
            T("Project",IosFont.body.semibold,Theme.Text.primary,Modifier.weight(1f))
            NavTextButton("Cancel", onClick=onDismiss)
        }
        SearchField(query,{query=it},"Search projects or branches",Modifier.padding(horizontal=16.dp,vertical=6.dp))
        LazyColumn(Modifier.weight(1f).fillMaxWidth().padding(horizontal=16.dp), contentPadding=PaddingValues(bottom=12.dp)) {
            if (query.isBlank()) item(key="no-project") {
                IosRow(onClick={onPick(null)}) {
                    Sym("tray",18.dp,Theme.Text.secondary)
                    Spacer(Modifier.width(12.dp))
                    T("No project",IosFont.body,Theme.Text.primary,Modifier.weight(1f))
                    if (selected==null) Sym("checkmark",16.dp,Theme.accent)
                }
            }
            if (query.isNotBlank() && groups.isEmpty()) item(key="no-matches") {
                T("No matching projects",IosFont.body,Theme.Text.secondary,Modifier.padding(16.dp))
            }
            items(groups,key={it.root.id}) { group ->
                val hasChildren = all.firstOrNull { it.root.id==group.root.id }?.children?.isNotEmpty() == true
                val open = query.isNotBlank() || (expanded[group.root.id] ?: group.children.any { it.id==selected })
                PickerTreeRow(group.root, selected==group.root.id, false, hasChildren, open,
                    onToggle={expanded[group.root.id]=!open},onPick={onPick(group.root.id)})
                if(open) group.children.forEach { child ->
                    PickerTreeRow(child,selected==child.id,true,false,false,{}, { onPick(child.id) })
                }
            }
        }
    }
}

@Composable
internal fun PickerTreeRow(entry: PickerEntry, selected: Boolean, child: Boolean, hasChildren: Boolean, open: Boolean, onToggle: ()->Unit, onPick: ()->Unit, folder: Boolean=false, tag: String?=null) {
    Row(Modifier.fillMaxWidth().padding(start=if(child)24.dp else 0.dp),verticalAlignment=Alignment.CenterVertically) {
        Box(Modifier.size(40.dp).then(if(hasChildren) Modifier.semantics { contentDescription = (if(open) "Collapse " else "Expand ")+entry.title }.clickable(onClick=onToggle) else Modifier), contentAlignment=Alignment.Center) {
            Sym(if(hasChildren) if(open)"chevron.down" else "chevron.right" else if(child)"arrow.triangle.branch" else "folder",14.dp,Theme.Text.secondary)
        }
        IosRow(Modifier.weight(1f).testTag("tree-"+entry.id), onClick=onPick, contentPadding=PaddingValues(start=2.dp,end=12.dp,top=8.dp,bottom=8.dp)) {
            Column(Modifier.weight(1f)) {
                T(entry.title,IosFont.body,Theme.Text.primary,maxLines=2)
                val detail = listOfNotNull(if(hasChildren) "Main worktree" else if(child) "Worktree" else null,entry.branch,tag).joinToString(" · ")
                if(detail.isNotEmpty()) T(detail,IosFont.caption,Theme.Text.secondary,maxLines=2)
            }
            if(selected) Sym("checkmark",16.dp,Theme.accent)
            if(folder) DisclosureChevron()
        }
    }
}
