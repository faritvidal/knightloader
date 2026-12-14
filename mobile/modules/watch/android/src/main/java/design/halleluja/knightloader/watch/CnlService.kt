package design.halleluja.knightloader.watch

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat

/**
 * CnlService keeps the app alive while it listens for Click'n'Load on
 * 127.0.0.1:9666. A page posts there while the browser is in front, and an app
 * Android has cached and frozen would never answer.
 */
class CnlService : Service() {
  override fun onBind(intent: Intent?): IBinder? = null

  override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
    val title = intent?.getStringExtra(EXTRA_TITLE).orEmpty()
    val text = intent?.getStringExtra(EXTRA_TEXT).orEmpty()
    try {
      ServiceCompat.startForeground(
        this,
        Notices.CNL_ID,
        Notices.listening(this, title, text),
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
          ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
        } else {
          0
        },
      )
    } catch (e: RuntimeException) {
      stopSelf()
    }
    // The listener lives in the app's JavaScript, which a restarted service
    // would not bring back.
    return START_NOT_STICKY
  }

  companion object {
    private const val EXTRA_TITLE = "knightloader.cnl.title"
    private const val EXTRA_TEXT = "knightloader.cnl.text"

    fun start(context: Context, title: String, text: String) {
      val intent = Intent(context, CnlService::class.java)
        .putExtra(EXTRA_TITLE, title)
        .putExtra(EXTRA_TEXT, text)
      ContextCompat.startForegroundService(context, intent)
    }

    fun stop(context: Context) {
      context.stopService(Intent(context, CnlService::class.java))
    }
  }
}
