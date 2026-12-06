package ch.hippomaps.app.car

import android.content.Intent
import android.content.res.Configuration
import android.graphics.Rect
import androidx.car.app.AppManager
import androidx.car.app.Screen
import androidx.car.app.Session
import androidx.car.app.SurfaceCallback
import androidx.car.app.SurfaceContainer
import androidx.car.app.navigation.NavigationManager
import androidx.car.app.navigation.NavigationManagerCallback
import androidx.car.app.navigation.model.Destination
import androidx.car.app.navigation.model.Trip
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner

/**
 * One car screen. Tells the car host when the page navigates (NavigationManager) and gives it the trip
 * for the cluster, ends the navigation in the page when the host asks, and draws the map on the car
 * surface (CarMap). The page of the phone runs the navigation: without the app open on the phone the
 * car screen has no route.
 */
class HippoCarSession : Session() {

    private var navStarted = false
    private val nav by lazy { carContext.getCarService(NavigationManager::class.java) }
    private val map by lazy { CarMap(carContext) }
    private lateinit var screen: NavScreen

    private val onChange: () -> Unit = {
        syncNavigation()
        CarNav.state?.let { map.state(it) }
    }
    private val onRoute: () -> Unit = { CarNav.route?.let { map.route(it) } }

    private val surfaceCallback = object : SurfaceCallback {
        override fun onSurfaceAvailable(surfaceContainer: SurfaceContainer) = map.attach(surfaceContainer, carContext.isDarkMode)
        override fun onSurfaceDestroyed(surfaceContainer: SurfaceContainer) = map.detach()
        override fun onVisibleAreaChanged(visibleArea: Rect) = map.area(visibleArea)
        override fun onStableAreaChanged(stableArea: Rect) = Unit // the visible area is enough for the map
        override fun onScroll(distanceX: Float, distanceY: Float) = map.scroll(distanceX, distanceY)
        override fun onFling(velocityX: Float, velocityY: Float) = map.fling(velocityX, velocityY)
        override fun onScale(focusX: Float, focusY: Float, scaleFactor: Float) = map.scale(focusX, focusY, scaleFactor)
    }

    init {
        lifecycle.addObserver(object : DefaultLifecycleObserver {
            override fun onCreate(owner: LifecycleOwner) {
                carContext.getCarService(AppManager::class.java).setSurfaceCallback(surfaceCallback)
                nav.setNavigationManagerCallback(object : NavigationManagerCallback {
                    // another navigation app took over, or the driver stopped it on the car screen
                    override fun onStopNavigation() {
                        navStarted = false
                        CarNav.endInPage?.invoke()
                    }
                })
                CarNav.listen(onChange)
                CarNav.listenRoute(onRoute)
                syncNavigation()
            }
            override fun onDestroy(owner: LifecycleOwner) {
                CarNav.unlisten(onChange)
                CarNav.unlistenRoute(onRoute)
                if (navStarted) nav.navigationEnded()
                navStarted = false
                nav.clearNavigationManagerCallback()
                map.detach()
            }
        })
    }

    override fun onCreateScreen(intent: Intent): Screen {
        screen = NavScreen(carContext, onPanEnd = { map.follow() })
        return screen
    }

    override fun onCarConfigurationChanged(newConfiguration: Configuration) = map.dark(carContext.isDarkMode)

    private fun syncNavigation() {
        if (CarNav.navigating && !navStarted) {
            nav.navigationStarted()
            navStarted = true
        } else if (!CarNav.navigating && navStarted) {
            nav.navigationEnded()
            navStarted = false
        }
        val s = CarNav.state
        if (navStarted && s != null && ::screen.isInitialized) {
            val trip = Trip.Builder().addStep(screen.step(s), screen.stepEstimate(s))
            if (CarNav.destination.isNotBlank()) {
                trip.addDestination(Destination.Builder().setName(CarNav.destination).build(), screen.tripEstimate(s))
            }
            nav.updateTrip(trip.build())
        }
    }
}
