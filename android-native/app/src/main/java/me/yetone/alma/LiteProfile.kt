package me.yetone.alma

/** Product availability, independent of saved preferences and device pairing. */
object LiteProfile {
    val channelsAvailable: Boolean get() = !BuildConfig.LITE_PROFILE
    val voiceAvailable: Boolean get() = !BuildConfig.LITE_PROFILE
}
