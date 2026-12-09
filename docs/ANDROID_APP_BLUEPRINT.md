# OpenPod Android TV App Blueprint (`io.openpod.tv`)

Engineering blueprint and build tracker for the self-contained **OpenPod Android TV APK** targeting reclaimed Mersive Solstice Pod Gen3 (`SP8096`) units running Android 15 (`Solstice-Pod-Android`), with zero `adb` scripts, no browser address bars, and no dead UI controls.

> **Target hardware:** `SP8096` (Snapdragon 820 `APQ8096`, `4 GB` RAM, `32 GB` eMMC, `4096x2160` HDMI 1 + `1080p60` HDMI 2, front `TC358840` HDMI-IN, Gigabit Ethernet, `QCA6174A` 5 GHz Wi-Fi).
> **OS baseline:** Android 15 (`LineageOS 22.2`, `Solstice-Pod-Android`).

---

## 1. Product Goals & Quality Bar

1. **Zero `adb` setup for end users:** Install one signed APK, open **OpenPod** on the Android TV launcher, and the room is live immediately.
2. **True frameless TV display:** Zero browser URL bar, zero Android top `StatusBar`, and zero bottom `Taskbar`. Edge-to-edge full-screen output during active sharing with auto-hiding controls.
3. **TV remote first:** Every interactive element on the Pod UI (Settings drawer, Moderator panel, tile actions) must be reachable and clearly focused with standard D-pad (`DPAD_UP/DOWN/LEFT/RIGHT`, `OK`, `BACK`, `MENU`) without requiring a mouse.
4. **Honest platform awareness:** Never render unsupported buttons (Linux AirPlay, `usbip` BYOM, dual-display `xrandr` routing) inside the Android TV UI.
5. **Hardware-verified, never done on compile alone:** Every milestone ends with real automated and visual verification on physical `SP8096` Android 15 hardware driving an HDMI TV.

---

## 2. Bench-Proven Design Requirements

Live testing on `SP8096` Android 15 hardware uncovered several WebView and WebRTC quirks baked into the app from day one:

* **WebView autoplay & audio:** Android WebView blocks unmuted `<video autoplay>` by default. Keep `webSettings.setMediaPlaybackRequiresUserGesture(false)` on the native `WebView`, alongside the JavaScript `muted` autoplay fallback and **Mute/Unmute** button in `display.js` so shared video never stalls on a broken-video icon.
* **mDNS `.local` ICE candidate resolution (`errorcode: -105`):** Laptop browsers emit `<uuid>.local` mDNS host candidates inside WebRTC offers/ICE. Android WebView fails to resolve `.local` hostnames. Keep the server-side `rewriteMDNS()` relay fix in `main.go` rewriting `.local` to `r.RemoteAddr` LAN IP.
* **HTTP `:8080/join` to HTTPS `:8443/join.html` redirect:** Keep the automatic `302` redirect on non-TLS `/join` and `/join.html` preserving `?pin=` and `?name=` query parameters instead of throwing `"Client sent an HTTP request to an HTTPS server."`
* **Scan-and-join QR:** Keep `/api/qr.svg` encoding `?pin=<PIN>` and auto-join on load in `join.js` with `history.replaceState` cleanup.
* **Auto-hiding active stage:** Edge-to-edge layout (`#stageView.single-tile` zero padding/radius), floating top HUD and tile badges fading out after 3 seconds (`chrome-hidden`), waking cleanly on pointer/touch/key events, and keeping `.dock-bar` hidden when zero tiles are docked.
* **Session connect/disconnect acknowledgement & presenter exit:** Keep the 4-second TV toast (`<Name> connected` / `<Name> disconnected`), the idle `Connected: <names>` status pill, and the presenter **Disconnect** button on `join.html`.
* **Desktop vs. mobile browser clarity:** Mobile browsers lack `getDisplayMedia()`, so `join.html` explains clearly when connected from mobile that Touchless Markup is active while desktop browsers provide WebRTC screen sharing.
* **ROM audio/video baseline (`Solstice-Pod-Android`):**
  * Software AV1 decoders (`c2.android.av1-dav1d.decoder`, `c2.android.av1.decoder`) disabled so WebRTC and streaming decode on Qualcomm Venus hardware (`OMX.qcom.video.decoder.vp8` / `vp9` / `avc` / `hevc`).
  * `STREAM_MUSIC` defaults to `15/15` (`0 dB` full-scale HDMI audio).

---

## 3. Architecture (`OpenPod/android/`)

```mermaid
flowchart LR
    Guest["Presenter Browser (:8443 HTTPS/WSS)"] --> GoSrv["Bundled OpenPod Go Engine (libopenpod.so)"]
    HA["Home Assistant / LAN REST (:8080 / MQTT)"] --> GoSrv
    Svc["Foreground OpenPodService (Watchdog / LAN IP)"] -->|supervises| GoSrv
    GoSrv -->|localhost:8080 WS + REST| Act["DisplayActivity (Immersive Edge-to-Edge)"]
    Act --> WV["Hardware WebView Stage (Autoplay Unmuted)"]
    Act --> Prefs["TV Remote Settings Drawer (D-pad / SharedPrefs)"]
    TC["Phase 2: TC358840 + QUAT_MI2S_TX (Native Helper/JNI)"] -.->|MJPEG + Audio| GoSrv
```

### Module Layout Inside `OpenPod`

```text
OpenPod/
  main.go, ws.go, qr.go, calendar.go, mqtt.go
  web/                               # Embedded Web UI & join client
  android/
    build-apk.sh                     # Self-contained Go ARM64 + aapt2 + javac 17 + d8 + apksigner build
    app/src/main/
      AndroidManifest.xml            # LEANBACK_LAUNCHER + INTERNET + FOREGROUND_SERVICE_DATA_SYNC
      java/io/openpod/tv/
        Prefs.java                   # SharedPreferences wrapper for room & background behavior
        OpenPodApp.java              # Application init & notification channel setup
        EngineApi.java               # Loopback HTTP client for :8080/api/status & :8080/api/config
        OpenPodService.java          # Foreground service supervising libopenpod.so + LAN IP monitor + overlay pill
        DisplayActivity.java         # Frameless immersive WebView + D-pad key routing + OpenPodNative bridge
        SettingsOverlay.java         # TV-remote D-pad configuration drawer
        BootReceiver.java            # Launch-on-boot receiver
      res/
        drawable/tv_banner.png       # 320x180 Android TV / Projectivy launcher banner
        drawable/ic_launcher.png     # OpenPod app icon
        drawable/ic_stat_openpod.png # Notification status icon
        drawable/bg_focus_btn.xml    # D-pad focus highlight state list
        drawable/bg_drawer_panel.xml # Settings drawer panel backdrop
        values/styles.xml            # Fullscreen Dark NoActionBar Leanback theme
```

### Key Native Subsystems

1. **Bundled Engine (`libopenpod.so` via `applicationInfo.nativeLibraryDir`):**
   * Packaging the static ARM64 Go binary as `lib/arm64-v8a/libopenpod.so` lets Android unpack it with execute permissions directly inside the read-only app native lib directory (`W^X` compliant, zero `adb push`).
   * `OpenPodService` stores runtime certs and config in `context.filesDir/openpod-data` (`config.json`, `cert.pem`, `key.pem`) passed via `-data-dir`.
   * **Health watchdog:** Polls `http://127.0.0.1:8080/api/status` every 3 seconds and restarts the child cleanly if needed until stopped via `ACTION_STOP`.
   * **Background persistence & always-on indicator:** Backing out (`BACK`) or pressing `HOME` keeps `OpenPodService` running in the background by default (`moveTaskToBack(true)`) so accidental exits resume cleanly and MQTT stays online. Shows a persistent foreground notification (`Resume` / `Stop OpenPod`) plus an optional compact corner overlay pill (`● OpenPod • PIN <pin>`) controlled by **Show background indicator** in Settings.
   * **Dynamic LAN IP watcher:** Uses `ConnectivityManager.NetworkCallback` to call `POST /api/network/refresh` when Ethernet or Wi-Fi changes so `lanIP`, the self-signed SAN cert, and the on-screen QR code stay current automatically.

2. **Frameless Immersive Display (`DisplayActivity`):**
   * `Window.setDecorFitsSystemWindows(false)` + `WindowInsetsController` hiding `statusBars()` and `navigationBars()` with `BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE`.
   * `WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON`.
   * Hardware-accelerated `WebView` loading `http://127.0.0.1:8080/` with `javaScriptEnabled = true`, `domStorageEnabled = true`, `mediaPlaybackRequiresUserGesture = false`, and `OpenPodNative.openSettings()` bridge.

3. **Native TV Remote Settings Drawer (`SettingsOverlay`):**
   * Opened with remote **`MENU`** (or Settings key / on-screen Settings button).
   * Configurable fields synced to `POST /api/config` and `SharedPreferences`: Room Name, Digital Signage URL & Idle Delay, ICS Calendar URL, Home Assistant MQTT Broker/User/Pass, plus **Keep running in background**, **Show background indicator**, **Launch on boot**, **Rotate PIN**, **Clear Stage**, **Restart Engine**, and **Stop OpenPod**.

---

## 4. Phased Implementation Tracker

### Phase 0: Build Toolchain & Go Engine Updates (Done)
* Built reproducible pure-CLI APK build pipeline (`android/build-apk.sh`: Go 1.22+ static ARM64, OpenJDK 17, Android SDK `platforms;android-35` + `build-tools;35.0.0`).
* Added `-data-dir`, `/api/network/refresh`, dynamic TLS SAN cert regeneration, `capabilities` JSON flags, `.local` mDNS candidate rewriting (`rewriteMDNS()`), and scan-and-join `/join` + `/api/qr.svg?pin=` support to `main.go`.

### Phase 1: v1.0.0 Standalone Wireless Collaboration APK (Done & Verified)
* Implemented `OpenPodService`, `DisplayActivity`, `SettingsOverlay`, `EngineApi`, `Prefs`, `OpenPodApp`, and `BootReceiver`.
* Stripped legacy Linux 6.12 and Fleet Controller artifacts so OpenPod focuses cleanly on Android TV `SP8096` units.
* Passed the full **Hardware Verification Gate** on physical `SP8096` Android 15 hardware: frameless idle display, scan-and-join QR auto-PIN, 30 fps hardware WebRTC decode (`OMX.qcom.video.decoder.vp8`), auto-hiding HUD, connect/disconnect toasts + `Disconnect` button, TV-remote Settings drawer + persistence across restart, background persistence + corner overlay pill + `Stop OpenPod`, and zero crashes/ANRs.

### Phase 2: Front-Panel HDMI-IN (`TC358840`) on Android 15 (Planned)
* **Kernel integration:** Package the `CONFIG_MSMB_CAMERA=y` Android 15 boot image in `Solstice-Pod-Android` to expose `/dev/pod_hdmi_cci` and V4L2/CSI capture nodes.
* **Native HDMI-IN feeder:** Bundle a native Android helper (`tc_ctrl` + capture pipeline) so OpenPod detects HDMI lock (`TC358840` `SYS_STATUS`), loads EDID profiles (`1080p60-audio`, `720p60-audio`, `vga-640x480`), streams low-latency `1080p` frames into the stage, and plays `QUAT_MI2S_TX` stereo capture audio with Persistent vs. Auto-Hide modes.
* **Live validation gate:** Verify simultaneous laptop HDMI-OUT to Pod front HDMI-IN video/audio alongside WebRTC wireless sharing on an HDMI TV.
