# Home Streamer

Watch the videos on your Windows PC on an Android TV, phone or tablet.

- **`server/`**: a small Windows program (`HomeStreamer.exe`, written in Go) that shares your video folders.
- **`android-tv/`**: the Android app for TVs, phones and tablets (Kotlin, Compose for TV, Media3/ExoPlayer).

## What it does

- Browse your folders with the TV remote or by touch, with "Continue watching" and resume. Continue watching is kept on the PC, so you can stop on one device (TV, phone, laptop) and carry on from the same spot on another.
- Plays **MKV, MP4 and AVI** (also M4V, MOV, WebM, TS, WMV, MPG) straight from the PC, so seeking is instant and the PC barely works.
- **Converts on the PC when needed** (with FFmpeg): 4K/HDR/Dolby Vision files a phone can't decode, old DivX/Xvid AVIs, and big files when you're away from home are converted on the fly to 1080p or 720p H.264, with HDR turned into normal colors. Subtitles keep working.
- **Subtitles:**
  - Embedded subtitle tracks inside MKV/MP4 (SRT, SSA/ASS, PGS, and more).
  - **SRT files next to the video**: `Movie.srt`, `Movie.he.srt`, `Movie.heb.srt`, `Movie.en.forced.srt`, and so on. If a folder holds a single video, any `.srt` in it is used, and so are files in a `Subs` or `Subtitles` subfolder.
  - Old Hebrew subtitles saved as Windows-1255 (and other legacy encodings, or UTF-16) are converted, so they never show as gibberish. Languages are detected from the file name, or from the text itself when the name doesn't say.
  - The app remembers the subtitle language you last picked and selects it automatically next time. You can also set the language and text size in **Settings**.
- **Readable names:** release names like `Heart.of.the.Beast.2026.2160p.WEB-DL.DDP5.1-GTM` show as "Heart of the Beast", and episodes as "S01E03".
- **Hebrew titles:** Israeli films and shows show by their Hebrew name ("Lo.Kara.Clum.S01" shows as "לא קרה כלום – עונה 1"), looked up on TMDB. See [Optional: Hebrew titles](#optional-hebrew-titles).
- **Trailers:** hold OK on a folder (or press **▶ Trailer** inside it) to watch its trailer, streamed online from YouTube inside Home Streamer (OK pauses, ◀ ▶ skip, ▼ next trailer, Back closes). The PC works out the film or show from the file and folder names, even a few folders down, and finds the trailer on TMDB. For foreign titles a trailer made for Israel, with Hebrew subtitles, comes first; if there is none you can play the original or search YouTube for one with Hebrew subtitles. Uses the same TMDB key as Hebrew titles.
- Audio formats many TVs can't decode (DTS, TrueHD, and others) are handled by a bundled FFmpeg software decoder.

## 1. Set up the PC

1. Download `HomeStreamer.exe` from the [latest release](../../releases/latest) and put it in its own folder, for example `C:\HomeStreamer\`.
2. Double-click it once. It has no window: its icon (a blue play button) appears next to the clock. Windows may put new icons under the **^** arrow; drag it next to the clock to keep it visible. On the first run it creates `config.json` next to itself and shares your **Videos** folder. Right-click the icon for its menu: **Open the player**, **Choose video folders…**, **Show addresses**, **Show log**, **Start with Windows** and **Quit**.
3. When Windows Firewall asks, allow access on **private networks**. The TV can't connect without this.
4. To share other folders, right-click the icon → **Choose video folders…**, which opens `config.json` in Notepad, and edit `folders`. In JSON, backslashes are written twice:

   ```json
   {
     "name": "Living room PC",
     "port": 8095,
     "folders": [
       "D:\\Movies",
       "D:\\TV Shows"
     ]
   }
   ```

   Folders with no videos inside (for example a Microsoft Office installer in Downloads) are left out of the app automatically. To hide another folder, add `"hide"` with its name or full path:

   ```json
   "hide": ["Some Game", "D:\\Downloads\\Course Videos"]
   ```

   Save, then right-click the icon → **Quit** and start `HomeStreamer.exe` again.
5. To check it's working, right-click the icon → **Open the player**.

**Starts with Windows:** HomeStreamer starts by itself every time you sign in to Windows (turn it off with **Start with Windows** in the menu). If Windows waits at the sign-in screen after a restart, it starts once you sign in. If you made a Startup-folder shortcut with an older version, you can delete it (`Win + R`, `shell:startup`).

Also make sure the PC doesn't go to sleep while you watch (Settings → System → Power).

### Optional: install FFmpeg for conversion

Some files can't play on every device, for example 4K Dolby Vision on a phone, or old DivX/Xvid AVIs. HomeStreamer can convert them while you watch if FFmpeg is installed on the PC:

1. Open **Terminal** (or Command Prompt) on the PC and run:

   ```
   winget install Gyan.FFmpeg
   ```

2. Right-click the icon → **Quit**, and start HomeStreamer again. **Show log** should say "FFmpeg found".

HomeStreamer uses your graphics card's video encoder when it has one (NVIDIA, Intel or AMD), and the processor otherwise. You can also put `ffmpeg.exe` and `ffprobe.exe` next to `HomeStreamer.exe`, or set `"ffmpeg": "C:\\path\\to\\ffmpeg.exe"` in `config.json`.

### Optional: Hebrew titles

Names are looked up on TMDB (themoviedb.org), which needs a free key:

1. Make a free account at [themoviedb.org](https://www.themoviedb.org/signup), then open **Settings → API** and request an API key (choose "Personal" use).
2. In the app (**Settings → Hebrew titles**) or the web player (`http://<PC address>:8095/` → **Settings → Hebrew titles**), paste the key and press **Save**. It is saved on the PC, so this is needed only once.

The PC checks each title once and remembers the answer in `titles.json` next to `config.json`; the key is saved in `config.json` as `"tmdbKey"`. Only titles whose original language is Hebrew are changed. Hebrew names show on every device, usually within a minute; open the folder again to see them.

In the app, **Settings → Video quality** chooses between Automatic (the default), always the original file, or always converting to 1080p or 720p.

## 2. Install the app (TV, phone or tablet)

The app isn't on the Play Store, so you install the APK file yourself:

**Phone or tablet:** open the [latest release](../../releases/latest) in the browser, tap `HomeStreamer-Android.apk`, and allow your browser to install apps when asked.

**TV:**

1. On the TV, install **Downloader** (by AFTVnews) from the Play Store.
2. Allow it to install apps: Settings → Apps → Security & restrictions → **Unknown sources** → turn on Downloader. The exact menu names vary by TV.
3. In Downloader, enter the link to `HomeStreamer-Android.apk` from the [latest release](../../releases/latest) and install it.

Or with a computer on the same network: enable Developer options and network debugging on the TV, then run `adb connect <tv-ip>` and `adb install HomeStreamer-Android.apk`.

## 3. Watch

Open **Home Streamer**. It finds the PC automatically. If it doesn't, type the PC's address (right-click the HomeStreamer icon on the PC → **Show addresses**).

On a phone or tablet:

| Gesture | Action |
| --- | --- |
| Tap | Show the controls |
| Double-tap right / left side | Forward / back 15 seconds |
| Touch and hold | Play at 2× speed until you let go |

TV remote controls in the player:

| Button | Action |
| --- | --- |
| OK | Show the controls (subtitles button, audio and speed in settings) |
| Left / Right (controls hidden) | Back 10 seconds / forward 30 seconds |
| Back | Hide the controls, or leave the video |

## Watch on a Windows laptop (or any computer)

HomeStreamer has a full player built in, so a laptop needs nothing extra installed:

1. On the laptop, open **Microsoft Edge** (or Chrome) and go to the PC's address, for example `http://192.168.1.20:8095`. If the laptop has Tailscale, use the PC's Tailscale address (`http://100.x.x.x:8095`) instead: it works both at home and away.
2. To use it like an app, open Edge's menu **⋯ → Apps → Install this site as an app** (or **More tools → Pin to taskbar**).

The browser player has the same subtitles (SRT files and the subtitles inside the video, Hebrew included), conversion on the PC for files the browser can't play (needs FFmpeg), and "Continue watching", shared with the TV and phone apps.

| Mouse / keyboard | Action |
| --- | --- |
| Click | Play / pause |
| Double-click right / left side | Forward / back 15 seconds |
| Hold the mouse button | Play at 2× speed until you let go |
| Space, ← / →, ↑ / ↓ | Play/pause, ∓15 seconds, volume |
| F / Esc | Full screen / back to the library |

## 4. Watch away from home (Tailscale)

[Tailscale](https://tailscale.com) links your PC and your devices into a private, encrypted network. Nothing is opened on your router, and only devices signed in to your Tailscale account can reach the server.

1. Create a free Tailscale account, then install Tailscale on the **Windows PC** and sign in.
2. Install **Tailscale** from the Play Store on your **phone or tablet** (or TV) and sign in with the same account. Keep it switched on when you're away.
3. Find the PC's Tailscale address. Right-click the HomeStreamer icon → **Show addresses** shows it as "Away from home (Tailscale)", for example `100.101.102.103:8095`.
4. In the Home Streamer app, open **Settings → Away from home**, type that address, and press **Save**.

The app tries the home address first and switches to Tailscale automatically when you're out. The header shows "Away (Tailscale)" when it's using it.

If the app can't connect over Tailscale, Windows may treat the Tailscale network as public. Open **Windows Security → Firewall & network protection → Allow an app through firewall**, find **HomeStreamer**, and tick **Public** too.

Videos are sent as the original file. Away from home, smooth playback depends on your home internet's upload speed: typical 1080p files are fine, but very high-bitrate 4K files may stutter.

## Building from source

- Server: `cd server && go test ./... && GOOS=windows GOARCH=amd64 go build -o HomeStreamer.exe .`
- Android app: open `android-tv/` in Android Studio, or run `./gradlew assembleRelease`.
- GitHub Actions builds both on every push and pull request. Each push to `main` publishes a new release with `HomeStreamer.exe` and `HomeStreamer-Android.apk`.

### Signing the APK

Releases are signed with a permanent key stored in the repository's Actions secrets, so new versions install over the old one. The secrets are `SIGNING_KEYSTORE_B64` (the `.jks` file in base64), `SIGNING_STORE_PASSWORD`, `SIGNING_KEY_ALIAS` and `SIGNING_KEY_PASSWORD`. Keep a private backup of the key: if it's lost, users must uninstall before installing a build signed with a new one. Without the secrets, CI falls back to a throwaway debug key.

## Server API

| Endpoint | Returns |
| --- | --- |
| `GET /api/info` | Server name and version |
| `GET /api/browse?id=<folder id>` | Folder contents. An empty id is the library root |
| `GET /api/video/<id>` | One video with its subtitle files |
| `GET /stream/<id>` | The video file, with HTTP range support |
| `GET /subs/<id>` | A subtitle file as UTF-8 SRT (`?format=vtt` for WebVTT) |
| `GET /api/trailer/{id}` | YouTube trailers for a folder or video, Hebrew-subtitled first |
| `GET /api/settings` | Whether Hebrew titles are on |
| `PUT /api/settings/tmdb` | `{"key": "..."}` checks and saves a TMDB key |
| `GET /api/media/<id>` | Streams inside a video (FFprobe), and whether it can be converted |
| `GET /hls/<id>/index.m3u8?h=1080&br=8000&a=0` | The video converted to HLS (needs FFmpeg) |
| `GET /esubs/<id>/<n>` | A subtitle track extracted from inside the video, as SRT |
| UDP `47820` | Answers `HOMESTREAMER_DISCOVER` broadcasts so the app finds the PC |

The server only serves files inside the shared folders and is meant for your home network. Don't forward its port to the internet.
