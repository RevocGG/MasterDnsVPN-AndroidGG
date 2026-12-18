package com.masterdnsvpn.settings

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AppLanguagePrefsTest {
    @Test
    fun supportsPersianAndNormalizesPreviouslySavedTags() {
        assertTrue(AppLanguagePrefs.SUPPORTED.contains("fa"))
        assertEquals("fa", AppLanguagePrefs.normalizeTag("fa"))
        assertEquals("fa", AppLanguagePrefs.normalizeTag("fa-IR"))
        assertEquals("fa", AppLanguagePrefs.normalizeTag("fa_IR"))
        assertEquals(AppLanguagePrefs.Lang.FA, AppLanguagePrefs.Lang.fromTag("fa-IR"))
    }

    @Test
    fun retainsAllPreviouslySupportedLocales() {
        assertEquals(listOf("en", "es", "it", "fa", "ru", "zh"), AppLanguagePrefs.SUPPORTED)
    }
}