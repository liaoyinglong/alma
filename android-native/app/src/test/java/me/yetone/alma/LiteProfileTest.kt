package me.yetone.alma

import org.junit.Assert.assertEquals
import org.junit.Test

class LiteProfileTest {
    @Test fun separateClientIdentityAndSharedReferences() {
        assertEquals(if (BuildConfig.FORK_CLIENT) "com.liaoyinglong.dalma" else "me.yetone.alma", BuildConfig.APPLICATION_ID)
        assertEquals(if (BuildConfig.FORK_CLIENT) "D-Alma" else "Alma", ClientIdentity.name)
        assertEquals("alma://thread/t", ClientIdentity.protocolLink("alma://thread/t"))
        assertEquals(if (BuildConfig.FORK_CLIENT) "alma://thread/t" else "d-alma://thread/t", ClientIdentity.protocolLink("d-alma://thread/t"))
        val link = "alma://connect?u=https%3A%2F%2Fexample.invalid&k=synthetic&e2e=1"
        assertEquals("synthetic", me.yetone.alma.pairing.PairingLink.parse(link)?.code)
        assertEquals(if (BuildConfig.FORK_CLIENT) "synthetic" else null,me.yetone.alma.pairing.PairingLink.parse(link.replace("alma://","d-alma://"))?.code)
    }

    @Test fun voiceAvailabilityMatchesProductProfile() {
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.voiceAvailable)
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.channelsAvailable)
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.personalAvailable)
        assertEquals(!BuildConfig.LITE_PROFILE, LiteProfile.herdrAvailable)
    }

    @Test fun herdrPaneRestoreKeepsChatAndIndependentBoard() {
        val ids = listOf(me.yetone.alma.agents.AgentRoute.HOME, me.yetone.alma.agents.AgentRoute.pane("old"), "saved-chat", me.yetone.alma.agents.AgentRoute.BOARDS)
        val actual = me.yetone.alma.threads.NavRestore.sanitizeIds(ids, false) { false }
        assertEquals(if (LiteProfile.herdrAvailable) ids else listOf("saved-chat", me.yetone.alma.agents.AgentRoute.BOARDS), actual)
    }

    @Test fun oldHomeRouteDoesNotHideRegularChat() {
        val home = me.yetone.alma.personal.PersonalRoute.HOME
        val ids = me.yetone.alma.threads.NavRestore.sanitizeIds(listOf(home, "saved-chat"), false) { false }
        assertEquals(if (LiteProfile.personalAvailable) listOf(home, "saved-chat") else listOf("saved-chat"), ids)
    }
}
