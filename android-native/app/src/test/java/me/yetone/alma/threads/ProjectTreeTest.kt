package me.yetone.alma.threads

import me.yetone.alma.chat.Workspace
import me.yetone.alma.chat.cacheJSON
import me.yetone.alma.networking.FolderListing
import me.yetone.alma.support.JsonValue
import org.junit.Assert.*
import org.junit.Test

class ProjectTreeTest {
    private fun w(id:String, path:String, extra:String="") = Workspace.from(JsonValue.parse("""{"id":"$id","name":"$id","path":"$path"$extra}"""))!!
    @Test fun familiesAndSearchPreserveId() {
        val rows = listOf(
            w("repo","/repo", ",\"gitRoot\":\"/repo\",\"gitBranch\":\"main\""),
            w("task","/other-name", ",\"gitRoot\":\"/repo\",\"gitBranch\":\"feature/foo\""),
            w("legacy","/legacy", ",\"parentWorkspaceId\":\"repo\""),
            w("same-name-other-host","/repo", ",\"remoteHostId\":\"ssh\""),
        )
        val groups=pickerGroups(projectEntries(rows, listOf("repo")))
        assertEquals(listOf("legacy","task"),groups.first().children.map { it.id })
        assertEquals(listOf("task"),pickerGroups(projectEntries(rows, emptyList()),"feature/foo").single().children.map{it.id})
        assertEquals("/repo",Workspace.from(rows[1].cacheJSON)!!.gitRoot)
        assertEquals(2,groups.size)
    }
    @Test fun missingRootAndCycleStaySelectable() {
        val entries=listOf(PickerEntry("x","x","/x",null,"y"),PickerEntry("y","y","/y",null,"x"),PickerEntry("z","z","/z",null,"missing"))
        assertEquals(setOf("x","y","z"),pickerGroups(entries).map{it.root.id}.toSet())
    }
    @Test fun onlyListedFoldersAreGrouped() {
        val list=FolderListing("/",null,"/",listOf(FolderListing.Entry("root","/root","/root","main"),FolderListing.Entry("task","/task","/root","feat"),FolderListing.Entry("orphan","/orphan","/missing","main")),false)
        assertEquals("/task",pickerGroups(folderEntries(list),"feat").single().children.single().id)
        assertEquals(2,pickerGroups(folderEntries(list)).size)
    }
}
