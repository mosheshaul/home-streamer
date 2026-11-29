package io.github.mosheshaul.homestreamer.player

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.webkit.JavascriptInterface
import android.webkit.WebChromeClient
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.TextView
import io.github.mosheshaul.homestreamer.ui.YouTube
import org.json.JSONArray

/**
 * Plays YouTube trailers inside Home Streamer, with YouTube's own embedded
 * player in a WebView. Handing the trailer to the YouTube app isn't reliable on
 * TVs: when it asks "Who's watching?" it forgets which video to play.
 *
 * Remote: OK or Play/Pause pauses, left/right skip 10 seconds, down plays the
 * next trailer, Back closes. If no trailer will play here, OK opens the YouTube app.
 */
class TrailerActivity : Activity() {
    private var web: WebView? = null
    private lateinit var overlay: TextView
    private val handler = Handler(Looper.getMainLooper())
    private var keys: List<String> = emptyList()
    private var title = ""
    private var ready = false
    private var failed = false
    private val hideOverlay = Runnable { if (!failed) overlay.visibility = View.GONE }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        keys = intent.getStringArrayListExtra(EXTRA_KEYS).orEmpty().filter { it.matches(Regex("[A-Za-z0-9_-]{6,20}")) }
        title = intent.getStringExtra(EXTRA_TITLE).orEmpty()
        if (keys.isEmpty()) { finish(); return }

        val root = FrameLayout(this).apply { setBackgroundColor(Color.BLACK) }
        overlay = TextView(this).apply {
            setTextColor(Color.WHITE)
            textSize = 20f
            setBackgroundColor(0xCC000000.toInt())
            setPadding(36, 20, 36, 20)
            gravity = Gravity.CENTER
            textDirection = View.TEXT_DIRECTION_FIRST_STRONG
        }
        val w = try {
            WebView(this)
        } catch (e: Exception) {
            null // no WebView on this device
        }
        if (w == null) {
            openInYouTubeApp()
            return
        }
        web = w
        w.setBackgroundColor(Color.BLACK)
        w.isFocusable = false
        w.settings.javaScriptEnabled = true
        w.settings.domStorageEnabled = true
        w.settings.mediaPlaybackRequiresUserGesture = false
        w.webChromeClient = WebChromeClient()
        w.webViewClient = WebViewClient()
        w.addJavascriptInterface(Bridge(), "Android")
        root.addView(w, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        root.addView(overlay, FrameLayout.LayoutParams(
            ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.TOP or Gravity.CENTER_HORIZONTAL,
        ).apply { topMargin = 40 })
        setContentView(root)
        show("$title\nOK: pause  ·  ◀ ▶: skip  ·  Back: close", 5000)

        // YouTube's embedded player needs to know which app is playing it, so the page is
        // served from an address named after the app.
        val origin = "https://$packageName"
        w.loadDataWithBaseURL("$origin/", page(origin), "text/html", "utf-8", null)
        handler.postDelayed({ if (!ready && !isFinishing) fail() }, 25000)
    }

    private fun page(origin: String): String {
        val keysJson = JSONArray(keys).toString()
        return """<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="referrer" content="strict-origin-when-cross-origin">
<style>html,body{margin:0;height:100%;background:#000;overflow:hidden}#p{position:absolute;top:0;left:0;width:100%;height:100%}</style>
</head><body><div id="p"></div>
<script>
var keys=$keysJson,i=0,player=null;
function onYouTubeIframeAPIReady(){
  player=new YT.Player('p',{width:'100%',height:'100%',videoId:keys[0],
    playerVars:{autoplay:1,controls:1,rel:0,playsinline:1,fs:0,iv_load_policy:3,cc_load_policy:1,cc_lang_pref:'he',hl:'he',origin:'$origin',widget_referrer:'$origin'},
    events:{
      onReady:function(e){e.target.playVideo();Android.ready(i);},
      onStateChange:function(e){if(e.data==1)Android.playing(i);if(e.data==0)Android.ended(i);},
      onError:function(e){Android.error(i,e.data);if(!next())Android.failed(e.data);}
    }});
}
function next(){i++;if(i<keys.length){player.loadVideoById(keys[i]);return true;}return false;}
function nextOrEnd(){if(!player||!next())Android.ended(-1);}
function toggle(){if(!player||!player.getPlayerState)return;if(player.getPlayerState()==1)player.pauseVideo();else player.playVideo();}
function seek(d){if(player&&player.getCurrentTime)player.seekTo(Math.max(0,player.getCurrentTime()+d),true);}
</script>
<script src="https://www.youtube.com/iframe_api"></script>
</body></html>"""
    }

    private inner class Bridge {
        @JavascriptInterface fun ready(i: Int) = handler.post { ready = true }
        @JavascriptInterface fun playing(i: Int) = handler.post { ready = true }
        @JavascriptInterface fun error(i: Int, code: Int) = handler.post { ready = true }
        @JavascriptInterface fun failed(code: Int) = handler.post { fail() }
        @JavascriptInterface fun ended(i: Int) = handler.post { if (keys.size > 1 && i >= 0) js("nextOrEnd()") else finish() }
    }

    private fun fail() {
        failed = true
        handler.removeCallbacks(hideOverlay)
        overlay.text = "This trailer can't play here.\nPress OK to open it in the YouTube app, or Back to close."
        overlay.visibility = View.VISIBLE
    }

    private fun show(text: String, ms: Long) {
        overlay.text = text
        overlay.visibility = View.VISIBLE
        handler.removeCallbacks(hideOverlay)
        handler.postDelayed(hideOverlay, ms)
    }

    private fun js(code: String) = web?.evaluateJavascript(code, null)

    private fun openInYouTubeApp() {
        if (!YouTube.play(this, keys.first())) {
            android.widget.Toast.makeText(this, "Install the YouTube app to watch trailers.", android.widget.Toast.LENGTH_LONG).show()
        }
        finish()
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (event.action != KeyEvent.ACTION_DOWN) {
            return event.keyCode != KeyEvent.KEYCODE_BACK || super.dispatchKeyEvent(event)
        }
        when (event.keyCode) {
            KeyEvent.KEYCODE_BACK, KeyEvent.KEYCODE_ESCAPE -> { finish(); return true }
            KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER,
            KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE, KeyEvent.KEYCODE_MEDIA_PLAY, KeyEvent.KEYCODE_MEDIA_PAUSE, KeyEvent.KEYCODE_SPACE -> {
                if (failed) openInYouTubeApp() else js("toggle()")
                return true
            }
            KeyEvent.KEYCODE_DPAD_RIGHT, KeyEvent.KEYCODE_MEDIA_FAST_FORWARD -> { js("seek(10)"); show("+10s", 800); return true }
            KeyEvent.KEYCODE_DPAD_LEFT, KeyEvent.KEYCODE_MEDIA_REWIND -> { js("seek(-10)"); show("−10s", 800); return true }
            KeyEvent.KEYCODE_DPAD_DOWN, KeyEvent.KEYCODE_MEDIA_NEXT -> {
                if (keys.size > 1) { js("nextOrEnd()"); show("Next trailer", 1200) }
                return true
            }
            KeyEvent.KEYCODE_DPAD_UP -> { show(title, 2500); return true }
        }
        return super.dispatchKeyEvent(event)
    }

    override fun onPause() {
        super.onPause()
        js("if(player&&player.pauseVideo)player.pauseVideo()")
    }

    override fun onDestroy() {
        handler.removeCallbacksAndMessages(null)
        web?.apply { loadUrl("about:blank"); destroy() }
        web = null
        super.onDestroy()
    }

    companion object {
        private const val EXTRA_KEYS = "keys"
        private const val EXTRA_TITLE = "title"

        fun start(context: Context, keys: List<String>, title: String) {
            context.startActivity(
                Intent(context, TrailerActivity::class.java)
                    .putStringArrayListExtra(EXTRA_KEYS, ArrayList(keys))
                    .putExtra(EXTRA_TITLE, title)
            )
        }
    }
}
