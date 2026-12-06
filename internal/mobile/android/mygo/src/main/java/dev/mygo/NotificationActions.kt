package dev.mygo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.RemoteInput
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.graphics.drawable.Icon
import android.os.Build

/**
 * The buttons and the reply field of notifications (NotifyCall's actions),
 * and the receiver that hands what the user picked to Go
 * (Event.notificationAction).
 *
 * An action picked while Go runs reaches it at once. One picked after the
 * process ended waits in the app's preferences until Go starts again, as a
 * tapped notification does: Android 12 and later let no receiver open an
 * Activity, and Go starts only with one.
 */
object NotificationActions {
    const val EXTRA_ID = "mygo.notification"
    const val EXTRA_ACTION = "mygo.notification.action"
    const val REPLY_KEY = "mygo.notification.reply"
    private const val PENDING = "mygo.notification.pending"

    /** Set once Go's main runs in this process. */
    @Volatile var goStarted = false

    /** The last call of each notification shown, to show it again after a reply. */
    private val shown = HashMap<String, NotifyCall>()

    /** The app's status bar icon: ic_stat_mygo when the build wrote one, else the launcher icon. */
    @android.annotation.SuppressLint("DiscouragedApi")
    fun smallIcon(ctx: Context): Int {
        val id = ctx.resources.getIdentifier("ic_stat_mygo", "drawable", ctx.packageName)
        return if (id != 0) id else ctx.applicationInfo.icon
    }

    fun channel(nm: NotificationManager, name: String, c: NotifyCall): String {
        // Level: 0 active, 1 passive, 2 time-sensitive.
        val (id, importance) = when {
            // Passive waits in the shade alone: no status bar icon, sound or pop-up.
            c.level == 1L -> "mygo.passive" to NotificationManager.IMPORTANCE_MIN
            c.silent -> "mygo.silent" to NotificationManager.IMPORTANCE_LOW
            c.level == 2L -> "mygo.urgent" to NotificationManager.IMPORTANCE_HIGH
            else -> "mygo" to NotificationManager.IMPORTANCE_DEFAULT
        }
        if (nm.getNotificationChannel(id) == null) nm.createNotificationChannel(NotificationChannel(id, name, importance))
        return id
    }

    /** Adds c's actions to b, and keeps c to show again after a reply. */
    fun addActions(ctx: Context, b: Notification.Builder, id: String, c: NotifyCall) {
        synchronized(shown) { shown[id] = c }
        for (i in c.actionIDs.indices) {
            val action = c.actionIDs[i]
            val flags = c.actionFlags.getOrElse(i) { "" }
            val title = c.actionTitles.getOrElse(i) { action }
            val input = 'i' in flags
            // Request codes differ per notification and action, or Android
            // gives one PendingIntent for all.
            val code = "$id|$action".hashCode()
            val pi = if ('f' in flags && !input) {
                val open = Intent(ctx, MyGoActivity::class.java).putExtra(EXTRA_ID, id).putExtra(EXTRA_ACTION, action)
                    .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
                PendingIntent.getActivity(ctx, code, open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            } else {
                val i2 = Intent(ctx, NotificationActionReceiver::class.java).putExtra(EXTRA_ID, id).putExtra(EXTRA_ACTION, action)
                // A reply's intent must be mutable: the system adds the text.
                val mut = if (input) PendingIntent.FLAG_MUTABLE else PendingIntent.FLAG_IMMUTABLE
                PendingIntent.getBroadcast(ctx, code, i2, mut or PendingIntent.FLAG_UPDATE_CURRENT)
            }
            val ab = Notification.Action.Builder(Icon.createWithResource(ctx, ctx.applicationInfo.icon), title, pi)
            if (input) {
                val hint = c.actionPlaceholders.getOrElse(i) { "" }.ifEmpty { title }
                ab.addRemoteInput(RemoteInput.Builder(REPLY_KEY).setLabel(hint).build())
            }
            if ('a' in flags && Build.VERSION.SDK_INT >= 31) ab.setAuthenticationRequired(true)
            if ('d' in flags && Build.VERSION.SDK_INT >= 28) ab.setSemanticAction(Notification.Action.SEMANTIC_ACTION_DELETE)
            if (input && Build.VERSION.SDK_INT >= 28) ab.setSemanticAction(Notification.Action.SEMANTIC_ACTION_REPLY)
            b.addAction(ab.build())
        }
    }

    /**
     * Shows the notification again with the reply under it and no buttons:
     * Android shows a spinner on a sent reply until the app posts again.
     * The app replaces it once it has sent the answer.
     */
    fun settleReply(ctx: Context, id: String, text: String) {
        val c = synchronized(shown) { shown[id] } ?: return
        val nm = ctx.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val b = Notification.Builder(ctx, channel(nm, ctx.applicationInfo.loadLabel(ctx.packageManager).toString(), c))
            .setSmallIcon(smallIcon(ctx))
            .setContentTitle(c.title)
            .setContentText(c.body)
            .setOnlyAlertOnce(true)
            .setRemoteInputHistory(arrayOf<CharSequence>(text))
        if (c.group.isNotEmpty()) b.setGroup(c.group)
        if (c.subtitle.isNotEmpty()) b.setSubText(c.subtitle)
        nm.notify(id, 0, b.build())
    }

    /** Hands an action to Go, or keeps it for the next start. */
    fun deliver(ctx: Context, id: String, action: String, text: String) {
        if (goStarted) {
            android.os.Handler(android.os.Looper.getMainLooper()).post { Go.send(Event.notificationAction(id, action, text)) }
            return
        }
        val p = ctx.getSharedPreferences(PENDING, Context.MODE_PRIVATE)
        val n = p.getInt("n", 0)
        p.edit().putString("id$n", id).putString("action$n", action).putString("text$n", text).putInt("n", n + 1).apply()
    }

    /** Sends Go the actions kept while it did not run. Main thread, after Go starts. */
    fun flush(ctx: Context) {
        val p = ctx.getSharedPreferences(PENDING, Context.MODE_PRIVATE)
        val n = p.getInt("n", 0)
        if (n == 0) return
        for (i in 0 until n) {
            Go.send(Event.notificationAction(p.getString("id$i", "") ?: "", p.getString("action$i", "") ?: "", p.getString("text$i", "") ?: ""))
        }
        p.edit().clear().apply()
    }
}

/** Receives the actions of notifications that do not open the app. */
class NotificationActionReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        val id = intent.getStringExtra(NotificationActions.EXTRA_ID) ?: return
        val action = intent.getStringExtra(NotificationActions.EXTRA_ACTION) ?: return
        val text = RemoteInput.getResultsFromIntent(intent)?.getCharSequence(NotificationActions.REPLY_KEY)?.toString() ?: ""
        if (text.isNotEmpty()) NotificationActions.settleReply(ctx, id, text)
        NotificationActions.deliver(ctx, id, action, text)
    }
}
