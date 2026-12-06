package ch.hippomaps.app.car

import androidx.car.app.model.Distance
import androidx.car.app.navigation.model.LaneDirection
import androidx.car.app.navigation.model.Maneuver
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

// The turns of Valhalla as the car screen knows them (Maneuvers.kt).
class ManeuversTest {

    @Test
    fun turns() {
        assertEquals(Maneuver.TYPE_DEPART, Maneuvers.type(1))
        assertEquals(Maneuver.TYPE_DESTINATION, Maneuvers.type(4))
        assertEquals(Maneuver.TYPE_DESTINATION_RIGHT, Maneuvers.type(5))
        assertEquals(Maneuver.TYPE_DESTINATION_LEFT, Maneuvers.type(6))
        assertEquals(Maneuver.TYPE_STRAIGHT, Maneuvers.type(8))
        assertEquals(Maneuver.TYPE_TURN_SLIGHT_RIGHT, Maneuvers.type(9))
        assertEquals(Maneuver.TYPE_TURN_NORMAL_RIGHT, Maneuvers.type(10))
        assertEquals(Maneuver.TYPE_TURN_SHARP_RIGHT, Maneuvers.type(11))
        assertEquals(Maneuver.TYPE_U_TURN_RIGHT, Maneuvers.type(12))
        assertEquals(Maneuver.TYPE_U_TURN_LEFT, Maneuvers.type(13))
        assertEquals(Maneuver.TYPE_TURN_SHARP_LEFT, Maneuvers.type(14))
        assertEquals(Maneuver.TYPE_TURN_NORMAL_LEFT, Maneuvers.type(15))
        assertEquals(Maneuver.TYPE_TURN_SLIGHT_LEFT, Maneuvers.type(16))
        assertEquals(Maneuver.TYPE_OFF_RAMP_SLIGHT_RIGHT, Maneuvers.type(20))
        assertEquals(Maneuver.TYPE_OFF_RAMP_SLIGHT_LEFT, Maneuvers.type(21))
        assertEquals(Maneuver.TYPE_KEEP_RIGHT, Maneuvers.type(23))
        assertEquals(Maneuver.TYPE_KEEP_LEFT, Maneuvers.type(24))
        assertEquals(Maneuver.TYPE_MERGE_RIGHT, Maneuvers.type(37))
        assertEquals(Maneuver.TYPE_MERGE_LEFT, Maneuvers.type(38))
        assertEquals(Maneuver.TYPE_FERRY_BOAT, Maneuvers.type(28))
        assertEquals(Maneuver.TYPE_UNKNOWN, Maneuvers.type(30)) // public transport
        assertEquals(Maneuver.TYPE_UNKNOWN, Maneuvers.type(0))
    }

    @Test
    fun roundabouts() {
        // traffic on the right: counter-clockwise, with the exit when known
        assertEquals(Maneuver.TYPE_ROUNDABOUT_ENTER_AND_EXIT_CCW, Maneuvers.type(26, 2))
        assertTrue(Maneuvers.needsExit(Maneuvers.type(26, 2)))
        assertEquals(Maneuver.TYPE_ROUNDABOUT_ENTER_CCW, Maneuvers.type(26, 0))
        assertFalse(Maneuvers.needsExit(Maneuvers.type(26, 0)))
        assertEquals(Maneuver.TYPE_ROUNDABOUT_EXIT_CCW, Maneuvers.type(27))
        // traffic on the left: clockwise
        assertEquals(Maneuver.TYPE_ROUNDABOUT_ENTER_AND_EXIT_CW, Maneuvers.type(26, 3, leftTraffic = true))
        assertEquals(Maneuver.TYPE_ROUNDABOUT_EXIT_CW, Maneuvers.type(27, leftTraffic = true))
    }

    @Test
    fun arrows() {
        assertEquals(0, Maneuvers.angle(8))
        assertEquals(90, Maneuvers.angle(10))
        assertEquals(-90, Maneuvers.angle(15))
        assertEquals(45, Maneuvers.angle(20))
        assertNull(Maneuvers.angle(4))
        assertNull(Maneuvers.angle(26))
    }

    @Test
    fun lanes() {
        // through or right (2 | 64), take right
        assertEquals(
            listOf(LaneDirection.SHAPE_STRAIGHT to false, LaneDirection.SHAPE_NORMAL_RIGHT to true),
            Maneuvers.laneShapes(2 or 64, 64)
        )
        // slight left and merge to left are one shape
        assertEquals(listOf(LaneDirection.SHAPE_SLIGHT_LEFT to true), Maneuvers.laneShapes(16 or 512, 16))
        // no direction marked on the road
        assertEquals(listOf(LaneDirection.SHAPE_UNKNOWN to false), Maneuvers.laneShapes(0, 0))
    }

    @Test
    fun distances() {
        assertEquals(350.0 to Distance.UNIT_METERS, Maneuvers.distance(347.0))
        assertEquals(1.3 to Distance.UNIT_KILOMETERS_P1, Maneuvers.distance(1260.0))
        assertEquals(42.0 to Distance.UNIT_KILOMETERS, Maneuvers.distance(41_700.0))
    }
}
