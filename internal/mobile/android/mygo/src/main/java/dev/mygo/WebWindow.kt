// Windows showing web pages, in Android's WebView.

package dev.mygo

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.os.Message
import android.view.View
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.webkit.ProxyConfig
import androidx.webkit.ProxyController
import androidx.webkit.ScriptHandler
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.security.SecureRandom
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong

class WebWindow(context: Context, c: CreateWindowCall) : HostWindow(context, c.id) {
    private val frame = FrameLayout(context)
    override val view: View get() = frame
    val web = WebView(context)
    /** Whether the page slows down while it can't be seen: not with ThrottlingOff. */
    val throttles = !c.noBackgroundThrottling
    private val schemes = c.schemes.toSet()
    private var scripts = ArrayList<ScriptHandler>()
    private var defaultUA = ""
    private var suffix = c.userAgentSuffix
    private val untrusted = c.untrusted
    private val onlyOrigins = c.onlyOrigins
    /** The scripts of callAsync without their result yet: each request, by a name no page can guess. */
    private val calls = ConcurrentHashMap<String, Long>()
    private val bodies = Bodies()
    /** The page's first load, until the web view's network is held to onlyOrigins. */
    private var waitingLoad: (() -> Unit)? = null
    private var held = onlyOrigins.isEmpty()
    private val originProxy = c.originProxy
    private var closed = false
    /** The web views that take the URL of a page's new window, until they have it. */
    private val probes = HashSet<WebView>()
    /** The file input of an untrusted page that waits for the app's answer. */
    private var asked: AskedFiles? = null
    private var asks = 0L
    private val ui = Handler(Looper.getMainLooper())
    /** Whether the web view showed a page, which it keeps in a new Activity. */
    var pageShown = false
        private set

    init {
        if (!held && !OriginLock.supported) {
            throw UnsupportedOperationException("the web view of this phone cannot hold a page to its origins; update Android System WebView")
        }
        val s = web.settings
        s.javaScriptEnabled = true
        s.domStorageEnabled = true
        s.databaseEnabled = true
        s.mediaPlaybackRequiresUserGesture = !c.autoplay
        s.setSupportMultipleWindows(true)
        s.javaScriptCanOpenWindowsAutomatically = true
        s.setSupportZoom(c.pinchZoom)
        s.builtInZoomControls = c.pinchZoom
        s.displayZoomControls = false
        defaultUA = s.userAgentString
        setUserAgent(c.userAgent)
        WebView.setWebContentsDebuggingEnabled(c.inspectable)
        web.addJavascriptInterface(Bridge(this), "mygoAndroid")
        web.webViewClient = Client()
        web.webChromeClient = Chrome()
        setScripts(c.scripts, c.scriptFlags)
        if (WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            WebViewCompat.addDocumentStartJavaScript(web, Schemes.bodyScript, setOf("*"))
        }
        // The web view's own background, which the bars around it take,
        // until the app gives one.
        val dark = context.resources.configuration.uiMode and android.content.res.Configuration.UI_MODE_NIGHT_MASK ==
            android.content.res.Configuration.UI_MODE_NIGHT_YES
        fill = if (dark) 0xFF121212.toInt() else android.graphics.Color.WHITE
        frame.addView(web, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        if (!held) OriginLock.hold(this, onlyOrigins, originProxy) {
            held = true
            val load = waitingLoad
            waitingLoad = null
            if (!closed) load?.invoke()
        }
    }

    private fun whenHeld(load: () -> Unit) = if (held) load() else waitingLoad = load

    /** Lays the page out inside the system's bars and above the keyboard. */
    override fun insetsChanged() {
        val c = covered()
        val lp = web.layoutParams as FrameLayout.LayoutParams
        if (lp.leftMargin != c[1] || lp.topMargin != c[0] || lp.rightMargin != c[3] || lp.bottomMargin != maxOf(c[2], c[4])) {
            lp.setMargins(c[1], c[0], c[3], maxOf(c[2], c[4]))
            web.layoutParams = lp
        }
        reportSize()
    }

    override fun setBackground(argb: Int) {
        frame.setBackgroundColor(argb)
        web.setBackgroundColor(argb)
    }

    fun setUserAgent(ua: String) {
        var v = ua.ifEmpty { defaultUA }
        if (suffix.isNotEmpty()) v += " $suffix"
        web.settings.userAgentString = v
    }

    fun setScripts(sources: List<String>, flags: List<String>) {
        for (h in scripts) h.remove()
        scripts = ArrayList()
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) return
        for ((i, src) in sources.withIndex()) {
            val f = flags.getOrElse(i) { "" }
            var js = src
            if (f.contains('e')) js = "document.readyState==='loading'?document.addEventListener('DOMContentLoaded',function(){$js},{once:true}):(function(){$js})();"
            if (!f.contains('a')) js = "if(window===window.top){$js}"
            scripts.add(WebViewCompat.addDocumentStartJavaScript(web, js, setOf("*")))
        }
    }

    fun load(url: String) = whenHeld { web.loadUrl(url) }

    fun loadHTML(html: String, base: String) = whenHeld {
        web.loadDataWithBaseURL(base.ifEmpty { null }, html, "text/html", "utf-8", null)
    }

    // The body is compiled as part of the script evaluateJavascript runs, which the page's Content Security
    // Policy does not govern; an AsyncFunction made from a string in the page is eval, which a policy without
    // 'unsafe-eval' refuses. Its function sits at the top level of the script: the code sees the page's globals
    // and none of the names in here. A script that does not compile runs nothing and answers null. Once the body
    // has started the script answers 1 whatever the page made of then and mygoAndroid, so that a compile error,
    // after which Eval runs the code again as statements, is never reported for code that ran.
    //
    // The page can call the interface too, from any of its frames: the result comes with a random name in place
    // of the request's number, which this web view alone knows, so that no page answers another request.
    fun callAsync(req: Long, body: String) {
        val name = ByteArray(16).also { random.nextBytes(it) }.joinToString("") { "%02x".format(it) }
        calls[name] = req
        val js = "(function(p,r){try{p.then(function(v){mygoAndroid.asyncResult(r,String(v),'')}," +
            "function(e){mygoAndroid.asyncResult(r,'',String(e&&e.message||e))})}" +
            "catch(e){try{mygoAndroid.asyncResult(r,'',String(e&&e.message||e))}catch(e){}}return 1})" +
            "((async function(){\n$body\n})(),'$name')"
        web.evaluateJavascript(js) { v ->
            if (v != "1" && calls.remove(name) != null) Go.send(Event.asyncResult(req, "", "SyntaxError: the script does not compile"))
        }
    }

    fun capture(req: Long) {
        if (web.width == 0 || web.height == 0) {
            Go.send(Event.captured(req, ByteArray(0), "mygo: the page shows nothing"))
            return
        }
        val bmp = Bitmap.createBitmap(web.width, web.height, Bitmap.Config.ARGB_8888)
        web.draw(Canvas(bmp))
        val out = ByteArrayOutputStream()
        bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
        bmp.recycle()
        Go.send(Event.captured(req, out.toByteArray(), ""))
    }

    override fun close() {
        closed = true
        dropAsked()
        for (p in probes.toList()) endProbe(p)
        web.stopLoading()
        web.removeJavascriptInterface("mygoAndroid")
        web.destroy()
        if (onlyOrigins.isNotEmpty()) OriginLock.release(this)
    }

    private fun endProbe(p: WebView) {
        if (probes.remove(p)) p.destroy()
    }

    private class AskedFiles(val req: Long, val callback: ValueCallback<Array<Uri>>, val params: WebChromeClient.FileChooserParams)

    /** The app's answer to the file input req, which counts for no input after it. */
    fun answerFiles(req: Long, open: Boolean) {
        val a = asked?.takeIf { it.req == req } ?: return
        asked = null
        if (!open || !pickFiles(a.callback, a.params)) a.callback.onReceiveValue(null)
    }

    private fun dropAsked() {
        val a = asked ?: return
        asked = null
        a.callback.onReceiveValue(null)
    }

    /** Starts the system's picker, which answers callback; false when it did not start. */
    private fun pickFiles(callback: ValueCallback<Array<Uri>>, params: WebChromeClient.FileChooserParams): Boolean {
        val a = HostImpl.activity ?: return false
        fileCallback?.onReceiveValue(null)
        fileCallback = callback
        return try {
            @Suppress("DEPRECATION")
            a.startActivityForResult(params.createIntent().putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.mode == WebChromeClient.FileChooserParams.MODE_OPEN_MULTIPLE), CHOOSE_FILE)
            true
        } catch (e: Exception) {
            fileCallback = null
            false
        }
    }

    private fun reportState() {
        Go.send(Event.pageState(id, web.url ?: "", web.title ?: "", web.progress < 100, web.canGoBack(), web.canGoForward()))
        HostImpl.updateBack()
    }

    /** Whether url is one of the app's schemes, served at https://<scheme>.localhost. */
    private fun appHost(url: Uri): Boolean {
        val host = url.host ?: return false
        if (url.scheme != "https" || !host.endsWith(".localhost")) return false
        val rest = host.removeSuffix(".localhost")
        return schemes.any { rest == it || rest.endsWith(".$it") }
    }

    private class Bridge(val w: WebWindow) {
        @JavascriptInterface
        fun postMessage(text: String) = Go.send(Event.message(w.id, text))

        // Only the callback of evaluateJavascript, which the page cannot call, says that a script does not
        // compile: an error the page reports never starts with SyntaxError, which has Eval run the code again.
        @JavascriptInterface
        fun asyncResult(name: String, result: String, error: String) {
            val req = w.calls.remove(name) ?: return
            Go.send(Event.asyncResult(req, result, if (error.startsWith("SyntaxError")) "Uncaught $error" else error))
        }

        /** The body of a request to the app's schemes, which Android does not give shouldInterceptRequest. */
        @JavascriptInterface
        fun putBody(id: String, base64: String) = w.bodies.put(id, base64)
    }

    private inner class Client : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, r: WebResourceRequest): Boolean {
            val url = r.url
            val scheme = url.scheme?.lowercase()
            if (scheme != "http" && scheme != "https" && scheme != "about" && scheme != "data" && scheme != "blob" && scheme != "javascript") {
                // mailto:, tel:, other apps' links, which leave the page
                // for an app as the app of the page allows.
                val reply = Go.ask(Event.willNavigate(id, url.toString(), true, r.hasGesture(), false, false))
                if (reply == null || !WillNavigateReply(reply).allow) return true
                try {
                    (HostImpl.activity ?: context).startActivity(Intent(Intent.ACTION_VIEW, url))
                } catch (_: Exception) {
                }
                return true
            }
            if (!r.isForMainFrame) return false
            val reply = Go.ask(Event.willNavigate(id, url.toString(), true, r.hasGesture(), r.isRedirect, false))
            return reply == null || !WillNavigateReply(reply).allow
        }

        // Android's web view starts a page as it commits it: the page's
        // scripts run after, and the core trusts them by the committed URL.
        override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) {
            dropAsked()
            Go.send(Event.navigationStarted(id, url))
            Go.send(Event.navigationCommitted(id, url))
            reportState()
        }

        override fun onPageCommitVisible(view: WebView, url: String) {
            pageShown = true
            HostImpl.drew = true
        }

        override fun onPageFinished(view: WebView, url: String) {
            reportState()
            Go.send(Event.loadFinished(id))
        }

        override fun doUpdateVisitedHistory(view: WebView, url: String, isReload: Boolean) = reportState()

        override fun onReceivedError(view: WebView, r: WebResourceRequest, e: WebResourceError) {
            if (r.isForMainFrame) Go.send(Event.loadFailed(id, r.url.toString(), e.errorCode.toLong(), e.description.toString()))
        }

        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            Go.send(Event.processGone(id, if (detail.didCrash()) "crashed" else "killed"))
            return true
        }

        override fun shouldInterceptRequest(view: WebView, r: WebResourceRequest): WebResourceResponse? {
            if (!appHost(r.url)) return null
            return Schemes.request(id, r, bodies)
        }
    }

    private inner class Chrome : WebChromeClient() {
        override fun onReceivedTitle(view: WebView, title: String?) = reportState()

        // The page's console, in the app's log, as the inspector shows it.
        override fun onConsoleMessage(m: android.webkit.ConsoleMessage): Boolean {
            val level = when (m.messageLevel()) {
                android.webkit.ConsoleMessage.MessageLevel.ERROR -> android.util.Log.ERROR
                android.webkit.ConsoleMessage.MessageLevel.WARNING -> android.util.Log.WARN
                else -> android.util.Log.INFO
            }
            android.util.Log.println(level, "mygo", "console: ${m.message()} (${m.sourceId()}:${m.lineNumber()})")
            return true
        }

        override fun onCreateWindow(view: WebView, dialog: Boolean, gesture: Boolean, msg: Message): Boolean {
            // The page's new window: its URL comes with the first load of a
            // web view made for it, which the app's window then takes. A
            // window without a URL, as about:blank, gets no load: its web
            // view goes after a while.
            if (untrusted && !gesture) return false
            val probe = WebView(view.context)
            probes.add(probe)
            ui.postDelayed({ endProbe(probe) }, PROBE_MILLIS)
            probe.webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(v: WebView, r: WebResourceRequest): Boolean {
                    val url = r.url.toString()
                    val reply = Go.ask(Event.newWindow(id, url, gesture))
                    if (gesture && reply != null && !NewWindowReply(reply).handled) {
                        try {
                            (HostImpl.activity ?: context).startActivity(Intent(Intent.ACTION_VIEW, r.url))
                        } catch (_: Exception) {
                        }
                    }
                    endProbe(probe)
                    return true
                }
            }
            (msg.obj as WebView.WebViewTransport).webView = probe
            msg.sendToTarget()
            return true
        }

        override fun onCloseWindow(window: WebView) {
            Go.send(Event.closedByPage(id))
        }

        override fun onPermissionRequest(request: PermissionRequest) {
            val kinds = request.resources.mapNotNull {
                when (it) {
                    PermissionRequest.RESOURCE_VIDEO_CAPTURE -> "camera"
                    PermissionRequest.RESOURCE_AUDIO_CAPTURE -> "microphone"
                    else -> null
                }
            }
            val reply = Go.ask(Event.permissionRequested(id, kinds, request.origin.toString()))
            if (reply == null || !PermissionRequestedReply(reply).allow) {
                request.deny()
                return
            }
            // The system's permissions too, which the app's manifest declares.
            val need = kinds.map { if (it == "camera") Manifest.permission.CAMERA else Manifest.permission.RECORD_AUDIO }
                .filter { context.checkSelfPermission(it) != PackageManager.PERMISSION_GRANTED }
            val a = HostImpl.activity
            if (need.isEmpty() || a == null) {
                if (need.isEmpty()) request.grant(request.resources) else request.deny()
                return
            }
            pendingPermission = request
            a.requestPermissions(need.toTypedArray(), ASK_MEDIA)
        }

        // navigator.geolocation: the app's handler says, then the system's
        // permission, which the app's manifest declares.
        override fun onGeolocationPermissionsShowPrompt(origin: String, callback: android.webkit.GeolocationPermissions.Callback) {
            val reply = Go.ask(Event.permissionRequested(id, listOf("geolocation"), origin))
            if (reply == null || !PermissionRequestedReply(reply).allow) {
                callback.invoke(origin, false, false)
                return
            }
            PluginHost.requestPermissions(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)) {
                callback.invoke(origin, it, false)
            }
        }

        override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
            if (!untrusted) return pickFiles(callback, params)
            dropAsked()
            val a = AskedFiles(++asks, callback, params)
            asked = a
            Go.send(Event.filesAsked(id, a.req, params.mode == FileChooserParams.MODE_OPEN_MULTIPLE))
            return true
        }
    }

    companion object {
        private val random = SecureRandom()
        private const val CHOOSE_FILE = 0x6d7b
        private const val ASK_MEDIA = 0x6d7c
        private const val PROBE_MILLIS = 2000L
        private var fileCallback: ValueCallback<Array<Uri>>? = null
        private var pendingPermission: PermissionRequest? = null

        fun activityResult(requestCode: Int, resultCode: Int, data: Intent?) {
            if (requestCode != CHOOSE_FILE) return
            // parseResult knows one file only: a picker gives more than one as clipData.
            val clip = data?.clipData?.takeIf { resultCode == Activity.RESULT_OK && it.itemCount > 0 }
            val picked = if (clip != null) Array(clip.itemCount) { clip.getItemAt(it).uri } else WebChromeClient.FileChooserParams.parseResult(resultCode, data)
            fileCallback?.onReceiveValue(picked)
            fileCallback = null
        }

        fun permissionsResult(requestCode: Int, results: IntArray) {
            if (requestCode != ASK_MEDIA) return
            val r = pendingPermission ?: return
            pendingPermission = null
            if (results.isNotEmpty() && results.all { it == PackageManager.PERMISSION_GRANTED }) r.grant(r.resources) else r.deny()
        }
    }
}

/**
 * Holds the network of the app's web views to the origins of the windows
 * with onlyOrigins, while there are any: every other connection goes to their
 * proxy, or to one that isn't there. Android has one proxy setting for all web
 * views, so windows that do not name the same proxy get none. WebRTC goes
 * around it (PageOptions.OnlyOrigins).
 */
private object OriginLock {
    private class Lock(val origins: List<String>, val proxy: String)

    private val held = LinkedHashMap<WebWindow, Lock>()

    // Port 1 takes a privileged program to listen on.
    private const val NOBODY = "127.0.0.1:1"

    val supported get() = WebViewFeature.isFeatureSupported(WebViewFeature.PROXY_OVERRIDE)

    fun hold(w: WebWindow, origins: List<String>, proxy: String, ready: () -> Unit) {
        held[w] = Lock(origins, proxy)
        apply(ready)
    }

    fun release(w: WebWindow) {
        if (held.remove(w) != null) apply {}
    }

    private fun apply(ready: () -> Unit) {
        if (held.isEmpty()) {
            ProxyController.getInstance().clearProxyOverride({ it.run() }, ready)
            return
        }
        val proxy = held.values.map { it.proxy }.distinct().singleOrNull().orEmpty().ifEmpty { NOBODY }
        // The implicit rules, which let localhost past the proxy, go before the origins: the last rule that
        // matches decides.
        val config = ProxyConfig.Builder().addProxyRule(proxy).removeImplicitRules()
        for (o in held.values.flatMap { it.origins }.distinct()) config.addBypassRule(o.substringAfter("://"))
        ProxyController.getInstance().setProxyOverride(config.build(), { it.run() }, ready)
    }
}

/** The bodies of one web view's requests to the app's schemes, put aside until the requests come. */
class Bodies {
    private val bodies = ConcurrentHashMap<String, ByteArray>()

    fun put(id: String, base64: String) {
        if (bodies.size > 64) bodies.clear() // bodies of requests that never came
        bodies[id] = android.util.Base64.decode(base64, android.util.Base64.NO_WRAP)
    }

    fun take(id: String): ByteArray? = bodies.remove(id)
}

/**
 * The app's schemes: Android's web view loads none of its own, so they
 * are served at https://<scheme>.localhost, whose requests go to Go
 * (shouldInterceptRequest, on a thread of the web view's), which answers
 * with SchemeRespond, SchemeData and SchemeFinish. Android gives no body
 * of a request: fetch and XMLHttpRequest put theirs aside (bodyScript).
 */
object Schemes {
    private val next = AtomicLong()
    private val pending = java.util.concurrent.ConcurrentHashMap<Long, Pending>()
    private const val BODY_HEADER = "X-MyGo-Body"

    /**
     * Puts the bodies of fetch's and XMLHttpRequest's requests to the app's
     * schemes (https URLs of the hosts under localhost) aside through putBody, and has the
     * requests name them in a header, which request takes them back by.
     */
    val bodyScript = """
(() => {
  if (!window.mygoAndroid || window.__mygoBodies) return;
  window.__mygoBodies = true;
  const app = (u) => { try { const x = new URL(u, location.href); return x.protocol === 'https:' && x.hostname.endsWith('.localhost'); } catch (e) { return false; } };
  const put = (buf) => {
    const b = new Uint8Array(buf);
    let s = '';
    for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode.apply(null, b.subarray(i, i + 0x8000));
    const id = Date.now().toString(36) + Math.random().toString(36).slice(2);
    window.mygoAndroid.putBody(id, btoa(s));
    return id;
  };
  const fetch0 = window.fetch;
  window.fetch = async function (input, init) {
    const req = new Request(input, init);
    if (!app(req.url) || req.method === 'GET' || req.method === 'HEAD' || req.body === null) return fetch0.call(this, input, init);
    const headers = new Headers(req.headers);
    headers.set('$BODY_HEADER', put(await req.arrayBuffer()));
    return fetch0.call(this, req.url, { method: req.method, headers, credentials: req.credentials, cache: req.cache,
      redirect: req.redirect, referrer: req.referrer, signal: req.signal, mode: req.mode });
  };
  const open0 = XMLHttpRequest.prototype.open, send0 = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.open = function (method, url, async) {
    this.__mygo = { method: String(method).toUpperCase(), url: String(url), async: async !== false };
    return open0.apply(this, arguments);
  };
  XMLHttpRequest.prototype.send = function (body) {
    const m = this.__mygo;
    if (!m || !m.async || body == null || m.method === 'GET' || m.method === 'HEAD' || !app(m.url)) return send0.call(this, body);
    const r = new Response(body), type = r.headers.get('content-type');
    r.arrayBuffer().then((buf) => {
      if (type) try { this.setRequestHeader('Content-Type', type); } catch (e) {}
      this.setRequestHeader('$BODY_HEADER', put(buf));
      send0.call(this);
    });
  };
})();
"""

    private class Pending {
        val responded = CountDownLatch(1)
        var status = 200
        var header = HashMap<String, String>()
        val body = BodyStream()
    }

    fun request(window: Long, r: WebResourceRequest, bodies: Bodies): WebResourceResponse {
        val req = next.incrementAndGet()
        val p = Pending()
        pending[req] = p
        val header = ArrayList<String>()
        var body: ByteArray? = null
        for ((k, v) in r.requestHeaders) {
            if (k.equals(BODY_HEADER, true)) {
                body = bodies.take(v)
                continue
            }
            header.add(k)
            header.add(v)
        }
        Go.send(Event.schemeRequest(window, req, r.method, r.url.toString(), header, body ?: ByteArray(0), body != null))
        if (!p.responded.await(60, TimeUnit.SECONDS)) {
            pending.remove(req)
            Go.send(Event.schemeCancel(req))
            return WebResourceResponse("text/plain", "utf-8", 504, "Gateway Timeout", emptyMap(), "".byteInputStream())
        }
        val type = p.header.entries.firstOrNull { it.key.equals("Content-Type", true) }?.value ?: "application/octet-stream"
        val mime = type.substringBefore(';').trim()
        val charset = Regex("charset=([^;]+)", RegexOption.IGNORE_CASE).find(type)?.groupValues?.get(1)?.trim()
        // A WebResourceResponse takes no redirect.
        val status = if (p.status in 300..399) 200 else p.status
        // The web view answers a Range itself, skipping the body to the range's first byte: a partial body
        // Go gave (206, as http.ServeContent's) already starts there, so those bytes are skipped for free.
        if (status == 206) {
            val range = p.header.entries.firstOrNull { it.key.equals("Content-Range", true) }?.value
            Regex("""^\s*bytes\s+(\d+)-""", RegexOption.IGNORE_CASE).find(range ?: "")?.let {
                p.body.before = it.groupValues[1].toLongOrNull() ?: 0
            }
        }
        return WebResourceResponse(mime, charset, status, reason(status), p.header, p.body)
    }

    private fun reason(status: Int) = when (status) {
        200 -> "OK"; 204 -> "No Content"; 206 -> "Partial Content"; 304 -> "Not Modified"
        400 -> "Bad Request"; 403 -> "Forbidden"; 404 -> "Not Found"; 500 -> "Internal Server Error"
        else -> "Status $status"
    }

    fun respond(c: SchemeRespondCall) {
        val p = pending[c.req] ?: return
        p.status = c.status.toInt()
        var i = 0
        while (i + 1 < c.header.size) {
            val k = c.header[i]
            p.header[k] = p.header[k]?.let { it + ", " + c.header[i + 1] } ?: c.header[i + 1]
            i += 2
        }
        p.responded.countDown()
    }

    fun data(req: Long, data: ByteArray) {
        pending[req]?.body?.queue?.put(data)
    }

    fun finish(req: Long, error: String?) {
        val p = pending.remove(req) ?: return
        if (p.responded.count > 0) {
            p.status = 500
            p.responded.countDown()
        }
        p.body.queue.put(ByteArray(0))
    }

    /** The body of a response, as Go writes it; an empty piece ends it. */
    private class BodyStream : InputStream() {
        val queue = LinkedBlockingQueue<ByteArray>()
        private var cur = ByteArray(0)
        private var at = 0
        private var done = false

        /** The bytes of the resource before the body (a partial one's), which skip passes without reading. */
        @Volatile
        var before = 0L

        override fun skip(n: Long): Long {
            if (n <= 0) return 0
            if (before > 0) {
                val k = minOf(n, before)
                before -= k
                return k
            }
            return super.skip(n)
        }

        private fun fill(): Boolean {
            while (at >= cur.size) {
                if (done) return false
                cur = queue.take()
                at = 0
                if (cur.isEmpty()) {
                    done = true
                    return false
                }
            }
            return true
        }

        override fun read(): Int = if (fill()) cur[at++].toInt() and 0xff else -1

        override fun read(b: ByteArray, off: Int, len: Int): Int {
            if (len == 0) return 0
            if (!fill()) return -1
            val n = minOf(len, cur.size - at)
            System.arraycopy(cur, at, b, off, n)
            at += n
            return n
        }
    }
}
