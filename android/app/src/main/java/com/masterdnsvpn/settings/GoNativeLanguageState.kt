package com.masterdnsvpn.settings

/** Process-local state for ordering the first gomobile call after locale setup. */
internal object GoNativeLanguageState {
    @Volatile
    private var initialized = false

    @Synchronized
    fun initialize(languageTag: String, setLanguage: (String) -> Unit) {
        if (initialized) return
        setLanguage(languageTag)
        initialized = true
    }

    @Synchronized
    fun runIfInitialized(action: () -> Unit): Boolean {
        if (!initialized) return false
        action()
        return true
    }

    internal fun isInitializedForTests(): Boolean = initialized

    @Synchronized
    internal fun resetForTests() {
        initialized = false
    }
}