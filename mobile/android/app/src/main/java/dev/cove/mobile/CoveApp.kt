package dev.cove.mobile

import android.app.Application
import dev.cove.mobile.data.AndroidBiometricAuthenticator
import dev.cove.mobile.data.AndroidCovePrefsStore
import dev.cove.mobile.data.AndroidNotificationHelper
import dev.cove.mobile.i18n.CoveL10n
import dev.cove.mobile.store.CoveStore

class CoveApp : Application() {
    lateinit var biometricAuth: AndroidBiometricAuthenticator
        private set
    lateinit var store: CoveStore
        private set

    override fun onCreate() {
        super.onCreate()
        biometricAuth = AndroidBiometricAuthenticator()
        val prefs = AndroidCovePrefsStore(this)
        val notifier = AndroidNotificationHelper(this)
        store = CoveStore(
            client = null,
            prefs = prefs,
            authenticator = biometricAuth,
            notifier = notifier,
            l10nFactory = { lang -> CoveL10n.fromContext(this, lang) }
        )
    }
}
