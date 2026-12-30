package me.yetone.alma

/** Product availability, independent of saved preferences and device pairing. */
object LiteProfile {
    val voiceAvailable: Boolean get() = !BuildConfig.LITE_PROFILE
}
