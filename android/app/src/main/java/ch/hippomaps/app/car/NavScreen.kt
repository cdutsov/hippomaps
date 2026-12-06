package ch.hippomaps.app.car

import androidx.car.app.CarContext
import androidx.car.app.Screen
import androidx.car.app.model.Action
import androidx.car.app.model.ActionStrip
import androidx.car.app.model.CarIcon
import androidx.car.app.model.DateTimeWithZone
import androidx.car.app.model.Distance
import androidx.car.app.model.Template
import androidx.car.app.navigation.model.Lane
import androidx.car.app.navigation.model.LaneDirection
import androidx.car.app.navigation.model.Maneuver
import androidx.car.app.navigation.model.MessageInfo
import androidx.car.app.navigation.model.NavigationTemplate
import androidx.car.app.navigation.model.RoutingInfo
import androidx.car.app.navigation.model.Step
import androidx.car.app.navigation.model.TravelEstimate
import androidx.core.graphics.drawable.IconCompat
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner
import ch.hippomaps.app.R
import java.util.TimeZone

/**
 * The navigation screen of the car: while the page navigates, the turn ahead (arrow, distance, street,
 * lanes) and the time and distance to the end; a message of the page instead of the turn (rerouting,
 * no GPS, arrived); without navigation a note to start a route on the phone. The map: pan mode, and the
 * map follows the position again when it ends.
 */
class NavScreen(carContext: CarContext, private val onPanEnd: () -> Unit) : Screen(carContext) {

    private val onChange: () -> Unit = { invalidate() }
    private val icons = HashMap<Pair<Int, Int>, CarIcon>()

    init {
        lifecycle.addObserver(object : DefaultLifecycleObserver {
            override fun onStart(owner: LifecycleOwner) = CarNav.listen(onChange)
            override fun onStop(owner: LifecycleOwner) = CarNav.unlisten(onChange)
        })
    }

    override fun onGetTemplate(): Template {
        val b = NavigationTemplate.Builder()
            .setActionStrip(
                ActionStrip.Builder().addAction(
                    if (CarNav.navigating) {
                        Action.Builder()
                            .setTitle(carContext.getString(R.string.nav_stop))
                            .setOnClickListener { CarNav.endInPage?.invoke() }
                            .build()
                    } else Action.APP_ICON
                ).build()
            )
            .setMapActionStrip(ActionStrip.Builder().addAction(Action.PAN).build())
            .setPanModeListener { inPan -> if (!inPan) onPanEnd() }
        val s = CarNav.state
        // a message of the page in the banner (rerouting, GPS lost, arrived) instead of the turn
        val message = CarNav.instr.isNotBlank() && (s == null || CarNav.instr != s.instr)
        when {
            CarNav.navigating && s != null && !message -> {
                b.setNavigationInfo(RoutingInfo.Builder().setCurrentStep(step(s), distance(s.toNext)).build())
                b.setDestinationTravelEstimate(tripEstimate(s))
            }
            CarNav.navigating -> b.setNavigationInfo(
                MessageInfo.Builder(CarNav.instr.ifBlank { carContext.getString(R.string.nav_running) }).build()
            )
            else -> b.setNavigationInfo(MessageInfo.Builder(carContext.getString(R.string.car_start_on_phone)).build())
        }
        return b.build()
    }

    fun step(s: CarNav.State): Step {
        val type = Maneuvers.type(s.type, s.exit, s.keepLeft)
        val m = Maneuver.Builder(type).setIcon(icon(s.type, s.exit))
        if (Maneuvers.needsExit(type)) m.setRoundaboutExitNumber(s.exit)
        val b = Step.Builder(s.instr).setManeuver(m.build())
        val lanesImage = if (s.toNext < 1200) TurnIcons.lanes(s.lanes) else null
        if (lanesImage != null) {
            for (lane in s.lanes) {
                val l = Lane.Builder()
                for ((shape, take) in Maneuvers.laneShapes(lane.dirs, lane.take)) l.addDirection(LaneDirection.create(shape, take))
                b.addLane(l.build())
            }
            b.setLanesImage(CarIcon.Builder(IconCompat.createWithBitmap(lanesImage)).build())
        }
        return b.build()
    }

    fun stepEstimate(s: CarNav.State): TravelEstimate =
        TravelEstimate.Builder(distance(s.toNext), at(s.toNextS)).setRemainingTimeSeconds(s.toNextS).build()

    fun tripEstimate(s: CarNav.State): TravelEstimate =
        TravelEstimate.Builder(distance(s.left), at(s.secs)).setRemainingTimeSeconds(s.secs).build()

    private fun at(secs: Long) = DateTimeWithZone.create(System.currentTimeMillis() + secs * 1000, TimeZone.getDefault())

    private fun distance(m: Double): Distance = Maneuvers.distance(m).let { (v, unit) -> Distance.create(v, unit) }

    private fun icon(type: Int, exit: Int) = icons.getOrPut(type to exit) {
        CarIcon.Builder(IconCompat.createWithBitmap(TurnIcons.turn(type, exit))).build()
    }
}
