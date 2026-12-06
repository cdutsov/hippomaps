package ch.hippomaps.app.car

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF

/**
 * The arrows of the turns for the car screen and the notification, drawn: white on transparent (the
 * host tints them). The lanes image: one box per lane, the directions to take white, the others grey.
 */
object TurnIcons {

    fun turn(valhalla: Int, exit: Int, size: Int = 128, color: Int = Color.WHITE): Bitmap {
        val b = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val c = Canvas(b)
        val s = size.toFloat()
        val p = stroke(color, s * 0.1f)
        when (valhalla) {
            4, 5, 6 -> { // the destination: a ring with a dot
                c.drawCircle(s / 2, s / 2, s * 0.3f, p)
                c.drawCircle(s / 2, s / 2, s * 0.12f, fill(color))
            }
            12, 13 -> { // a U-turn: up, round and back down
                val left = valhalla == 13
                val x0 = if (left) s * 0.65f else s * 0.35f
                val x1 = if (left) s * 0.3f else s * 0.7f
                // over the top: from the right end (0°) back to the left one, or from the left (180°) on to the right
                val path = Path().apply {
                    moveTo(x0, s * 0.9f)
                    lineTo(x0, s * 0.4f)
                    arcTo(RectF(minOf(x0, x1), s * 0.22f, maxOf(x0, x1), s * 0.58f), if (left) 0f else 180f, if (left) -180f else 180f, false)
                    lineTo(x1, s * 0.62f)
                }
                c.drawPath(path, p)
                head(c, x1, s * 0.74f, 180f, s, color)
            }
            26, 27 -> { // a roundabout: the ring, the way in from below and the way out by the exit
                val r = s * 0.2f
                c.drawCircle(s / 2, s * 0.45f, r, p)
                c.drawLine(s / 2, s * 0.92f, s / 2, s * 0.45f + r, p)
                // counter-clockwise (traffic on the right): the first exit to the right, the second straight on, …
                val a = Math.toRadians(when (exit) { 1 -> 90.0; 2, 0 -> 0.0; 3 -> -90.0; else -> -135.0 })
                val ex = (s / 2 + Math.sin(a) * r).toFloat()
                val ey = (s * 0.45f - Math.cos(a) * r).toFloat()
                val tx = (s / 2 + Math.sin(a) * r * 2.1).toFloat()
                val ty = (s * 0.45f - Math.cos(a) * r * 2.1).toFloat()
                c.drawLine(ex, ey, tx, ty, p)
                head(c, tx, ty, Math.toDegrees(a).toFloat(), s, color)
            }
            28 -> { // a ferry: waves under a boat
                c.drawPath(Path().apply {
                    moveTo(s * 0.2f, s * 0.5f); lineTo(s * 0.8f, s * 0.5f); lineTo(s * 0.68f, s * 0.68f)
                    lineTo(s * 0.32f, s * 0.68f); close()
                }, fill(color))
                c.drawLine(s * 0.5f, s * 0.5f, s * 0.5f, s * 0.22f, p)
                c.drawLine(s * 0.15f, s * 0.82f, s * 0.85f, s * 0.82f, p)
            }
            else -> arrow(c, Maneuvers.angle(valhalla) ?: 0, s, color)
        }
        return b
    }

    /** The lanes at a turn, side by side; null without lanes. */
    fun lanes(lanes: List<CarNav.Lane>, height: Int = 96): Bitmap? {
        if (lanes.isEmpty()) return null
        val w = height * 3 / 4
        val b = Bitmap.createBitmap(w * lanes.size, height, Bitmap.Config.ARGB_8888)
        val c = Canvas(b)
        lanes.forEachIndexed { i, lane ->
            c.save()
            c.translate((i * w).toFloat() - (height - w) / 2f, 0f)
            val shapes = Maneuvers.LANE_SHAPES.filter { lane.dirs and it.first != 0 }
            for ((bit, _) in shapes) {
                val take = lane.take and bit != 0
                arrow(c, laneAngle(bit), height.toFloat(), if (take) Color.WHITE else Color.argb(110, 255, 255, 255))
            }
            c.restore()
        }
        return b
    }

    private fun laneAngle(bit: Int) = when (bit) {
        4 -> -135; 8 -> -90; 16, 512 -> -45; 32, 1024 -> 45; 64 -> 90; 128 -> 135; 256 -> -180; else -> 0
    }

    // a stem from below to the middle, then the arm at [deg] (clockwise from straight on) with the head
    private fun arrow(c: Canvas, deg: Int, s: Float, color: Int) {
        val p = stroke(color, s * 0.1f)
        val mx = s / 2
        val my = s * 0.55f
        val a = Math.toRadians(deg.toDouble())
        val len = s * 0.3f
        val tx = (mx + Math.sin(a) * len).toFloat()
        val ty = (my - Math.cos(a) * len).toFloat()
        c.drawPath(Path().apply { moveTo(mx, s * 0.92f); lineTo(mx, my); lineTo(tx, ty) }, p)
        head(c, tx, ty, deg.toFloat(), s, color)
    }

    // a filled head at x, y pointing [deg] clockwise from up
    private fun head(c: Canvas, x: Float, y: Float, deg: Float, s: Float, color: Int) {
        c.save()
        c.rotate(deg, x, y)
        val h = s * 0.16f
        c.drawPath(Path().apply { moveTo(x, y - h); lineTo(x - h, y + h * 0.35f); lineTo(x + h, y + h * 0.35f); close() }, fill(color))
        c.restore()
    }

    private fun stroke(color: Int, w: Float) = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        this.color = color; style = Paint.Style.STROKE; strokeWidth = w
        strokeCap = Paint.Cap.ROUND; strokeJoin = Paint.Join.ROUND
    }

    private fun fill(color: Int) = Paint(Paint.ANTI_ALIAS_FLAG).apply { this.color = color; style = Paint.Style.FILL }
}
