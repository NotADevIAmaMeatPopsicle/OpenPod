# OpenPod Android TV App Blueprint (`io.openpod.tv`)

Engineering blueprint and build tracker for the self-contained **OpenPod Android TV APK** targeting reclaimed Mersive Solstice Pod Gen3 (`SP8096`) units running Android 15 (`Solstice-Pod-Android`), with zero `adb` scripts, no browser address bars, and no dead UI controls.

> **Target hardware:** `SP8096` (Snapdragon 820 `APQ8096`, `4 GB` RAM, `32 GB` eMMC, `4096x2160` HDMI 1 + `1080p60` HDMI 2, front `TC358840` HDMI-IN, Gigabit Ethernet, `QCA6174A` 5 GHz Wi-Fi).
> **OS baseline:** Android 15 (`LineageOS 22.2`, `Solstice-Pod-Android`).

---

## 1. Product Goals & Quality Bar

1. **Zero `adb` setup for end users:** Install one signed APK, open **OpenPod** on the Android TV launcher, and the room is live immediately.
2. **True frameless TV display:** Zero browser URL bar, zero Android top `StatusBar`, and zero bottom `Taskbar`. Edge-to-edge full-screen output during active sharing with auto-hiding controls.
3. **TV remote first:** Every interactive element on the Pod UI (Settings drawer, Moderator panel, tile actions) must be reachable and clearly focused with standard D-pad (`DPAD_UP/DOWN/LEFT/RIGHT`, `OK`, `BACK`, `MENU`) without requiring a mouse.
4. **Honest platform awareness:** Never render unsupported buttons (Linux AirPlay, `usbip` BYOM) inside the Android TV UI, and gate Dual-Display / HDMI-IN controls behind live hardware capability flags (`capabilities.dualDisplay`, `capabilities.hdmiIn`).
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
    Act --> Audio["HdmiAudioPlayer (48 kHz Foreground AudioTrack)"]
    Act --> Prefs["TV Remote Settings Drawer (D-pad / SharedPrefs)"]
    TC["Phase 2 Daemon: pod-hdmi-daemon (127.0.0.1:8085)"] -->|/stream.mjpg + /status| GoSrv
    TC -->|/audio.pcm| Audio
```

### Module Layout Inside `OpenPod`

```text
OpenPod/
  main.go, ws.go, qr.go, calendar.go, mqtt.go
  daemon/
    pod-hdmi-daemon.c                # Static ARM64 root HDMI-IN capture, JPEG & QUAT_MI2S daemon (:8085)
  web/                               # Embedded Web UI & join client
  android/
    build-apk.sh                     # Self-contained Go ARM64 + aapt2 + javac 17 + d8 + apksigner build
    app/src/main/
      AndroidManifest.xml            # LEANBACK_LAUNCHER + INTERNET + FOREGROUND_SERVICE_DATA_SYNC
      java/io/openpod/tv/
        Prefs.java                   # SharedPreferences wrapper for room & background behavior
        OpenPodApp.java              # Application init & notification channel setup
        EngineApi.java               # Loopback HTTP client for :8080/api/*, HDMI-IN & Dual-Display controls
        HdmiAudioPlayer.java         # Foreground-gated 48 kHz stereo PCM AudioTrack player (:8085/audio.pcm)
        OpenPodService.java          # Foreground service supervising libopenpod.so, LAN IP, DisplayManager & overlay pill
        SecondaryPresentation.java   # Presentation WebView for HDMI 2 / Display 2 with proportional 4K scaling
        DisplayActivity.java         # Frameless immersive WebView, Presentation sync, AudioTrack gating & D-pad routing
        SettingsOverlay.java         # TV-remote D-pad configuration, HDMI-IN & conditional Dual-Display drawer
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
   * **Dynamic LAN IP & TV display watchers:** Uses `ConnectivityManager.NetworkCallback` to call `POST /api/network/refresh` when Ethernet or Wi-Fi changes, and `DisplayManager.DisplayListener` to report attached TV resolution to `POST /api/display/info` for `Auto (Match TV)` HDMI-IN EDID selection.

2. **Frameless Immersive Display (`DisplayActivity` & `HdmiAudioPlayer`):**
   * `Window.setDecorFitsSystemWindows(false)` + `WindowInsetsController` hiding `statusBars()` and `navigationBars()` with `BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE`.
   * `WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON`.
   * Hardware-accelerated `WebView` loading `http://127.0.0.1:8080/` with `javaScriptEnabled = true`, `domStorageEnabled = true`, `mediaPlaybackRequiresUserGesture = false`, `OpenPodNative` JS bridge, and `onRenderProcessGone` crash recovery.
   * **Foreground-gated Presentation (`SecondaryPresentation` & `DisplayActivity`):** When `DisplayManager.DISPLAY_CATEGORY_PRESENTATION` reports a second active display and `dualDisplayMode` is `"welcome"` or `"hdmi2"`, `DisplayActivity` attaches `SecondaryPresentation` with proportional 4K viewport zoom (`?display=2`, suppressing duplicate Settings UI) and dismisses cleanly on `onPause()` / `onDestroy()`.
   * Foreground-gated `HdmiAudioPlayer` streaming `48 kHz` stereo PCM from `http://127.0.0.1:8085/audio.pcm` strictly between `onResume` and `onPause` when HDMI-IN audio is locked, present, unmuted, and not hidden.

3. **Native TV Remote Settings Drawer (`SettingsOverlay`):**
   * Opened with remote **`MENU`** (or Settings key / on-screen Settings button).
   * Configurable fields synced to `POST /api/config` and `SharedPreferences`: Room Name, Digital Signage URL & Idle Delay, ICS Calendar URL, Home Assistant MQTT Broker/User/Pass, **Keep running in background**, **Show background indicator**, **Launch on boot**, **Rotate PIN**, **Clear Stage**, **Restart Engine**, **Stop OpenPod**, conditional **HDMI-IN Control** (`Auto`/`Pin`/`Hide`, `Mute Audio`, `Re-init HDMI-IN`, and `EDID: Auto` / `1080p60` / `720p60` / `1024x768` / `640x480`), plus conditional **Dual Display** (`Mirror`, `Welcome + Stage`, `HDMI-IN TV 2`, `Swap TV 1 / TV 2`) when two TVs are connected.

---

## 4. Phased Implementation Tracker

### Phase 0: Build Toolchain & Go Engine Updates (Done)
* Built reproducible pure-CLI APK build pipeline (`android/build-apk.sh`: Go 1.22+ static ARM64, OpenJDK 17, Android SDK `platforms;android-35` + `build-tools;35.0.0`).
* Added `-data-dir`, `/api/network/refresh`, dynamic TLS SAN cert regeneration, `capabilities` JSON flags, `.local` mDNS candidate rewriting (`rewriteMDNS()`), and scan-and-join `/join` + `/api/qr.svg?pin=` support to `main.go`.

### Phase 1: v1.0.0 Standalone Wireless Collaboration APK (Done & Verified)
* Implemented `OpenPodService`, `DisplayActivity`, `SettingsOverlay`, `EngineApi`, `Prefs`, `OpenPodApp`, and `BootReceiver`.
* Stripped legacy Linux 6.12 and Fleet Controller artifacts so OpenPod focuses cleanly on Android TV `SP8096` units.
* Passed the full **Hardware Verification Gate** on physical `SP8096` Android 15 hardware: frameless idle display, scan-and-join QR auto-PIN, 30 fps hardware WebRTC decode (`OMX.qcom.video.decoder.vp8`), auto-hiding HUD, connect/disconnect toasts + `Disconnect` button, TV-remote Settings drawer + persistence across restart, background persistence + corner overlay pill + `Stop OpenPod`, and zero crashes/ANRs.

### Phase 2: Front-Panel HDMI-IN (`TC358840`) on Android 15 (Implemented & Verified on Camera Kernel)
* **Native HDMI-IN daemon (`daemon/pod-hdmi-daemon.c`):** Drives `/dev/pod_hdmi_cci` + `msm_camera_v2` ION capture (`CSIPHY0 -> CSID0 -> VFE0 RDI0 -> ISPIF`) with post-ISPIF `LP-11 -> HS` ordering, encodes live YCbCr 4:2:2 `UYVY` frames to Baseline JPEG in pure C (`1080p` at `21-26 fps`, `720p` at `46.5 fps`), serves single-open guarded `48 kHz` stereo `QUAT_MI2S_TX` PCM on `/audio.pcm`, and advertises multi-mode `"OpenPod HDMI"` EDIDs (`1080p60-audio`, `720p60-audio`, `xga-1024x768`, `vga-640x480`).
* **Go + APK + Web UI integration:** Added 1.5 s loopback polling, `/stream/hdmi.mjpg` proxy, `/api/hdmi/{mode,audio,edid,init}`, `DisplayManager` `Auto (Match TV)` EDID matching (`/api/display/info`), `HdmiAudioPlayer`, TV Settings HDMI-IN rows, conditional controller controls in `join.html`, and one-click **Show HDMI-IN** idle return.
* **Live validation:** Verified on RAM-booted camera-kernel Android 15 hardware (`4.4.302-podmin+ #7`) with live laptop HDMI-OUT (`1080p` / `720p` renegotiation, `48 kHz` audio lock, idle hide/restore, and zero crashes). Remaining packaging work is shipping the camera-enabled kernel in an official `Solstice-Pod-Android` eMMC release.
* **Dual-Display (`HDMI 1` + `HDMI 2`) on Android 15 (Implemented & Verified on `main`):** Added `POST /api/display/dual`, `dualDisplay` state, `role=display2` WS isolation, `SecondaryPresentation` (with proportional 4K scaling), and conditional TV Settings + `join.html` controls (`Mirror` default, `Welcome + Stage`, `HDMI-IN TV 2`, `Swap TV 1 / TV 2`). Verified simultaneously across Display 0 (`1080p`) and Display 1/2 (`4096x2160`) on `SP8096` Android 15 hardware.
