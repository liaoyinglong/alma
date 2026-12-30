package me.yetone.alma

import org.junit.Assert.assertEquals
import org.junit.Test

class LiteProfileTest {
    @Test fun voiceAvailabilityMatchesProductProfile() {
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.voiceAvailable)
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.channelsAvailable)
    }
}
