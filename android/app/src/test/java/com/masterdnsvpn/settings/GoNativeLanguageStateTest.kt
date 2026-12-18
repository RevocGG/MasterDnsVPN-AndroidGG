package com.masterdnsvpn.settings

import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class GoNativeLanguageStateTest {
    @Before
    fun resetBeforeTest() {
        GoNativeLanguageState.resetForTests()
    }

    @After
    fun resetAfterTest() {
        GoNativeLanguageState.resetForTests()
    }

    @Test
    fun languagePreferenceDoesNotTouchGoBeforeNativeInitialization() {
        var touchedGo = false

        val ran = AppLanguagePrefs.setGoLanguageIfInitialized("fa") {
            touchedGo = true
        }

        assertFalse(ran)
        assertFalse(touchedGo)
        assertFalse(GoNativeLanguageState.isInitializedForTests())
    }

    @Test
    fun selectedLanguageIsSynchronizedBeforeFirstGoCall() {
        val order = mutableListOf<String>()

        GoNativeLanguageState.initialize("fa") { tag -> order.add("locale:$tag") }
        GoNativeLanguageState.runIfInitialized { order.add("native-call") }
        AppLanguagePrefs.setGoLanguageIfInitialized("ru") { tag -> order.add("locale:$tag") }

        assertEquals(listOf("locale:fa", "native-call", "locale:ru"), order)
        assertTrue(GoNativeLanguageState.isInitializedForTests())
    }
}