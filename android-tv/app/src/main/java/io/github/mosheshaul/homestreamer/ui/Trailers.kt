package io.github.mosheshaul.homestreamer.ui

import android.app.SearchManager
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.unit.dp
import io.github.mosheshaul.homestreamer.data.Item
import io.github.mosheshaul.homestreamer.data.TrailerAnswer

/**
 * Trailers play in the YouTube app. Media3 can't play YouTube links, and an
 * embedded web player is unreliable on TVs (many studio trailers refuse to
 * play embedded, and the remote can't drive it well). The YouTube app works
 * with the remote, and its subtitles button can turn on Hebrew captions when
 * the uploader added them.
 */
object YouTube {
    private val apps = listOf("com.google.android.youtube.tv", "com.google.android.youtube", "com.amazon.firetv.youtube")

    fun play(context: Context, key: String): Boolean {
        val intents = listOf(
            Intent(Intent.ACTION_VIEW, Uri.parse("vnd.youtube:$key")),
            Intent(Intent.ACTION_VIEW, Uri.parse("https://www.youtube.com/watch?v=$key")),
        )
        return intents.any { start(context, it.putExtra("force_fullscreen", true).putExtra("finish_on_ended", true)) }
    }

    /** Opens YouTube's search, for a trailer with Hebrew subtitles that TMDB doesn't list. */
    fun search(context: Context, query: String): Boolean {
        for (pkg in apps) {
            val i = Intent(Intent.ACTION_SEARCH).setPackage(pkg)
                .putExtra(SearchManager.QUERY, query).putExtra("query", query)
            if (start(context, i)) return true
        }
        return start(context, Intent(Intent.ACTION_VIEW, Uri.parse("https://www.youtube.com/results?search_query=" + Uri.encode(query))))
    }

    private fun start(context: Context, intent: Intent): Boolean = try {
        context.startActivity(intent)
        true
    } catch (e: ActivityNotFoundException) {
        false
    } catch (e: SecurityException) {
        false
    }
}

/** Plays the best trailer, or returns false when the person should choose (no Hebrew one). */
fun playTrailerIfGood(context: Context, a: TrailerAnswer): Boolean {
    val first = a.trailers.firstOrNull() ?: return false
    if (!a.hebrewFirst && !a.israeli) return false
    val note = if (first.hebrew && !a.israeli) " · with Hebrew subtitles" else ""
    if (YouTube.play(context, first.key)) {
        Toast.makeText(context, "Trailer: ${a.label}$note", Toast.LENGTH_LONG).show()
    } else {
        noYouTube(context)
    }
    return true
}

fun noYouTube(context: Context) =
    Toast.makeText(context, "Install the YouTube app to watch trailers.", Toast.LENGTH_LONG).show()

/**
 * Shown when there's no trailer with Hebrew subtitles on TMDB, or no trailer at
 * all: play the original one, or search YouTube for a Hebrew one.
 */
@Composable
fun TrailerChoiceDialog(item: Item, a: TrailerAnswer, onDismiss: () -> Unit) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val first = a.trailers.firstOrNull()
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { runCatching { focus.requestFocus() } }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(if (a.found) "Trailer: ${a.label}" else "Trailer for \"${item.name}\"") },
        text = {
            Text(
                when {
                    first != null -> "There's no trailer with Hebrew subtitles listed for this one. You can watch the original trailer, or search YouTube for one with Hebrew subtitles."
                    a.message != null -> a.message + " You can search YouTube for it."
                    else -> "No trailer was found. You can search YouTube for it."
                }
            )
        },
        confirmButton = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (first != null) {
                    AppButton("Play the original trailer", modifier = Modifier.focusRequester(focus), onClick = {
                        onDismiss()
                        if (!YouTube.play(context, first.key)) noYouTube(context)
                    })
                }
                if (a.searchQuery.isNotBlank()) {
                    AppButton(
                        "Search YouTube: ${a.searchQuery}", primary = first == null,
                        modifier = if (first == null) Modifier.focusRequester(focus) else Modifier,
                        onClick = {
                            onDismiss()
                            if (!YouTube.search(context, a.searchQuery)) noYouTube(context)
                        },
                    )
                }
                AppButton("Cancel", onClick = onDismiss, primary = false,
                    modifier = if (first == null && a.searchQuery.isBlank()) Modifier.focusRequester(focus) else Modifier)
            }
        },
    )
}
