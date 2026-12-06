package ch.hippomaps.app.car

import androidx.car.app.model.Distance
import androidx.car.app.navigation.model.LaneDirection
import androidx.car.app.navigation.model.Maneuver

/**
 * The turns of Valhalla (the maneuver types of its answer, as the page has them in its steps) as the car
 * screen knows them. Plain functions: tested on the JVM (app/src/test).
 */
object Maneuvers {

    /** The Maneuver.TYPE_* of a Valhalla maneuver type. [exit]: the exit of a roundabout (1 = the first),
     *  0 if unknown. [leftTraffic]: roundabouts go clockwise. */
    fun type(valhalla: Int, exit: Int = 0, leftTraffic: Boolean = false): Int = when (valhalla) {
        1, 2, 3 -> Maneuver.TYPE_DEPART
        4 -> Maneuver.TYPE_DESTINATION
        5 -> Maneuver.TYPE_DESTINATION_RIGHT
        6 -> Maneuver.TYPE_DESTINATION_LEFT
        7 -> Maneuver.TYPE_NAME_CHANGE
        8, 17, 22 -> Maneuver.TYPE_STRAIGHT // continue, the ramp straight on, stay straight
        9 -> Maneuver.TYPE_TURN_SLIGHT_RIGHT
        10 -> Maneuver.TYPE_TURN_NORMAL_RIGHT
        11 -> Maneuver.TYPE_TURN_SHARP_RIGHT
        12 -> Maneuver.TYPE_U_TURN_RIGHT
        13 -> Maneuver.TYPE_U_TURN_LEFT
        14 -> Maneuver.TYPE_TURN_SHARP_LEFT
        15 -> Maneuver.TYPE_TURN_NORMAL_LEFT
        16 -> Maneuver.TYPE_TURN_SLIGHT_LEFT
        18 -> Maneuver.TYPE_ON_RAMP_SLIGHT_RIGHT
        19 -> Maneuver.TYPE_ON_RAMP_SLIGHT_LEFT
        20 -> Maneuver.TYPE_OFF_RAMP_SLIGHT_RIGHT
        21 -> Maneuver.TYPE_OFF_RAMP_SLIGHT_LEFT
        23 -> Maneuver.TYPE_KEEP_RIGHT
        24 -> Maneuver.TYPE_KEEP_LEFT
        25 -> Maneuver.TYPE_MERGE_SIDE_UNSPECIFIED
        37 -> Maneuver.TYPE_MERGE_RIGHT
        38 -> Maneuver.TYPE_MERGE_LEFT
        26 -> when {
            exit <= 0 && leftTraffic -> Maneuver.TYPE_ROUNDABOUT_ENTER_CW
            exit <= 0 -> Maneuver.TYPE_ROUNDABOUT_ENTER_CCW
            leftTraffic -> Maneuver.TYPE_ROUNDABOUT_ENTER_AND_EXIT_CW
            else -> Maneuver.TYPE_ROUNDABOUT_ENTER_AND_EXIT_CCW
        }
        27 -> if (leftTraffic) Maneuver.TYPE_ROUNDABOUT_EXIT_CW else Maneuver.TYPE_ROUNDABOUT_EXIT_CCW
        28 -> Maneuver.TYPE_FERRY_BOAT
        29 -> Maneuver.TYPE_STRAIGHT // off the ferry
        else -> Maneuver.TYPE_UNKNOWN // none, public transport, inside buildings
    }

    /** Whether the Maneuver of [type] needs the number of the exit of a roundabout. */
    fun needsExit(type: Int) = type == Maneuver.TYPE_ROUNDABOUT_ENTER_AND_EXIT_CW ||
        type == Maneuver.TYPE_ROUNDABOUT_ENTER_AND_EXIT_CCW

    /** The angle of the arrow of a Valhalla maneuver type, degrees clockwise from straight on; null: no arrow
     *  (the destination, a roundabout, a U-turn, a ferry: drawn apart). */
    fun angle(valhalla: Int): Int? = when (valhalla) {
        9, 18, 20, 23, 37 -> 45
        10 -> 90
        11 -> 135
        14 -> -135
        15 -> -90
        16, 19, 21, 24, 38 -> -45
        4, 5, 6, 12, 13, 26, 27, 28 -> null
        else -> 0
    }

    /** Valhalla lane bits (d, a, v of the steps: through 2, sharp left 4, left 8, slight left 16, slight right
     *  32, right 64, sharp right 128, reverse 256, merge to left 512, merge to right 1024) and the
     *  LaneDirection.SHAPE_* for them. */
    val LANE_SHAPES = listOf(
        256 to LaneDirection.SHAPE_U_TURN_LEFT,
        4 to LaneDirection.SHAPE_SHARP_LEFT,
        8 to LaneDirection.SHAPE_NORMAL_LEFT,
        16 to LaneDirection.SHAPE_SLIGHT_LEFT,
        512 to LaneDirection.SHAPE_SLIGHT_LEFT,
        2 to LaneDirection.SHAPE_STRAIGHT,
        1024 to LaneDirection.SHAPE_SLIGHT_RIGHT,
        32 to LaneDirection.SHAPE_SLIGHT_RIGHT,
        64 to LaneDirection.SHAPE_NORMAL_RIGHT,
        128 to LaneDirection.SHAPE_SHARP_RIGHT,
    )

    /** The directions of one lane: (shape, recommended) for each bit set in [dirs]; [take]: the bits to take. */
    fun laneShapes(dirs: Int, take: Int): List<Pair<Int, Boolean>> =
        LANE_SHAPES.filter { dirs and it.first != 0 }.map { it.second to (take and it.first != 0) }
            .distinctBy { it.first }
            .ifEmpty { listOf(LaneDirection.SHAPE_UNKNOWN to false) }

    /** A distance as the car shows it: metres in tens below 1 km, km with one decimal below 10 km, else km. */
    fun distance(m: Double): Pair<Double, Int> = when {
        m < 1000 -> Math.round(m / 10) * 10.0 to Distance.UNIT_METERS
        m < 10_000 -> Math.round(m / 100) / 10.0 to Distance.UNIT_KILOMETERS_P1
        else -> Math.round(m / 1000).toDouble() to Distance.UNIT_KILOMETERS
    }
}
