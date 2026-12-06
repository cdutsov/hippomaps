package ch.hippomaps.app.car

import android.annotation.SuppressLint
import android.app.Presentation
import android.content.Context
import android.graphics.Rect
import android.hardware.display.DisplayManager
import android.hardware.display.VirtualDisplay
import android.util.Log
import android.view.ViewGroup
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.car.app.SurfaceContainer

/**
 * The map on the car screen: a WebView with assets/car.html (MapLibre, the styles and tiles of
 * hippomaps.ch) in a Presentation on a virtual display that draws into the surface of the car.
 * Calls before the page has loaded wait in [queue].
 */
class CarMap(private val context: Context) {

    companion object {
        private const val TAG = "hippomaps"
        // the address of the page: the styles and tiles of hippomaps.ch answer only there
        private const val BASE = "https://hippomaps.ch/android-car"
    }

    private var display: VirtualDisplay? = null
    private var presentation: Presentation? = null
    private var web: WebView? = null
    private var ready = false
    private val queue = mutableListOf<String>()

    @SuppressLint("SetJavaScriptEnabled")
    fun attach(container: SurfaceContainer, dark: Boolean) {
        detach()
        val surface = container.surface ?: return
        val vd = context.getSystemService(DisplayManager::class.java)
            .createVirtualDisplay("hippomaps-car", container.width, container.height, container.dpi, surface, 0)
        display = vd
        val p = Presentation(context, vd.display)
        val w = WebView(p.context)
        w.settings.javaScriptEnabled = true
        w.settings.domStorageEnabled = true
        w.webViewClient = object : WebViewClient() {
            override fun onPageFinished(view: WebView, url: String?) {
                if (view !== web) return
                ready = true
                queue.forEach { view.evaluateJavascript(it, null) }
                queue.clear()
            }
        }
        w.layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        p.setContentView(w)
        try {
            p.show()
        } catch (e: Exception) {
            Log.w(TAG, "car map not shown: $e")
            detach()
            return
        }
        presentation = p
        web = w
        ready = false
        queue.clear()
        js("hmCarMap.dark($dark)")
        CarNav.route?.let { route(it) }
        CarNav.state?.let { state(it) }
        val html = context.assets.open("car.html").bufferedReader().use { it.readText() }
        w.loadDataWithBaseURL(BASE, html, "text/html", "utf-8", null)
    }

    fun detach() {
        ready = false
        queue.clear()
        web?.destroy()
        web = null
        presentation?.dismiss()
        presentation = null
        display?.release()
        display = null
    }

    fun route(json: String) = js("hmCarMap.route($json)")
    fun state(s: CarNav.State) = js("hmCarMap.state(${s.lon}, ${s.lat}, ${s.heading})")
    fun dark(on: Boolean) = js("hmCarMap.dark($on)")
    fun area(r: Rect) = js("hmCarMap.area(${r.left}, ${r.top}, ${r.right}, ${r.bottom})")
    fun scroll(dx: Float, dy: Float) = js("hmCarMap.scroll($dx, $dy)")
    fun fling(vx: Float, vy: Float) = js("hmCarMap.fling($vx, $vy)")
    fun scale(x: Float, y: Float, f: Float) = js("hmCarMap.scale($x, $y, $f)")
    fun follow() = js("hmCarMap.follow()")

    private fun js(code: String) {
        val w = web ?: return
        // the route is large and comes again whole: only the last one waits
        if (!ready) {
            if (code.startsWith("hmCarMap.route(")) queue.removeAll { it.startsWith("hmCarMap.route(") }
            queue.add(code)
            return
        }
        w.evaluateJavascript(code, null)
    }
}
