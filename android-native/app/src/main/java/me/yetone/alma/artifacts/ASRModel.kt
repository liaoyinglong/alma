package me.yetone.alma.artifacts

import me.yetone.alma.support.Platform

// Shared model descriptors keep saved model IDs and paths stable. Lite does
// not open existing model files or consider any engine installed.
/** One model's files on Hugging Face and where they live on the phone. */
data class ASRModel(
    val id: String,
    val title: String,
    val repo: String,
    val folder: String,
    /** Smallest first: a partial download is resumed file by file, and the
     *  big file arriving last means "done". */
    val files: List<File>,
) {
    data class File(val name: String, val size: Long)

    val downloadSize: Long get() = files.sumOf { it.size }
    /** Kept out of backups (`isExcludedFromBackup` on iOS). */
    val directory: java.io.File get() = java.io.File(Platform.context.noBackupFilesDir, folder)
    fun path(name: String): String = java.io.File(directory, name).path
    val isInstalled: Boolean get() = me.yetone.alma.LiteProfile.voiceAvailable && files.isNotEmpty() && files.all { java.io.File(directory, it.name).exists() }

    companion object {
        /** The July 2024 export: the September 2025 one drops punctuation and
         *  number formatting, and clips the first syllable. */
        val senseVoice = ASRModel(
            id = "senseVoice", title = "SenseVoice-Small",
            repo = "csukuangfj/sherpa-onnx-sense-voice-zh-en-ja-ko-yue-2024-07-17",
            folder = "SenseVoice/int8-2024-07-17",
            files = listOf(File("tokens.txt", 315_894), File("model.int8.onnx", 239_233_841)),
        )

        val paraformer = ASRModel(
            id = "paraformer", title = "Streaming Paraformer",
            repo = "csukuangfj/sherpa-onnx-streaming-paraformer-bilingual-zh-en",
            folder = "Paraformer/streaming-bilingual-zh-en-int8",
            files = listOf(
                File("tokens.txt", 75_756), File("decoder.int8.onnx", 71_664_561),
                File("encoder.int8.onnx", 165_462_184),
            ),
        )

        val fireRed = ASRModel(
            id = "fireRed", title = "FireRedASR-AED-L",
            repo = "csukuangfj/sherpa-onnx-fire-red-asr-large-zh_en-2025-02-16",
            folder = "FireRedASR/large-zh_en-int8-2025-02-16",
            files = listOf(
                File("tokens.txt", 71_448), File("decoder.int8.onnx", 445_469_383),
                File("encoder.int8.onnx", 1_293_430_814),
            ),
        )

        val punctuation = ASRModel(
            id = "punctuation", title = "CT-Transformer Punctuation",
            repo = "csukuangfj/sherpa-onnx-punct-ct-transformer-zh-en-vocab272727-2024-04-12",
            folder = "Punctuation/ct-transformer-zh-en-2024-04-12",
            files = listOf(File("model.onnx", 294_372_519)),
        )
    }
}
