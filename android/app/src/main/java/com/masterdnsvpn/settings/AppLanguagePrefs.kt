package com.masterdnsvpn.settings

import android.content.Context
import android.content.SharedPreferences
import android.content.res.Configuration
import android.os.LocaleList
import dagger.hilt.android.qualifiers.ApplicationContext
import java.util.Locale
import javax.inject.Inject
import javax.inject.Singleton

/**
 * App language selection ("Language" setting).
 *
 * The app uses [androidx.activity.ComponentActivity] (Compose-only, no
 * AppCompat theme), where `AppCompatDelegate.setApplicationLocales` does NOT
 * apply locales by itself. Instead the activity:
 *  1. overrides its base context in [com.masterdnsvpn.MainActivity.attachBaseContext]
 *     with the saved locale (so the very first frame is localized), and
 *  2. calls [android.app.Activity.recreate] right after the user picks a new
 *     language so every screen re-reads localized resources.
 *
 * Supported languages:
 *  - en  English (default)
 *  - es  Spanish
 *  - it  Italian
 *  - fa  Persian
 *  - ru  Russian
 *  - zh  Chinese
 */
@Singleton
class AppLanguagePrefs @Inject constructor(
    @ApplicationContext private val ctx: Context,
) {
    companion object {
        private const val PREFS_NAME = "app_settings"
        private const val KEY_LANGUAGE = "app_language"
        private const val KEY_DISABLE_IPV6 = "disable_ipv6"

        /** Language tags offered in Settings, in display order. English first (default). */
        val SUPPORTED = listOf("en", "es", "it", "fa", "ru", "zh")

        val DEFAULT = "en"

        fun normalizeTag(tag: String): String = Lang.fromTag(tag).tag

        /** Default state of the global "Disable IPv6" toggle (ON). */
        const val DISABLE_IPV6_DEFAULT = true

        /** Update the Go locale only after the process has initialized gomobile. */
        internal fun setGoLanguageIfInitialized(
            languageTag: String,
            setLanguage: (String) -> Unit = {
                com.masterdnsvpn.gomobile.mobile.Mobile.setLanguage(it)
            },
        ): Boolean =
            GoNativeLanguageState.runIfInitialized {
                setLanguage(languageTag)
            }
    }

    enum class Lang(val tag: String, val nativeName: String?) {
        EN("en", "English"),
        ES("es", "Español"),
        IT("it", "Italiano"),
        FA("fa", null),
        RU("ru", "Русский"),
        ZH("zh", "中文");

        companion object {
            fun fromTag(tag: String): Lang {
                val baseTag = tag.trim().substringBefore('-').substringBefore('_')
                return entries.firstOrNull { it.tag.equals(baseTag, ignoreCase = true) } ?: EN
            }
        }
    }

    private val prefs: SharedPreferences =
        ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    /** The persisted language tag; [DEFAULT] when never set. */
    var tag: String
        get() = Lang.fromTag(prefs.getString(KEY_LANGUAGE, DEFAULT) ?: DEFAULT).tag
        private set(value) = prefs.edit().putString(KEY_LANGUAGE, Lang.fromTag(value).tag).apply()

    /** The active language as a [Lang] enum (defaults to English). */
    val lang: Lang get() = Lang.fromTag(tag)

    // ── Global "Disable IPv6" toggle (app Settings, applies to the TUN bridge)
    // ON (default): the DNS tunnel has no IPv6 egress, so AAAA answers are
    // stripped and IPv6 CONNECTs are fast-RST'd — apps like YouTube fall back
    // to IPv4 instantly instead of timing out with SOCKS5 code 3.

    var disableIPv6: Boolean
        get() = prefs.getBoolean(KEY_DISABLE_IPV6, DISABLE_IPV6_DEFAULT)
        set(value) = prefs.edit().putBoolean(KEY_DISABLE_IPV6, value).apply()

    /** Push the saved toggle into the Go TUN bridge (call before StartTunBridge). */
    fun applyDisableIPv6ToBridge() {
        GoNativeLanguageState.runIfInitialized {
            com.masterdnsvpn.gomobile.mobile.Mobile.setTunDisableIPv6(disableIPv6)
        }
    }

    /**
     * Wrap an activity base context with the saved locale. Called from
     * [com.masterdnsvpn.MainActivity.attachBaseContext] before onCreate.
     */
    fun wrapContext(base: Context): Context {
        val locale = Locale.forLanguageTag(tag)
        Locale.setDefault(locale)

        val config = Configuration(base.resources.configuration)
        config.setLocale(locale)
        config.setLocales(LocaleList(locale))
        // Explicitly derive layout direction from the selected locale.
        config.setLayoutDirection(locale)
        return base.createConfigurationContext(config)
    }

    /**
     * Change the app language. Returns true when the tag actually changed
     * (the caller should then call `recreate()` on the activity).
     */
    fun setLanguage(newTag: String): Boolean {
        val normalized = Lang.fromTag(newTag).tag
        val changed = normalized != tag
        if (changed) tag = normalized
        setGoLanguageIfInitialized(normalized)
        if (!changed) return false
        return true
    }

}
