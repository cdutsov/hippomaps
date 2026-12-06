package ch.hippomaps.app

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.MediaDataSource
import android.media.MediaPlayer
import android.os.Handler
import android.os.Looper
import android.util.Log

/**
 * Says the sentences of the navigation voice (MP3 or WAV from the page) as a navigation app does:
 * other sound gets quieter while a sentence plays (AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK) and louder again
 * right after it. Played by the WebView, a sound longer than 5 s (or of a length not known yet) takes
 * the audio focus for good (AUDIOFOCUS_GAIN): music players then stop, and many do not start again.
 *
 * [done] gets the id of each sentence once it has ended: ok false when it could not be played (the
 * page then plays it itself), true when it was said, cut off or left out (a phone call).
 */
class Voice(context: Context, private val done: (id: Int, ok: Boolean) -> Unit) {

    companion object {
        private const val TAG = "hippomaps"
        /** Other sound stays lowered this long after a sentence, for the next one of the same turn. */
        const val RELEASE_MS = 600L

        fun attributes(): AudioAttributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_ASSISTANCE_NAVIGATION_GUIDANCE)
            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
            .build()
    }

    private val audio = context.getSystemService(AudioManager::class.java)
    private val handler = Handler(Looper.getMainLooper())
    private val attributes = attributes()
    private var focused = false
    private var player: MediaPlayer? = null
    private var playing = 0 // the id of the sentence of player
    private val release = Runnable { abandon() }
    private val focus = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
        .setAudioAttributes(attributes)
        .setOnAudioFocusChangeListener({ change ->
            // a call or another app that wants the sound alone: the voice stops
            if (change == AudioManager.AUDIOFOCUS_LOSS || change == AudioManager.AUDIOFOCUS_LOSS_TRANSIENT) {
                focused = false
                cut()
            }
        }, handler)
        .build()

    /** Plays [sound] (the bytes of an MP3 or WAV file), cutting off the sentence playing. */
    fun say(id: Int, sound: ByteArray) {
        cut()
        handler.removeCallbacks(release)
        if (!focused) {
            if (audio.requestAudioFocus(focus) != AudioManager.AUDIOFOCUS_REQUEST_GRANTED) {
                done(id, true) // a phone call: no voice over it
                return
            }
            focused = true
        }
        val p = MediaPlayer()
        player = p
        playing = id
        try {
            p.setAudioAttributes(attributes)
            p.setDataSource(Bytes(sound))
            p.setOnPreparedListener { if (player === it) it.start() }
            p.setOnCompletionListener { finish(it, true) }
            p.setOnErrorListener { mp, what, extra ->
                Log.w(TAG, "voice not played: $what $extra")
                finish(mp, false)
                true
            }
            p.prepareAsync()
        } catch (e: Exception) {
            Log.w(TAG, "voice not played: $e")
            finish(p, false)
        }
    }

    /** Cuts off the sentence playing; other sound gets louder again after [RELEASE_MS]. */
    fun hush() {
        cut()
        handler.removeCallbacks(release)
        if (focused) handler.postDelayed(release, RELEASE_MS)
    }

    /** Cuts off the sentence playing, other sound at once as loud as before (navigation ended). */
    fun stop() {
        cut()
        abandon()
    }

    private fun finish(p: MediaPlayer, ok: Boolean) {
        if (player !== p) return
        val id = playing
        player = null
        playing = 0
        p.release()
        handler.removeCallbacks(release)
        if (focused) handler.postDelayed(release, RELEASE_MS)
        done(id, ok)
    }

    private fun cut() {
        val p = player ?: return
        val id = playing
        player = null
        playing = 0
        p.release()
        done(id, true)
    }

    private fun abandon() {
        handler.removeCallbacks(release)
        if (!focused) return
        focused = false
        audio.abandonAudioFocusRequest(focus)
    }

    private class Bytes(private val b: ByteArray) : MediaDataSource() {
        override fun getSize(): Long = b.size.toLong()
        override fun readAt(position: Long, buffer: ByteArray, offset: Int, size: Int): Int {
            if (position >= b.size) return -1
            val n = minOf(size, b.size - position.toInt())
            System.arraycopy(b, position.toInt(), buffer, offset, n)
            return n
        }
        override fun close() {}
    }
}
