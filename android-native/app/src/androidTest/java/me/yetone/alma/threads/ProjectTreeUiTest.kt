package me.yetone.alma.threads

import android.graphics.Bitmap
import android.net.ConnectivityManager
import android.os.SystemClock
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import me.yetone.alma.design.LocalDark
import me.yetone.alma.design.ProvideGlass
import me.yetone.alma.pairing.PairingStore
import me.yetone.alma.support.L10n
import java.io.File
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class ProjectTreeUiTest {
    @get:Rule val rule=createComposeRule()
    @Test fun selectAndSearchWorktrees() {
        val context=InstrumentationRegistry.getInstrumentation().targetContext
        val conn=requireNotNull(context.getSystemService(ConnectivityManager::class.java))
        val deadline=SystemClock.elapsedRealtime()+15_000L
        while(conn.activeNetwork!=null && SystemClock.elapsedRealtime()<deadline) SystemClock.sleep(125L)
        check(conn.activeNetwork==null && PairingStore.loadAll().isEmpty()) { "Run on a fresh offline emulator only" }
        val previous=L10n.choice
        rule.runOnUiThread { L10n.set(L10n.EN) }
        try {
            val rows=listOf(
                PickerEntry("root","d-a-c","/work/d-a-c","main",null),
                PickerEntry("a","Checkout for ticket","/worktrees/DAC-3903","feature/DAC-3903","root"),
                PickerEntry("b","Another checkout","/worktrees/DAC-3910","fix/DAC-3910","root"),
                PickerEntry("other","d-a-c-admin","/work/admin","main",null),
            )
            var picked:String?=null
            rule.setContent {
                CompositionLocalProvider(LocalDark provides false) {
                    ProvideGlass {
                        ProjectTreeContent(rows,null,{}, { picked=it })
                    }
                }
            }
            rule.onNodeWithTag("tree-root").assertIsDisplayed()
            rule.onNodeWithTag("tree-a").assertDoesNotExist()
            rule.onNodeWithContentDescription("Expand d-a-c").performClick()
            rule.onNodeWithTag("tree-a").assertIsDisplayed()
            rule.onNodeWithTag("tree-b").assertIsDisplayed()
            rule.waitForIdle()
            val bmp=requireNotNull(InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot())
            val dir=File(context.filesDir,"lite-shots").apply{mkdirs()}
            File(dir,"project-tree.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG,100,it) }
            rule.onNodeWithTag("tree-a").performClick()
            rule.runOnIdle { assertEquals("a",picked) }
            rule.onNodeWithTag("tree-root").performClick()
            rule.runOnIdle { assertEquals("root",picked) }
            rule.onNode(hasSetTextAction()).performTextInput("DAC-3910")
            rule.onNodeWithTag("tree-root").assertIsDisplayed()
            rule.onNodeWithTag("tree-b").assertIsDisplayed()
            rule.onNodeWithTag("tree-a").assertDoesNotExist()
            rule.onNodeWithTag("tree-other").assertDoesNotExist()
            rule.onNodeWithTag("tree-b").performClick()
            rule.runOnIdle { assertEquals("b",picked) }
        } finally { rule.runOnUiThread { L10n.set(previous) } }
    }
}
