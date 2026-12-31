package me.yetone.alma

/** OS entry points are separate, but paired servers and in-message references
 * retain Alma's protocol. The OS only registers the fork's own scheme. */
object ClientIdentity {
    val name: String get() = if (BuildConfig.FORK_CLIENT) "D-Alma" else "Alma"
    fun protocolLink(raw: String): String =
        if (BuildConfig.FORK_CLIENT && raw.startsWith("d-alma://", ignoreCase = true))
            "alma://" + raw.substring("d-alma://".length)
        else raw
}
