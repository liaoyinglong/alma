package me.yetone.alma

import org.junit.Assert.assertEquals
import org.junit.Test

class LiteProfileTest {
    @Test fun voiceAvailabilityMatchesProductProfile() {
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.voiceAvailable)
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.channelsAvailable)
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.personalAvailable)
    }

    @Test fun oldHomeRouteDoesNotHideRegularChat() {
        val home = me.yetone.alma.personal.PersonalRoute.HOME
        val ids = me.yetone.alma.threads.NavRestore.sanitizeIds(listOf(home, "saved-chat"), false) { false }
        assertEquals(if (LiteProfile.personalAvailable) listOf(home, "saved-chat") else listOf("saved-chat"), ids)
    }
}
