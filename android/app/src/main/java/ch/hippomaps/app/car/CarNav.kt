package ch.hippomaps.app.car

import android.os.Handler
import android.os.Looper
import org.json.JSONObject

/**
 * The navigation of the page for the car screen. The activity passes every message of the page
 * ([fromPage]); the car session and the notification read it. Same process, main thread only.
 *
 * Messages: nav (on, off), navinfo (the text of the banner), navstate (each position: the turn ahead, metres
 * and seconds, the position), navroute (the line of the route, the styles of the map), hello (a new page).
 */
object CarNav {

    /** One position of the trip, from navstate. */
    data class State(
        val type: Int, // Valhalla maneuver type of the turn ahead
        val instr: String,
        val exit: Int, // the exit of a roundabout, 0 if none
        val lanes: List<Lane>,
        val toNext: Double, val toNextS: Long, // metres and seconds to the turn
        val left: Double, val secs: Long, // metres and seconds to the end
        val lon: Double, val lat: Double, val heading: Double,
        val keepLeft: Boolean = false, // traffic keeps left here: roundabouts clockwise
    )
    /** A lane at the turn: its directions and the ones to take (Valhalla bits). */
    data class Lane(val dirs: Int, val take: Int)

    var navigating = false
        private set
    var dist = ""
        private set
    var instr = ""
        private set
    var state: State? = null
        private set
    /** The JSON of the last navroute message, as the car map takes it. */
    var route: String? = null
        private set
    var destination = ""
        private set

    /** Ends the navigation in the page (set by the activity while it has a page). */
    var endInPage: (() -> Unit)? = null

    private val listeners = mutableSetOf<() -> Unit>()
    private val routeListeners = mutableSetOf<() -> Unit>()
    private val main = Handler(Looper.getMainLooper())

    fun listen(fn: () -> Unit) { listeners.add(fn) }
    fun unlisten(fn: () -> Unit) { listeners.remove(fn) }
    fun listenRoute(fn: () -> Unit) { routeListeners.add(fn) }
    fun unlistenRoute(fn: () -> Unit) { routeListeners.remove(fn) }

    fun fromPage(m: JSONObject) {
        when (m.optString("type")) {
            "hello" -> reset() // a new page: no navigation until it says so
            "nav" -> setNavigating(m.optBoolean("on"))
            "navinfo" -> {
                dist = m.optString("dist")
                instr = m.optString("instr")
                changed()
            }
            "navstate" -> {
                state = parse(m)
                changed()
            }
            "navroute" -> {
                route = m.toString()
                destination = m.optString("to")
                main.post { routeListeners.toList().forEach { it() } }
            }
        }
    }

    fun reset() {
        route = null
        destination = ""
        setNavigating(false)
    }

    private fun setNavigating(on: Boolean) {
        if (on == navigating) return
        navigating = on
        if (!on) { dist = ""; instr = ""; state = null }
        changed()
    }

    fun parse(m: JSONObject): State {
        val at = m.optJSONArray("at")
        val lanes = m.optJSONArray("lanes")
        return State(
            type = m.optInt("type"), instr = m.optString("instr"), exit = m.optInt("exit"),
            lanes = (0 until (lanes?.length() ?: 0)).mapNotNull { i ->
                lanes!!.optJSONObject(i)?.let { Lane(it.optInt("d"), it.optInt("a").takeIf { a -> a != 0 } ?: it.optInt("v")) }
            },
            toNext = m.optDouble("toNext", 0.0), toNextS = m.optLong("toNextS"),
            left = m.optDouble("left", 0.0), secs = m.optLong("secs"),
            lon = at?.optDouble(0) ?: 0.0, lat = at?.optDouble(1) ?: 0.0, heading = m.optDouble("heading", 0.0),
            keepLeft = m.optBoolean("keepLeft"),
        )
    }

    private fun changed() = main.post { listeners.toList().forEach { it() } }
}
