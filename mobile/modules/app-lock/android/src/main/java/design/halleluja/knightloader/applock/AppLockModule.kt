package design.halleluja.knightloader.applock

import android.app.Activity
import android.app.KeyguardManager
import android.os.SystemClock
import android.view.WindowManager
import expo.modules.kotlin.Promise
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/**
 * The phone's own screen lock as the app lock. The device credential dialog
 * covers PIN, pattern, password and fingerprint without a biometric library.
 */
class AppLockModule : Module() {
  private var pending: Promise? = null

  override fun definition() = ModuleDefinition {
    Name("KnightAppLock")

    // isKeyguardSecure would also accept a lock that is only a swipe.
    Function("hasDeviceLock") {
      keyguard()?.isDeviceSecure ?: false
    }

    AsyncFunction("confirm") { title: String, detail: String, promise: Promise ->
      val activity = appContext.currentActivity
      val keyguard = keyguard()
      if (activity == null || keyguard == null || !keyguard.isDeviceSecure) {
        promise.reject("lock", "there is no screen lock to ask for", null)
        return@AsyncFunction
      }
      @Suppress("DEPRECATION")
      val intent = keyguard.createConfirmDeviceCredentialIntent(title, detail)
      if (intent == null) {
        promise.reject("lock", "this phone will not ask for its own lock", null)
        return@AsyncFunction
      }
      // A second ask settles the first, which would otherwise never resolve.
      pending?.reject("lock", "another unlock was already being asked for", null)
      pending = promise
      try {
        activity.startActivityForResult(intent, REQUEST)
      } catch (e: Exception) {
        pending = null
        promise.reject("lock", e.message ?: "could not ask for the lock", e)
      }
    }

    Function("hideContent") { on: Boolean ->
      val activity = appContext.currentActivity ?: return@Function
      activity.runOnUiThread {
        if (on) {
          activity.window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        } else {
          activity.window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        }
      }
    }

    Function("elapsed") {
      SystemClock.elapsedRealtime().toDouble()
    }

    OnActivityResult { _: Activity, payload ->
      if (payload.requestCode != REQUEST) return@OnActivityResult
      val waiting = pending ?: return@OnActivityResult
      pending = null
      waiting.resolve(payload.resultCode == Activity.RESULT_OK)
    }
  }

  private fun keyguard() = appContext.reactContext?.getSystemService(KeyguardManager::class.java)

  private companion object {
    const val REQUEST = 8423
  }
}
