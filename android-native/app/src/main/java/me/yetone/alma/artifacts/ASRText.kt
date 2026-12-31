package me.yetone.alma.artifacts

// Pure text formatting shared by both profiles; contains no ASR engine.
/** FireRedASR writes English in capitals (昨天是 MONDAY TODAY IS…):
 *  lower-case an all-capital word unless it reads as an acronym (PR,
 *  E S, API), that is, up to three letters, not a common word, and not
 *  inside a run of words being lower-cased (THE DAY AFTER). */
internal fun asrLowercasingShouts(text: String): String {
    // Words and what lies between them, alternating, starting with a gap.
    val gaps = mutableListOf(StringBuilder())
    val words = mutableListOf<StringBuilder>()
    for (ch in text) {
        if (ch.code < 128 && ch.isLetter()) {
            if (words.size < gaps.size) words.add(StringBuilder())
            words.last().append(ch)
        } else {
            if (gaps.size == words.size) gaps.add(StringBuilder())
            gaps.last().append(ch)
        }
    }
    val w = words.map { it.toString() }
    val g = gaps.map { it.toString() }
    val shouting = w.map { it == it.uppercase() }
    val lower = BooleanArray(w.size) { shouting[it] && (w[it].length >= 4 || w[it] in commonShort) }
    // Spread along a phrase: neighbours apart by spaces alone.
    var changed = true
    while (changed) {
        changed = false
        for (i in w.indices) {
            if (lower[i] || !shouting[i]) continue
            val joinedBefore = i > 0 && lower[i - 1] && g[i].all { it == ' ' }
            val joinedAfter = i + 1 < w.size && lower[i + 1] && g[i + 1].all { it == ' ' }
            if (joinedBefore || joinedAfter) {
                lower[i] = true
                changed = true
            }
        }
    }
    val out = StringBuilder()
    for (i in g.indices) {
        out.append(g[i])
        if (i < w.size) out.append(if (lower[i]) w[i].lowercase() else w[i])
    }
    return out.toString()
}

private val commonShort = setOf(
    "A", "I", "AN", "AM", "AS", "AT", "BE", "BY", "DO", "GO", "HE", "IF", "IN", "IS", "IT", "ME", "MY", "NO",
    "OF", "OK", "ON", "OR", "SO", "TO", "UP", "US", "WE", "AND", "ARE", "BUT", "CAN", "DID", "FOR", "GET",
    "HAS", "HOW", "ITS", "LET", "NOT", "NOW", "OUR", "OUT", "SEE", "SHE", "THE", "TOO", "TRY", "USE", "WAS",
    "WHO", "WHY", "YES", "YOU",
)

/** Stretches of Chinese run together; stretches of a spaced language get a
 *  space between them. */
internal fun joinStretches(a: String, b: String): String {
    if (a.isEmpty()) return b
    if (b.isEmpty()) return a
    val spaced = a.last().code < 128 && b.first().code < 128
    return if (spaced) "$a $b" else a + b
}
