package me.yetone.alma.artifacts

import me.yetone.alma.BuildConfig
import me.yetone.alma.LiteProfile
import org.junit.Assert.assertFalse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class LocalASRProfileBoundaryTest {
    @Test fun nativeBindingExistsOnlyInFullClasspath() {
        val present = runCatching {
            // Do not initialize JNI in either profile; inspect the actual classpath.
            Class.forName("com.k2fsa.sherpa.onnx.OfflineRecognizer", false, javaClass.classLoader)
        }.isSuccess
        assertEquals(!BuildConfig.LITE_PROFILE, present)
        val downloader = runCatching {
            Class.forName("me.yetone.alma.artifacts.ModelFetch", false, javaClass.classLoader)
        }.isSuccess
        assertEquals(!BuildConfig.LITE_PROFILE, downloader)
    }

    @Test fun liteStaleSpeechSettingsCannotLoadOrFetchModels() {
        if (!BuildConfig.LITE_PROFILE) return
        assertFalse(LiteProfile.voiceAvailable)
        assertFalse(Dictation.authorized()) // no Android permission service call
        Dictation.prewarm() // no permission/model check or prewarm thread
        assertFalse(AlmaEngine.canRescore)
        assertFalse(AlmaEngine.couldRescore)
        for (model in listOf(ASRModel.senseVoice, ASRModel.paraformer, ASRModel.fireRed, ASRModel.punctuation)) {
            assertFalse(model.isInstalled) // even if Full model files exist on disk
            ASRDownloads.start(model)
            ASRDownloads.start(model, quietly = true)
            ASRDownloads.cancel(model)
            ASRDownloads.remove(model) // no data deletion in the Lite boundary
            assertEquals(ASRDownloads.Status.Missing, ASRDownloads.status(model))
            assertFalse(LocalRecognizers.isLoaded(model))
        }
        assertThrows(UnsupportedOperationException::class.java) {
            OfflineASR.senseVoice()
        }
    }
}
