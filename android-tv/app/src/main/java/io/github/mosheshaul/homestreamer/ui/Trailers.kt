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
import io.github.mosheshaul.homestreamer.data.Trailer
import io.github.mosheshaul.homestreamer.data.TrailerAnswer
import io.github.mosheshaul.homestreamer.player.TrailerActivity

/**
 * Opens trailers in the YouTube app. Used only when a trailer can't play in
 * Home Streamer's own trailer player (TrailerActivity): on TVs the YouTube app
 * may ask "Who's watching?" and then forget which video to play.
 */
object YouTube {
    private val apps = listOf("com.google.android.youtube.tv", "com.google.android.youtube", "com.amazon.firetv.youtube")

    fun play(context: Context, key: String): Boolean {
        val intents = apps.map {
            Intent(Intent.ACTION_VIEW, Uri.parse("https://www.youtube.com/watch?v=$key")).setPackage(it)
        } + listOf(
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

/**
 * Plays trailers in Home Streamer's own trailer player, starting with [first]
 * and going on to the others if one won't play. Trailers that only play on
 * YouTube itself open in the YouTube app.
 */
fun playTrailers(context: Context, a: TrailerAnswer, first: Trailer) {
    val list = listOf(first) + a.trailers.filter { it != first }
    val here = list.filter { it.embeddable }.map { it.key }
    if (here.isNotEmpty()) {
        TrailerActivity.start(context, here, a.label)
    } else if (!YouTube.play(context, first.key)) {
        noYouTube(context)
    }
}

/** Plays the best trailer, or returns false when the person should choose (no Hebrew one). */
fun playTrailerIfGood(context: Context, a: TrailerAnswer): Boolean {
    val first = a.trailers.firstOrNull() ?: return false
    if (a.kids) {
        // ילדים: only Hebrew-dubbed trailers are listed.
        Toast.makeText(context, "טריילר מדובב", Toast.LENGTH_SHORT).show()
        playTrailers(context, a, first)
        return true
    }
    if (!a.hebrewFirst && !a.israeli) return false
    if (first.hebrew && !a.israeli) {
        Toast.makeText(context, "Trailer with Hebrew subtitles", Toast.LENGTH_SHORT).show()
    }
    playTrailers(context, a, first)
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
                    a.kids && first == null -> (a.message ?: "No Hebrew-dubbed trailer was found.") + " You can search YouTube for one."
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
                        playTrailers(context, a, first)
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
