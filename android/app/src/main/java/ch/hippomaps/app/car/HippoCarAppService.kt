package ch.hippomaps.app.car

import android.content.pm.ApplicationInfo
import androidx.car.app.CarAppService
import androidx.car.app.Session
import androidx.car.app.SessionInfo
import androidx.car.app.validation.HostValidator

/** Android Auto starts this service when the driver opens hippomaps on the car screen. */
class HippoCarAppService : CarAppService() {

    override fun createHostValidator(): HostValidator =
        if (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0) {
            HostValidator.ALLOW_ALL_HOSTS_VALIDATOR // the Desktop Head Unit and test hosts
        } else {
            HostValidator.Builder(applicationContext)
                .addAllowedHosts(ch.hippomaps.app.R.array.car_hosts)
                .build()
        }

    override fun onCreateSession(sessionInfo: SessionInfo): Session = HippoCarSession()
}
