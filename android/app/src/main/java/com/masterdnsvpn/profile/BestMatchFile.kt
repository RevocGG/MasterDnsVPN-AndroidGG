package com.masterdnsvpn.profile

import java.io.File

/** Reads the persisted Best Match resolver cache without loading the Go library. */
internal object BestMatchFile {
    private const val RELATIVE_PATH = "_best_match/best_match_resolvers.txt"

    fun read(filesDir: File): String = try {
        parse(File(filesDir, RELATIVE_PATH).readText())
    } catch (_: Exception) {
        ""
    }

    internal fun parse(contents: String): String = contents.lineSequence()
        .map(String::trim)
        .filter { it.isNotEmpty() && !it.startsWith("#") }
        .joinToString("\n")
}