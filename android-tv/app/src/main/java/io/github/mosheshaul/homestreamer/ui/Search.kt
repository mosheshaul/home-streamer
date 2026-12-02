package io.github.mosheshaul.homestreamer.ui

// Finding a title: a letter ruler (A–Z and א–ת) that jumps the list to a
// letter, and a search screen for typing a name with the remote or a
// keyboard, or saying it out loud in Hebrew or English.

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.speech.RecognizerIntent
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import io.github.mosheshaul.homestreamer.data.Api
import io.github.mosheshaul.homestreamer.data.Item
import kotlinx.coroutines.delay

private val Muted = Color(0xFF9AA0A6)
private val ErrorColor = Color(0xFFF28B82)

// ---------- Letter ruler ----------

private const val ENGLISH_LETTERS = "#ABCDEFGHIJKLMNOPQRSTUVWXYZ"
private const val HEBREW_LETTERS = "אבגדהוזחטיכלמנסעפצקרשת"

/**
 * The letter a title is filed under: its first English or Hebrew letter
 * (final forms like ם count as מ), or # for a number.
 */
fun letterOf(name: String): Char? {
    for (c in name) {
        when {
            c.isDigit() -> return '#'
            c in 'a'..'z' || c in 'A'..'Z' -> return c.uppercaseChar()
            c in 'א'..'ת' -> return when (c) {
                'ך' -> 'כ'; 'ם' -> 'מ'; 'ן' -> 'נ'; 'ף' -> 'פ'; 'ץ' -> 'צ'
                else -> c
            }
            c.isLetter() -> return null
        }
    }
    return null
}

/**
 * Two rows of letters, English and then Hebrew (read right to left). Letters
 * with no title in this folder are dimmed and skipped by the remote.
 */
@Composable
fun LetterRuler(available: Set<Char>, onPick: (Char) -> Unit, modifier: Modifier = Modifier) {
    BoxWithConstraints(modifier.fillMaxWidth()) {
        val fit = maxWidth / ENGLISH_LETTERS.length
        // On a TV both rows fit across the screen; on a phone they scroll sideways.
        val scroll = fit < 26.dp
        val keyWidth = if (scroll) 34.dp else min(fit, 40.dp)
        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            RulerRow(ENGLISH_LETTERS, available, keyWidth, scroll, onPick)
            CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Rtl) {
                RulerRow(HEBREW_LETTERS, available, keyWidth, scroll, onPick)
            }
        }
    }
}

@Composable
private fun RulerRow(letters: String, available: Set<Char>, keyWidth: androidx.compose.ui.unit.Dp, scroll: Boolean, onPick: (Char) -> Unit) {
    Row(if (scroll) Modifier.horizontalScroll(rememberScrollState()) else Modifier) {
        for (c in letters) RulerKey(c, c in available, keyWidth) { onPick(c) }
    }
}

@Composable
private fun RulerKey(letter: Char, enabled: Boolean, width: androidx.compose.ui.unit.Dp, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Box(
        Modifier.width(width).height(34.dp)
            .clip(RoundedCornerShape(8.dp))
            .background(if (focused) Color.White else Color.Transparent)
            .onFocusChanged { focused = it.isFocused }
            .clickable(enabled = enabled, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            letter.toString(),
            fontSize = 18.sp,
            fontWeight = FontWeight.Bold,
            color = when {
                focused -> Color(0xFF101317)
                enabled -> Color.White
                else -> Color(0x40FFFFFF)
            },
        )
    }
}

// ---------- Search ----------

/**
 * True when this device has a microphone and a speech recognizer that the app
 * can hand the listening to (Google's, on most phones and Android TVs).
 */
fun canListen(context: Context): Boolean {
    val pm = context.packageManager
    if (!pm.hasSystemFeature(PackageManager.FEATURE_MICROPHONE)) return false
    return runCatching {
        pm.queryIntentActivities(Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH), 0).isNotEmpty()
    }.getOrDefault(false)
}

private fun hasHebrew(s: String) = s.any { it in '֐'..'׿' }

/**
 * Asks the speech recognizer to listen. With no language given it listens for
 * Hebrew and English at once: Hebrew first, English as the second language,
 * with automatic language detection where the recognizer supports it.
 */
private fun speechIntent(language: String?): Intent =
    Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).apply {
        putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
        putExtra(RecognizerIntent.EXTRA_MAX_RESULTS, 5)
        putExtra(RecognizerIntent.EXTRA_PROMPT, "Say a name · אמרו שם של סרט או סדרה")
        val primary = language ?: "he-IL"
        putExtra(RecognizerIntent.EXTRA_LANGUAGE, primary)
        putExtra(RecognizerIntent.EXTRA_LANGUAGE_PREFERENCE, primary)
        if (language == null) {
            // Understood by Google's recognizer; others ignore them.
            putExtra("android.speech.extra.EXTRA_ADDITIONAL_LANGUAGES", arrayOf("en-US"))
            putExtra("android.speech.extra.ENABLE_LANGUAGE_DETECTION", true)
            putExtra("android.speech.extra.LANGUAGE_DETECTION_ALLOWED_LANGUAGES", arrayListOf("he-IL", "en-US"))
            putExtra("android.speech.extra.ENABLE_LANGUAGE_SWITCH", "balanced")
        }
    }

/** What was said, and the recognizer's other guesses. */
class Heard(val text: String, val alternatives: List<String>, val forced: String?)

@Composable
fun SearchPanel(
    server: String?,
    query: String,
    onQueryChange: (String) -> Unit,
    listenFirst: Boolean,
    onOpen: (Item) -> Unit,
    onTrailer: (Item) -> Unit,
    onClose: () -> Unit,
) {
    val context = LocalContext.current
    val isTv = LocalIsTv.current
    var voice by remember { mutableStateOf(canListen(context)) }
    var heard by remember { mutableStateOf<Heard?>(null) }
    var results by remember { mutableStateOf<List<Item>?>(null) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var note by remember { mutableStateOf<String?>(null) }
    var lastLanguage by remember { mutableStateOf<String?>(null) }
    val fieldFocus = remember { FocusRequester() }

    BackHandler(onBack = onClose)

    val listener = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val said = r.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.filter { it.isNotBlank() }
        when {
            r.resultCode == Activity.RESULT_OK && !said.isNullOrEmpty() -> {
                note = null
                heard = Heard(said[0], said.drop(1), lastLanguage)
                onQueryChange(said[0])
            }
            r.resultCode == Activity.RESULT_CANCELED -> note = null
            else -> note = "Didn't catch that. Try again, a little closer to the microphone."
        }
    }

    fun listen(language: String?) {
        lastLanguage = language
        try {
            listener.launch(speechIntent(language))
        } catch (e: ActivityNotFoundException) {
            voice = false
            note = "This device can't listen for speech. Type the name instead."
        }
    }

    LaunchedEffect(Unit) {
        if (listenFirst && voice) {
            listen(null)
        } else {
            repeat(10) {
                withFrameNanos { }
                if (runCatching { fieldFocus.requestFocus() }.isSuccess) return@LaunchedEffect
            }
        }
    }

    // Search as you type, after a short pause.
    LaunchedEffect(query, heard) {
        val h = heard
        val queries = buildList {
            add(query)
            if (h != null && h.text == query) addAll(h.alternatives)
        }.filter { it.isNotBlank() }
        if (queries.isEmpty() || server == null) {
            results = null
            error = if (server == null) "Not connected to the PC." else null
            return@LaunchedEffect
        }
        delay(if (h != null && h.text == query) 0 else 300)
        busy = true
        try {
            results = Api(server).search(queries)
            error = null
        } catch (e: Exception) {
            results = null
            error = if (e.message?.contains("404") == true) "Update HomeStreamer.exe on the PC to search."
            else "Couldn't reach the PC."
        } finally {
            busy = false
        }
    }

    Column(Modifier.fillMaxSize()) {
        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
            Text("Search", fontSize = 24.sp, modifier = Modifier.weight(1f))
            AppButton("Close", onClick = onClose, primary = false)
        }
        Spacer(Modifier.height(12.dp))
        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
            OutlinedTextField(
                value = query,
                onValueChange = { onQueryChange(it) },
                label = { Text("Name of a movie or show · שם של סרט או סדרה") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Text,
                    capitalization = KeyboardCapitalization.None,
                    autoCorrect = false,
                    imeAction = ImeAction.Search,
                ),
                keyboardActions = KeyboardActions(onSearch = { }),
                modifier = Modifier.weight(1f).focusRequester(fieldFocus),
            )
            if (voice) {
                Spacer(Modifier.width(12.dp))
                AppButton("🎤 Speak", onClick = { listen(null) })
            }
            if (query.isNotEmpty()) {
                Spacer(Modifier.width(8.dp))
                AppButton("Clear", onClick = {
                    heard = null
                    onQueryChange("")
                    runCatching { fieldFocus.requestFocus() }
                }, primary = false)
            }
        }
        Spacer(Modifier.height(6.dp))
        val h = heard
        Text(
            when {
                h != null && h.text == query ->
                    (if (hasHebrew(h.text)) "Heard in Hebrew: " else "Heard in English: ") + "\"${h.text}\""
                voice && isTv -> "Type with the remote, or press 🎤 Speak and say the name in Hebrew or English."
                voice -> "Type a name, or tap 🎤 Speak and say it in Hebrew or English."
                else -> "Type part of a name, in Hebrew or English. Titles are found in every folder."
            },
            fontSize = 14.sp, color = Muted,
        )
        // The recognizer guesses the language. If it guessed wrong, say it again in the other one.
        if (voice && h != null && h.text == query) {
            Spacer(Modifier.height(6.dp))
            Row {
                if (h.forced != "en-US") {
                    AppButton("Say it in English", onClick = { listen("en-US") }, primary = false)
                    Spacer(Modifier.width(8.dp))
                }
                if (h.forced != "he-IL") {
                    AppButton("להגיד בעברית", onClick = { listen("he-IL") }, primary = false)
                }
            }
        }
        note?.let { Spacer(Modifier.height(6.dp)); Text(it, fontSize = 15.sp, color = ErrorColor) }
        error?.let { Spacer(Modifier.height(6.dp)); Text(it, fontSize = 15.sp, color = ErrorColor) }
        Spacer(Modifier.height(10.dp))

        val r = results
        when {
            r == null && busy -> Text("Searching…", fontSize = 17.sp)
            r == null -> {}
            r.isEmpty() -> Text("Nothing found for \"$query\".", fontSize = 17.sp)
            else -> LazyColumn(
                verticalArrangement = Arrangement.spacedBy(6.dp),
                contentPadding = PaddingValues(bottom = 32.dp),
            ) {
                item {
                    Text(
                        if (r.size == 1) "1 title" else "${r.size} titles",
                        fontSize = 13.sp, color = Muted,
                    )
                }
                items(r, key = { it.id }) { item ->
                    val where = buildList {
                        if (item.kids) add("ילדים")
                        item.parent?.let { add("in $it") }
                        if (!item.isFolder && item.size > 0) add("%.1f GB".format(item.size / 1_073_741_824.0))
                    }.joinToString("  ·  ")
                    AppListItem(
                        headline = item.name,
                        supporting = where.ifEmpty { null },
                        leading = if (item.isFolder) "📁" else "🎬",
                        onClick = { onOpen(item) },
                        onLongClick = { onTrailer(item) },
                    )
                }
            }
        }
    }
}
