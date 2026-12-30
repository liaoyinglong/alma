package me.yetone.alma

import android.graphics.Bitmap
import android.net.ConnectivityManager
import android.os.SystemClock
import android.view.View
import android.widget.FrameLayout
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.hasAnyDescendant
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performTextInput
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import me.yetone.alma.app.AlmaQuickChatWidgetProvider
import me.yetone.alma.app.AppModel
import me.yetone.alma.app.LocalApp
import me.yetone.alma.app.PendingShortcut
import me.yetone.alma.chat.ComposerView
import me.yetone.alma.chat.ThreadModel
import me.yetone.alma.design.LocalDark
import me.yetone.alma.design.ProvideGlass
import me.yetone.alma.design.Theme
import me.yetone.alma.pairing.PairingStore
import me.yetone.alma.settings.SettingsView
import me.yetone.alma.support.L10n
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/** Only on a fresh, isolated debug emulator. No provider, real pairing or account. */
@RunWith(AndroidJUnit4::class)
class LiteSurfaceTest {
    @get:Rule val rule = createComposeRule()
    private val context get() = InstrumentationRegistry.getInstrumentation().targetContext
    private val previousLanguage = L10n.choice

    @Before fun isolate() {
        assumeTrue(BuildConfig.LITE_PROFILE)
        // Airplane-mode settings alone do not prove that the OS disconnected.
        // This fixture creates no socket and must never exercise an online device.
        val connectivity = requireNotNull(context.getSystemService(ConnectivityManager::class.java))
        val deadline = SystemClock.elapsedRealtime() + 15_000L
        while (connectivity.activeNetwork != null && SystemClock.elapsedRealtime() < deadline) {
            SystemClock.sleep(125L)
        }
        check(connectivity.activeNetwork == null) { "Use an offline emulator with no active network" }
        check(PairingStore.loadAll().isEmpty()) { "Run this fixture on a fresh unpaired emulator only" }
        rule.runOnUiThread { L10n.set(L10n.EN) }
    }

    @After fun restore() { rule.runOnUiThread { L10n.set(previousLanguage) } }

    private fun shot(name: String) {
        rule.waitForIdle()
        val dir = File(context.filesDir, "lite-shots").apply { mkdirs() }
        val bmp = requireNotNull(InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot())
        File(dir, "$name.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    @Test fun ordinaryComposerWorksWithoutVoice() {
        val app = AppModel()
        val model = ThreadModel.draft("lite-composer-fixture", null, app, lazy = true)
        rule.setContent {
            CompositionLocalProvider(LocalApp provides app, LocalDark provides false) {
                ProvideGlass {
                    Column(Modifier.fillMaxWidth().background(Theme.Personal.page)) { ComposerView(model) }
                }
            }
        }
        rule.waitForIdle()
        rule.onNodeWithTag("composerFieldMic").assertDoesNotExist()
        rule.onNode(hasSetTextAction()).performTextInput("A normal Lite chat")
        rule.onNode(hasSetTextAction() and hasText("A normal Lite chat")).assertExists()
        rule.onNodeWithContentDescription("Send").assertIsDisplayed()
        rule.onNodeWithTag("composerFieldMic").assertDoesNotExist()
        shot("composer")
    }

    @Test fun settingsKeepPairingAndNotificationsButNotVoiceOrHerdrUse() {
        val app = AppModel()
        rule.setContent {
            CompositionLocalProvider(LocalApp provides app, LocalDark provides false) {
                ProvideGlass { SettingsView(app) {} }
            }
        }
        rule.waitUntil(15_000) {
            rule.onAllNodes(hasText("Add a device"), useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty()
        }
        rule.onNodeWithText("Start Voice Chat", useUnmergedTree = true).assertDoesNotExist()
        rule.onNodeWithText("Read Alma's replies aloud", useUnmergedTree = true).assertDoesNotExist()
        rule.onNodeWithText("Use", useUnmergedTree = true).assertDoesNotExist()
        // The settings sheet has its own Compose root. A global screenshot
        // may capture its empty underlying activity on a slow emulator even
        // when the semantic assertions have passed. Capture the root that
        // actually contains the visible device row and reject blank frames.
        rule.onNodeWithText("Add a device", useUnmergedTree = true).assertIsDisplayed()
        val root = rule.onNode(
            isRoot() and hasAnyDescendant(hasText("Add a device")),
            useUnmergedTree = true
        )
        val dir = File(context.filesDir, "lite-shots").apply { mkdirs() }
        rule.waitForIdle()
        val bitmap = root.captureToImage().asAndroidBitmap()
        val colors = mutableSetOf<Int>()
        for (y in 0 until bitmap.height step 4) {
            for (x in 0 until bitmap.width step 4) {
                colors += bitmap.getPixel(x, y)
            }
        }
        assertTrue("Settings screenshot must contain actual rendered content", colors.size > 20)
        File(dir, "settings.png").outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    @Test fun oldWidgetActionsResolveToChatAndNewWidgetHasOneAction() {
        for (action in PendingShortcut.Action.entries) assertEquals(PendingShortcut.Action.NewChat, action.forProfile())
        rule.runOnUiThread {
            for (width in listOf(110, 250)) {
                val views = AlmaQuickChatWidgetProvider.buildRemoteViews(context, width)
                val view = views.apply(context, FrameLayout(context))
                assertNotNull(view.findViewById<View>(R.id.widget_lite_root))
                assertNull(view.findViewById<View>(R.id.widget_voice))
                assertNull(view.findViewById<View>(R.id.widget_agents))
                assertNull(view.findViewById<View>(R.id.widget_compact_voice))
                assertTrue(view.isClickable)
            }
        }
    }
}
