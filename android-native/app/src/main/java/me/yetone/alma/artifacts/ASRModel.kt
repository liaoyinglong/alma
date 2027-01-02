package me.yetone.alma.artifacts

import me.yetone.alma.support.Platform

// Shared model descriptors keep saved model IDs and paths stable. Lite does
// not open existing model files or consider any engine installed.
/** One model's files on Hugging Face (and ModelScope, which carries the
 *  same ones) and where they live on the phone. */
data class ASRModel(
    val id: String,
    val title: String,
    val repo: String,
    /** Its name on ModelScope. */
    val mirror: String,
    val folder: String,
    /** Smallest first: a partial download is resumed file by file, and the
     *  big file arriving last means "done". */
    val files: List<File>,
) {
    data class File(val name: String, val size: Long, val sha256: String)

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
            mirror = "pengzhendong/sherpa-onnx-sense-voice-zh-en-ja-ko-yue",
            folder = "SenseVoice/int8-2024-07-17",
            files = listOf(
                File("tokens.txt", 315_894, "f449eb28dc567533d7fa59be34e2abca8784f771850c78a47fb731a31429a1dc"),
                File("model.int8.onnx", 239_233_841, "c71f0ce00bec95b07744e116345e33d8cbbe08cef896382cf907bf4b51a2cd51"),
            ),
        )

        val paraformer = ASRModel(
            id = "paraformer", title = "Streaming Paraformer",
            repo = "csukuangfj/sherpa-onnx-streaming-paraformer-bilingual-zh-en",
            mirror = "pengzhendong/sherpa-onnx-streaming-paraformer-bilingual-zh-en",
            folder = "Paraformer/streaming-bilingual-zh-en-int8",
            files = listOf(
                File("tokens.txt", 75_756, "59aba8873a2ed1e122c25fee421e25f283b63290efbde85c1f01a853d83cb6e6"),
                File("decoder.int8.onnx", 71_664_561, "f3cca9f77bb9d93c8fcbfb63ae617b6b1ee96818df3aa3b151c40658fe38594f"),
                File("encoder.int8.onnx", 165_462_184, "81a70226a8934e6ed92aa1d4fc486b428b5398e2f2619ed4897b7294cab90e9a"),
            ),
        )

        val fireRed = ASRModel(
            id = "fireRed", title = "FireRedASR-AED-L",
            repo = "csukuangfj/sherpa-onnx-fire-red-asr-large-zh_en-2025-02-16",
            mirror = "csukuangfj/sherpa-onnx-fire-red-asr-large-zh_en-2025-02-16",
            folder = "FireRedASR/large-zh_en-int8-2025-02-16",
            files = listOf(
                File("tokens.txt", 71_448, "6907215aeb034f6926b26bf8abfd650f756781622480a2342ec1f29b2072cafe"),
                File("decoder.int8.onnx", 445_469_383, "c08b9d0297ed17ad84087085e27a4adedcc4e8b3ef14770369f1665681cc507d"),
                File("encoder.int8.onnx", 1_293_430_814, "e60cfef737a0ea324846a64eca8b9dae35898f353f4e34b62ad7e536e2d86add"),
            ),
        )

        val punctuation = ASRModel(
            id = "punctuation", title = "CT-Transformer Punctuation",
            repo = "csukuangfj/sherpa-onnx-punct-ct-transformer-zh-en-vocab272727-2024-04-12",
            mirror = "csukuangfj/sherpa-onnx-punct-ct-transformer-zh-en-vocab272727-2024-04-12",
            folder = "Punctuation/ct-transformer-zh-en-2024-04-12",
            files = listOf(File("model.onnx", 294_372_519, "e93593a6dbd69a07f8734ef269dbe861a379755f8d1c8354719432116f2c44bd")),
        )
    }
}
