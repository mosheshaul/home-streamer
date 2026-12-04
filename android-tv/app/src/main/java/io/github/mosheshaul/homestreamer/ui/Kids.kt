package io.github.mosheshaul.homestreamer.ui

// The ילדים (kids) library: a rainbow entry pinned at the top of the home
// screen, and big, colorful tiles inside it.

import android.graphics.BitmapFactory
import android.util.LruCache
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.tv.material3.Border
import androidx.tv.material3.ClickableSurfaceDefaults
import androidx.tv.material3.Surface as TvSurface
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.net.HttpURLConnection
import java.net.URL

const val KIDS_ID = "@kids"

/** Pairs of bright colors, one pair per tile, in turn. */
private val kidsPalette = listOf(
    Color(0xFFFF6B6B) to Color(0xFFFFA94D), // strawberry → orange
    Color(0xFFFFD43B) to Color(0xFFFFA94D), // lemon → orange
    Color(0xFF69DB7C) to Color(0xFF38D9A9), // lime → mint
    Color(0xFF4DABF7) to Color(0xFF748FFC), // sky → periwinkle
    Color(0xFFDA77F2) to Color(0xFFF783AC), // grape → bubblegum
    Color(0xFF3BC9DB) to Color(0xFF69DB7C), // aqua → lime
)

private val kidsIcons = listOf("🦁", "🐻", "🦄", "🚀", "🐠", "🎈", "🐸", "🌟", "🐼", "🦖", "🐙", "🍭")

/** Dark ink on the bright tiles, for easy reading. */
private val Ink = Color(0xFF1B1B3A)

/** The background behind the ילדים library: a deep purple-to-blue night sky. */
val KidsBackground = Brush.verticalGradient(listOf(Color(0xFF2B1055), Color(0xFF16245C), Color(0xFF0F3057)))

private val rainbow = Brush.horizontalGradient(
    listOf(Color(0xFFFF5F6D), Color(0xFFFFC371), Color(0xFF47E891), Color(0xFF4FACFE), Color(0xFFB06AB3))
)

private val bigShadow = Shadow(Color(0x55000000), Offset(0f, 3f), 4f)

/** A clickable rounded shape that grows and gets a white ring when the remote is on it. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun KidsSurface(
    onClick: () -> Unit,
    modifier: Modifier,
    onLongClick: (() -> Unit)? = null,
    content: @Composable BoxScope.() -> Unit,
) {
    val shape = RoundedCornerShape(28.dp)
    if (LocalIsTv.current) {
        TvSurface(
            onClick = onClick,
            onLongClick = onLongClick,
            modifier = modifier,
            shape = ClickableSurfaceDefaults.shape(shape),
            colors = ClickableSurfaceDefaults.colors(
                containerColor = Color.Transparent,
                focusedContainerColor = Color.Transparent,
                pressedContainerColor = Color.Transparent,
            ),
            scale = ClickableSurfaceDefaults.scale(focusedScale = 1.04f),
            border = ClickableSurfaceDefaults.border(
                focusedBorder = Border(BorderStroke(4.dp, Color.White), shape = shape),
            ),
            content = content,
        )
    } else {
        Box(
            modifier.clip(shape).combinedClickable(onClick = onClick, onLongClick = onLongClick),
            content = content,
        )
    }
}

/** The ילדים entry, first on the home screen. */
@Composable
fun KidsBanner(onClick: () -> Unit, modifier: Modifier = Modifier) {
    KidsSurface(onClick = onClick, modifier = modifier.fillMaxWidth().height(112.dp)) {
        Row(
            Modifier.fillMaxSize().background(rainbow).padding(horizontal = 24.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("🧸", fontSize = 48.sp)
            Spacer(Modifier.width(18.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    "ילדים",
                    style = TextStyle(fontSize = 38.sp, fontWeight = FontWeight.ExtraBold, color = Color.White, shadow = bigShadow),
                )
                Text(
                    "סרטים וסדרות לילדים, וכל מה שמדובב לעברית",
                    style = TextStyle(fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = Color.White, shadow = bigShadow),
                    maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
            }
            Text("🎈🦄🚀🌈", fontSize = 34.sp)
        }
    }
}

/** The line at the top of the ילדים library. */
@Composable
fun KidsHeader() {
    Text(
        "🌈  בחרו סרט!  ⭐",
        style = TextStyle(fontSize = 22.sp, fontWeight = FontWeight.Bold, color = Color(0xFFFFE066), shadow = bigShadow),
        modifier = Modifier.padding(bottom = 4.dp),
    )
}

/** Posters already loaded, by address, so scrolling back doesn't fetch them again. */
private val posterCache = LruCache<String, ImageBitmap>(80)

/** Fetches a poster from the PC; null when it isn't there. */
private suspend fun loadPoster(url: String): ImageBitmap? = withContext(Dispatchers.IO) {
    posterCache.get(url)?.let { return@withContext it }
    runCatching {
        val conn = URL(url).openConnection() as HttpURLConnection
        conn.connectTimeout = 5000
        conn.readTimeout = 30000 // the PC may need a moment to take a frame from the video
        try {
            if (conn.responseCode != 200) return@runCatching null
            val bytes = conn.inputStream.use { it.readBytes() }
            val opts = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)
            var sample = 1
            while (opts.outWidth / (sample * 2) >= 240) sample *= 2
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size, BitmapFactory.Options().apply { inSampleSize = sample })
                ?.asImageBitmap()?.also { posterCache.put(url, it) }
        } finally {
            conn.disconnect()
        }
    }.getOrNull()
}

/** One title in the ילדים library: a big, bright tile with the film's poster (or an animal). */
@Composable
fun KidsTile(
    name: String,
    details: String?,
    index: Int,
    onClick: () -> Unit,
    onLongClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
    posterUrl: String? = null,
) {
    val (from, to) = kidsPalette[index % kidsPalette.size]
    var poster by remember(posterUrl) { mutableStateOf(posterUrl?.let { posterCache.get(it) }) }
    LaunchedEffect(posterUrl) {
        if (posterUrl != null && poster == null) poster = loadPoster(posterUrl)
    }
    val tall = posterUrl != null
    KidsSurface(onClick = onClick, onLongClick = onLongClick, modifier = modifier.fillMaxWidth().height(if (tall) 128.dp else 88.dp)) {
        Row(
            Modifier.fillMaxSize().background(Brush.horizontalGradient(listOf(from, to))).padding(horizontal = 18.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val p = poster
            if (p != null) {
                Image(
                    p, contentDescription = null, contentScale = ContentScale.Crop,
                    modifier = Modifier.width(74.dp).height(110.dp).clip(RoundedCornerShape(12.dp)),
                )
            } else {
                Box(
                    Modifier.size(if (tall) 74.dp else 60.dp).clip(CircleShape).background(Color(0x66FFFFFF)),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(kidsIcons[index % kidsIcons.size], fontSize = 32.sp)
                }
            }
            Spacer(Modifier.width(18.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    name, fontSize = 22.sp, fontWeight = FontWeight.ExtraBold, color = Ink,
                    maxLines = if (tall) 2 else 1, overflow = TextOverflow.Ellipsis,
                )
                if (!details.isNullOrEmpty()) {
                    Text(details, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = Ink.copy(alpha = 0.8f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            Text("▶", fontSize = 26.sp, color = Ink.copy(alpha = 0.7f))
        }
    }
}
