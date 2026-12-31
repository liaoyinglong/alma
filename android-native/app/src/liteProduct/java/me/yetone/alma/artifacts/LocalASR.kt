package me.yetone.alma.artifacts

/**
 * Profile boundary for the disabled on-device speech product. The Lite
 * source set does not compile the Full native bindings, model downloader,
 * recognizers or decoder pipes. Shared UI interfaces fail closed if a stale
 * saved preference or unexpected caller reaches them. No network, JNI,
 * microphone or model-file access is performed here.
 */
private fun unavailable(): Nothing = throw UnsupportedOperationException("Local speech recognition is not available in Lite")

object ASRDownloads {
    sealed class Status {
        data object Missing : Status()
        data class Downloading(val fraction: Double) : Status()
        data object Ready : Status()
        data class Failed(val message: String) : Status()
    }

    fun status(model: ASRModel): Status = Status.Missing
    fun start(model: ASRModel, quietly: Boolean = false) = Unit
    fun cancel(model: ASRModel) = Unit
    // Existing model files may belong to another profile. Never delete them.
    fun remove(model: ASRModel) = Unit
}

object LocalRecognizers {
    fun hold(model: ASRModel) = Unit
    fun release(model: ASRModel) = Unit
    fun unloadAll() = Unit
    fun isLoaded(model: ASRModel): Boolean = false
}

class OfflineASR private constructor() {
    companion object {
        fun senseVoice(): OfflineASR = unavailable()
        fun fireRed(): OfflineASR = unavailable()
        fun lowercasingShouts(text: String): String = asrLowercasingShouts(text)
    }
    fun transcribe(samples: FloatArray): String = unavailable()
}

class Punctuator private constructor() {
    companion object { fun shared(): Punctuator = unavailable() }
}

class StreamingASR private constructor() {
    companion object { fun shared(): StreamingASR = unavailable() }
}

class OfflinePipe private constructor() : DictationPipe {
    companion object {
        fun senseVoice(): OfflinePipe = unavailable()
        fun fireRed(): OfflinePipe = unavailable()
    }
    override suspend fun start(onText: (String) -> Unit, onLevel: (Double) -> Unit, onError: (String) -> Unit): Unit = unavailable()
    override fun stop() = Unit
}

class StreamingPipe : DictationPipe {
    override suspend fun start(onText: (String) -> Unit, onLevel: (Double) -> Unit, onError: (String) -> Unit): Unit = unavailable()
    override fun stop() = Unit
}
