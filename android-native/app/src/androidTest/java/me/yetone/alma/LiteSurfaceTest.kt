package me.yetone.alma

import android.content.res.Configuration
import android.graphics.Bitmap
import android.net.ConnectivityManager
import android.os.SystemClock
import android.view.View
import android.widget.FrameLayout
import androidx.compose.foundation.background
import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createAndroidComposeRule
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
    @get:Rule val rule = createAndroidComposeRule<ComponentActivity>()
    private val context get() = InstrumentationRegistry.getInstrumentation().targetContext
    private val previousLanguage = L10n.choice
    private val captureVisual get() = InstrumentationRegistry.getArguments().getString("almaCaptureVisual") == "true"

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
        if (captureVisual) shot("composer")
    }

    @Test fun settingsKeepPairingAndNotificationsButNotVoiceOrHerdrUse() {
        val app = AppModel()
        // Match SheetLayerTest's actual phone window. IosSheet decides between
        // a PageLayer and a separate window when it first composes, so wait
        // for a focused activity before opening it, just as the real app does.
        val previousKeyboard = rule.activity.resources.configuration.keyboard
        rule.runOnUiThread {
            androidx.core.view.WindowCompat.setDecorFitsSystemWindows(rule.activity.window, false)
            @Suppress("DEPRECATION")
            rule.activity.window.setSoftInputMode(android.view.WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE)
            rule.activity.resources.configuration.keyboard = Configuration.KEYBOARD_NOKEYS
        }
        var open by mutableStateOf(false)
        try {
            rule.waitUntil(5_000) { rule.runOnUiThread { rule.activity.hasWindowFocus() } }
            rule.setContent {
                CompositionLocalProvider(LocalApp provides app, LocalDark provides false) {
                    ProvideGlass {
                        // Uniform underlay, not a fake settings screen. Its
                        // pixels cannot satisfy the settings capture check.
                        Box(Modifier.fillMaxSize().background(Theme.Surface.grouped))
                        if (open) SettingsView(app) { open = false }
                    }
                }
            }
            rule.waitForIdle()
            rule.runOnUiThread { open = true }
            rule.mainClock.advanceTimeBy(1_500)
            rule.waitForIdle()
            rule.waitUntil(15_000) {
                rule.onAllNodes(hasText("Add a device"), useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty()
            }
            rule.onNodeWithText("Start Voice Chat", useUnmergedTree = true).assertDoesNotExist()
            rule.onNodeWithText("Read Alma's replies aloud", useUnmergedTree = true).assertDoesNotExist()
            rule.onNodeWithText("Use", useUnmergedTree = true).assertDoesNotExist()
            rule.onNodeWithText("Add a device", useUnmergedTree = true).assertIsDisplayed()
            if (captureVisual) settingsShot()
        } finally {
            rule.runOnUiThread {
                open = false
                rule.activity.resources.configuration.keyboard = previousKeyboard
            }
        }
    }

    private fun settingsShot() {
        // Real device screenshot, after the sheet's animation and the
        // Android compositor's draw. Check the whole content and the actual
        // visible row, not merely the status bar or the sheet's outline.
        val dir = File(context.filesDir, "lite-shots").apply { mkdirs() }
        val rejected = File(context.filesDir, "lite-shot-diagnostics").apply { mkdirs() }
        val row = rule.onNodeWithText("Add a device", useUnmergedTree = true)
        var reason = "No screenshot"
        repeat(8) {
            rule.mainClock.advanceTimeBy(250)
            rule.waitForIdle()
            SystemClock.sleep(200)
            row.assertIsDisplayed()
            val bounds = row.fetchSemanticsNode().boundsInWindow
            val origin = rule.runOnUiThread {
                IntArray(2).also { rule.activity.window.decorView.getLocationOnScreen(it) }
            }
            val screenshot = InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
            if (screenshot != null) {
                val bitmap = requireNotNull(screenshot.copy(Bitmap.Config.ARGB_8888, false))
                screenshot.recycle()
                fun colors(left: Int, top: Int, right: Int, bottom: Int): Int {
                    val x = left.coerceIn(0, bitmap.width)
                    val y = top.coerceIn(0, bitmap.height)
                    val w = right.coerceIn(x, bitmap.width) - x
                    val h = bottom.coerceIn(y, bitmap.height) - y
                    if (w == 0 || h == 0) return 0
                    val pixels = IntArray(w * h)
                    bitmap.getPixels(pixels, 0, w, x, y, w, h)
                    return pixels.toSet().size
                }
                val bodyColors = colors(bitmap.width / 12, bitmap.height / 10, bitmap.width * 11 / 12, bitmap.height * 9 / 10)
                val rowColors = colors(bounds.left.toInt() + origin[0], bounds.top.toInt() + origin[1],
                    bounds.right.toInt() + origin[0], bounds.bottom.toInt() + origin[1])
                reason = "settings pixels: body=$bodyColors row=$rowColors bounds=$bounds"
                if (bodyColors > 20 && rowColors > 4) {
                    File(dir, "settings.png").outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
                    bitmap.recycle()
                    return
                }
                // Keep the rejected frame separate for diagnostics, not as
                // a passing screenshot or a deliverable.
                File(rejected, "settings-rejected.png").outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
                bitmap.recycle()
            }
        }
        assertTrue("Settings screenshot must contain actual rendered content: $reason", false)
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
