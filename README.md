# OpenPod

### Self-contained Android TV wireless screen sharing, Touchless Markup, signage, and Home Assistant bridge for reclaimed **Mersive Solstice Pod Gen3 (`SP8096`)** boxes.

Retired Solstice Pod Gen3 units make solid living-room and conference-room Android TV hardware once they are unlocked and running **[Solstice-Pod-Android](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Android)** (Android 15 / LineageOS 22.2). Earlier prototypes of OpenPod required pushing a raw Go binary over `adb` and opening a browser tab by hand. OpenPod `1.0.0` replaces that setup with a single signed Android TV APK (`io.openpod.tv`) that bundles its own static ARM64 Go server, starts cleanly from the Leanback launcher, renders edge-to-edge on your TV with no status bar or URL bar, and runs locally over your LAN with zero cloud accounts or proprietary client installs.

**Status:** Verified on physical `SP8096` Android 15 hardware (hardware-accelerated WebRTC `VP8` decode, scan-and-join QR auto-PIN, auto-hiding stage controls, TV-remote Settings drawer, background service indicator, Phase 2 front-panel `TC358840` HDMI-IN video + stereo PCM audio on the camera-enabled Android 15 kernel, and Dual-Display `HDMI 1` + `HDMI 2` output via `SecondaryPresentation`).

<p>
  <img src="https://img.shields.io/badge/Platform-Android_15_TV-2ea44f?style=flat" alt="Android 15 TV" height="18">
  <img src="https://img.shields.io/badge/Target-SP8096_ARM64-2274c7?style=flat" alt="SP8096 ARM64" height="18">
  <img src="https://img.shields.io/badge/Engine-Go_Standard_Library-00ADD8?style=flat" alt="Go Standard Library" height="18">
  <img src="https://img.shields.io/badge/Home_Assistant-MQTT_Discovery-41BDF5?style=flat" alt="Home Assistant MQTT" height="18">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue?style=flat" alt="MIT License" height="18"></a>
</p>

**[Screenshots](#screenshots)** · **[Features](#features)** · **[Honest limitations](#honest-limitations)** · **[Quick start](#quick-start)** · **[Remote & settings](#tv-remote--settings)** · **[API & Home Assistant](docs/API.md)** · **[Build from source](#building-from-source)** · **[Related projects](#related-projects)**

---

## Screenshots

| Frameless Idle Welcome Screen (QR, Screen Key & Schedule) | Edge-to-Edge Live WebRTC Stage (Auto-Hiding HUD) |
| :---: | :---: |
| ![OpenPod Android TV idle display showing scannable scan-and-join QR code, 4-digit Screen Key, room schedule, and clean protocol status](docs/images/screenshot-idle.png) | ![OpenPod fullscreen WebRTC share stage running framelessly with hardware decode and auto-hidden HUD controls](docs/images/screenshot-webrtc-stage.png) |

| TV Remote Settings Drawer (D-Pad First) | Background Service Badge Over TV Launcher |
| :---: | :---: |
| ![OpenPod native Android TV Settings drawer opened over the display showing live room diagnostics, quick actions, background toggles, and config fields](docs/images/screenshot-settings.png) | ![Projectivy TV home screen showing the OpenPod app banner and optional corner background indicator pill](docs/images/screenshot-bg-indicator.png) |

---

## Features

Everything runs directly on the Pod inside `io.openpod.tv`. Guests point any modern desktop or mobile browser at the Pod (or scan the TV QR code), and share or annotate without installing desktop software.

| Capability | How OpenPod handles it |
| --- | --- |
| **Zero-Setup Android TV APK** | Native Android 15 TV app (`android/`) bundles the compiled Go ARM64 binary as `lib/arm64-v8a/libopenpod.so` (`W^X` safe) and launches straight into a frameless `WebView`. |
| **Scan-and-Join QR & Screen Key** | `/api/qr.svg` encodes `https://<pod-ip>:8443/join.html?pin=<PIN>`, HTTP `:8080/join` redirects to HTTPS cleanly, and scanning opens `join.html` with the Screen Key filled and auto-joined. |
| **Full-Bleed WebRTC Stage** | Browser `getDisplayMedia()` over auto-generated LAN HTTPS (`:8443`), full-screen edge-to-edge single share view, 3-second auto-hiding HUD, connect/disconnect TV toasts, and `Mute`/`Unmute` audio autoplay handling. |
| **Front-Panel HDMI-IN (`TC358840`)** | When paired with the camera-enabled Android 15 kernel and `daemon/pod-hdmi-daemon.c` (`127.0.0.1:8085`), captures live `1080p`/`720p`/`1024x768`/`640x480` MJPEG video + `48 kHz` stereo `AudioTrack` audio (`QUAT_MI2S_TX`), auto-matches EDID to the attached TV (`DisplayManager`), and provides `Auto`/`Pin`/`Hide`, `Mute`/`Unmute`, resolution picker, and idle **Show HDMI-IN** return controls. Hidden automatically when the daemon/kernel is absent. |
| **Dual-Display (`HDMI 1` + `HDMI 2`)** | Automatically detects two active HDMI outputs via `DisplayManager` and manages TV 2 with `SecondaryPresentation`. Supports `Mirror` (default single/dual mirrored output), `Welcome + Stage` (live shares/HDMI-IN on TV 1, dedicated Welcome/QR on TV 2), `HDMI-IN TV 2` (wireless stage on TV 1, dedicated wired HDMI-IN on TV 2), and `Swap TV 1 / TV 2`. Hidden automatically when only one TV is attached. |
| **mDNS & Autoplay Fixes Built In** | Server rewrites laptop `.local` mDNS ICE/SDP candidates to the presenter's LAN IP (`rewriteMDNS()`), avoiding Android WebView `-105` hostname failures. |
| **Touchless Markup & Moderation** | Draw Cyan, Amber, or Coral vector ink straight onto the TV display from any connected browser; approve, deny, dock, lock, or clear presenters from the Moderator drawer. |
| **Background Persistence & Corner Badge** | Backing out or hitting `Home` keeps the room live in a foreground service (`OpenPodService`), with a persistent notification (`Resume` / `Stop OpenPod`) and an optional corner pill over video apps. |
| **Room Calendar & Digital Signage** | Built-in ICS/CalDAV parser populates the idle Room Schedule card; optional idle-timeout HTML5 digital signage iframe overlay takes over when the room is empty. |
| **Home Assistant MQTT Bridge** | Zero-dependency Go MQTT v3.1.1 publisher with retained Home Assistant auto-discovery entities for active PIN and connected presenter count. |

---

## Honest limitations

A few real hardware and platform boundaries to know up front:

- **Front-panel HDMI-IN (`TC358840`) requires the camera kernel + root daemon:** Standard `Solstice-Pod-Android` kernels without `CONFIG_MSMB_CAMERA` hide HDMI-IN controls cleanly (`capabilities.hdmiIn: false`). On the camera-enabled Android 15 kernel, `daemon/pod-hdmi-daemon.c` exposes `/status`, `/stream.mjpg`, and `/audio.pcm` on `127.0.0.1:8085` (unencrypted HDMI sources up to `1920x1080p60`; no HDCP decryption).
- **Mobile browsers cannot capture their own screen via `getDisplayMedia()`:** Phones and tablets can scan the QR code to join for Touchless Markup, while desktop/laptop browsers (Chrome, Edge, Firefox) handle full screen and tab audio sharing.
- **No Mersive OEM protocol or proprietary AirPlay/DRM:** Mersive's legacy Solstice client apps do not talk to OpenPod. AirPlay and Linux BYOM USB features are intentionally excluded so the Android TV UI has zero dead buttons.
- **Self-signed LAN HTTPS certificate:** Browsers require HTTPS for `getDisplayMedia()` on non-localhost LAN addresses, so OpenPod generates and caches an ECDSA P-256 certificate in app storage (`cert.pem` / `key.pem`) covering the Pod's active LAN IP. First-time LAN visitors accept the browser certificate warning once.

---

## Quick start

1. Grab the latest signed **`openpod-tv.apk`** from the [Releases](https://github.com/NotADevIAmaMeatPopsicle/OpenPod/releases) page (and verify against `SHA256SUMS.txt`).
2. Install it onto your reclaimed Android 15 Solstice Pod Gen3 (via **Pod-Patcher**, file manager/USB stick, or `adb install -r openpod-tv.apk`).
3. Open **OpenPod** from your Android TV / Projectivy launcher.
4. Connect from a laptop or phone by scanning the TV QR code or visiting `https://<pod-ip>:8443/join.html` and entering the 4-digit Screen Key.

> **Tip on background indicator:** On Android 15, if you want the compact corner status pill (`● OpenPod • PIN <pin>`) to float over other apps while OpenPod runs in the background, open **OpenPod Settings** on the TV and click **Grant Background Overlay Permission** (one-time Android "Display over other apps" toggle). You can also toggle it on or off anytime via **Show background indicator**.

---

## TV remote & settings

`DisplayActivity` runs edge-to-edge without any browser UI or Android system bars:

- **`MENU`** or **Settings button**: Opens the native D-pad **OpenPod Settings** drawer on the right side of the screen.
- **`DPAD` + `OK`**: Navigate live room status, **Rotate PIN**, **Clear Stage**, **Restart Engine**, **Stop OpenPod**, **HDMI-IN Control** (`Auto`/`Pin`/`Hide`, `Mute Audio`, `Re-init HDMI-IN`, and `EDID: Auto` / `1080p60` / `720p60` / `1024x768` / `640x480`), **Dual Display** when two TVs are attached (`Mirror`, `Welcome + Stage`, `HDMI-IN TV 2`, `Swap TV 1 / TV 2`), background/boot switches, room name, digital signage URL/delay, calendar URL, and MQTT broker fields.
- **`BACK` / `HOME`**: Closes any open drawer first, then moves `DisplayActivity` cleanly to the background (keeping `OpenPodService` alive when **Keep running in background** is enabled, and stopping HDMI-IN audio playback until resumed).
- **Stage & idle controls**: Move the mouse/pointer or press any key during an active share to wake the top bar (`Audio`, `Moderator`, `Clear Ink`, `Fullscreen`, `Settings`, `Clear All`). If you dock or hide an active HDMI-IN feed, click **Show HDMI-IN**, the green **HDMI-IN** pill, or the **Wired Input** card on the idle screen (or pick **HDMI: Auto** / **Pin** in Settings) to return immediately.

---

## Configuration

Settings saved in the TV drawer apply immediately via `POST /api/config` and persist across reboots:

- **App preferences (`SharedPreferences`):** `Keep running in background`, `Show background indicator`, `Launch on boot`, plus synced room/signage/calendar/MQTT fields.
- **Go engine state (`<filesDir>/openpod-data/`):** `config.json`, `cert.pem`, and `key.pem` passed via `-data-dir` at service startup.

For the full HTTP REST API, WebSocket messages (`/ws`), and Home Assistant MQTT Auto-Discovery topics, see **[docs/API.md](docs/API.md)**.

---

## Building from source

Building `openpod-tv.apk` requires only standard CLI tools (no Gradle wrapper download or external Go modules required):

- **Go 1.22+** (zero third-party modules)
- **OpenJDK 17** (`javac`, `keytool`)
- **Android SDK** (`platforms;android-35` and `build-tools;35.0.0` with `aapt2`, `d8`, `zipalign`, `apksigner`)
- **Python 3** (used by `build-apk.sh` to append `classes.dex` and `lib/arm64-v8a/libopenpod.so` cleanly)

```bash
# Default SDK path is /opt/android-sdk; override via environment variables if needed
ANDROID_SDK_ROOT=/opt/android-sdk \
OPENPOD_OUT_APK=./out/openpod-tv.apk \
  ./android/build-apk.sh
```

What `android/build-apk.sh` does:
1. Runs `go vet ./...` and cross-compiles `CGO_ENABLED=0 GOOS=linux GOARCH=arm64` into `lib/arm64-v8a/libopenpod.so`.
2. Compiles XML/PNG resources with `aapt2` and links against Android 35 `android.jar`.
3. Compiles Java 17 sources (`java/io/openpod/tv/*.java`), dexes with `d8`, packages `libopenpod.so` uncompressed inside the APK, aligns with `zipalign`, and signs + verifies with `apksigner`.

### Repository layout

- `main.go`, `ws.go`, `qr.go`: Embedded Go HTTP (`:8080`) and TLS (`:8443`) server, WebSocket hub, `.local` mDNS candidate rewriter (`rewriteMDNS()`), auto-SAN TLS generator, and pure-Go QR SVG encoder.
- `calendar.go`, `mqtt.go`: ICS/CalDAV schedule fetcher and zero-dependency MQTT v3.1.1 Home Assistant auto-discovery client.
- `web/`: Embedded dark display UI (`index.html`, `display.js`, `app.css`) and presenter web client (`join.html`, `join.js`).
- `android/`: Complete native Android TV wrapper (`AndroidManifest.xml`, Java 17 source in `java/io/openpod/tv/`, drawables/icons/banners, and `build-apk.sh`).
- `docs/`: [API reference](docs/API.md), [Android TV app blueprint](docs/ANDROID_APP_BLUEPRINT.md), and TV screenshots (`docs/images/`).

---

## Related projects

- **[Solstice-Pod-Hub](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Hub)**: Documentation site and guide covering hardware reverse engineering, Android 15, Mainline Linux 6.12, and flashing tools for SP8096.
- **[Solstice-Pod-Android](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Android)**: Cold-booting Android 15 (LineageOS 22.2) TV port for SP8096 with 4K@60 HDMI, hardware video decode, and full-scale HDMI audio.
- **[Solstice-Pod-Linux](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Linux)**: Mainline Linux `6.12` LTS port with dual-HDMI and live `TC358840` front HDMI-IN video/audio capture for SP8096.
- **[Pod-Patcher](https://github.com/NotADevIAmaMeatPopsicle/Pod-Patcher)**: Single-file cross-platform Rust GUI tool for flashing, backing up, and app provisioning on SP8096 Pods.

## License

[MIT](LICENSE). Independent open-source project unaffiliated with Mersive Technologies.
