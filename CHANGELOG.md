# Changelog

All notable changes to OpenPod are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Phase 2 front-panel HDMI-IN root daemon (`daemon/pod-hdmi-daemon.c`) listening on `127.0.0.1:8085` with `TC358840` CCI bridge setup (`0x82` lock mask + post-ISPIF `LP-11 -> HS` ordering), `msm_camera_v2` ION capture (`CSIPHY0 -> CSID0 -> VFE0 RDI0 -> ISPIF`), pure-C Baseline YCbCr 4:2:2 `UYVY` JPEG encoder (`/stream.mjpg`), single-open guarded ALSA `QUAT_MI2S_TX` 48 kHz stereo capture (`/audio.pcm`), and multi-mode `"OpenPod HDMI"` EDIDs (`1080p60-audio`, `720p60-audio`, `xga-1024x768`, `vga-640x480`).
- Go backend (`main.go`) Phase 2 integration: 1.5-second daemon `/status` polling, dynamic `capabilities.hdmiIn`, `/stream/hdmi.mjpg` streaming proxy, `/api/hdmi/{mode,audio,edid,init}`, `showSeq` un-dock signaling, and `/api/display/info` `Auto (Match TV)` EDID resolver capped at `1080p60`.
- Android TV APK (`HdmiAudioPlayer`, `OpenPodService`, `DisplayActivity`, `SettingsOverlay`, `EngineApi`): foreground-gated 48 kHz stereo `AudioTrack` playback, `DisplayManager` attached-TV resolution auto-reporting, D-pad HDMI-IN diagnostics & controls (`Auto`/`Pin`/`Hide`, `Mute`/`Unmute`, `Re-init HDMI-IN`, resolution picker), and WebView `onRenderProcessGone` crash recovery.
- Conditional HDMI-IN UI controls in `web/index.html`, `web/display.js`, `web/join.html`, and `web/join.js` (shown only when `capabilities.hdmiIn` is true), including one-click **Show HDMI-IN** / clickable **Wired Input** card return (with automatic unmute when returning from dock) from the idle screen after docking or hiding.
- Dual-Display (`HDMI 1` + `HDMI 2`) support (defaulting to `mirror`): Go backend (`main.go` `POST /api/display/dual`, `dualDisplay` / `capabilities.dualDisplay`, `/ws?role=display2`, and multi-display `/api/display/info`), web UI (`?display=1|2` routing and conditional `join.html` Dual-Display section), and Android TV APK (`SecondaryPresentation` with proportional 4K viewport scaling, `DisplayActivity` presentation lifecycle, `OpenPodService` multi-display reporting, and conditional `SettingsOverlay` controls: `Mirror`, `Welcome + Stage`, `HDMI-IN TV 2`, `Swap TV 1 / TV 2`), hardware-verified simultaneously on 2-display `SP8096` Android 15 hardware (`1080p` + `4096x2160`).
- Updated [README.md](README.md), [docs/API.md](docs/API.md), and [docs/ANDROID_APP_BLUEPRINT.md](docs/ANDROID_APP_BLUEPRINT.md) for Phase 2 HDMI-IN and Dual-Display endpoints, architecture, and live hardware validation status.

## [1.0.0] - 2026-12-09

### Added
- Native Android TV app (`io.openpod.tv`, title `OpenPod`) built in pure Java 17 with standard Android SDK tooling (`android/build-apk.sh`), Leanback TV launcher banner (`320x180`), and icon.
- Bundled static ARM64 Go backend compiled directly into the APK as `lib/arm64-v8a/libopenpod.so` with `-data-dir` runtime storage inside app files (`W^X` compliant, zero `adb push` needed).
- Immersive frameless `DisplayActivity` hiding the Android status bar and taskbar with zero browser address bar, `FLAG_KEEP_SCREEN_ON`, and `OpenPodNative` JS bridge.
- Persistent foreground `OpenPodService` supervising the Go engine with a 3-second health watchdog, dynamic `ConnectivityManager` LAN IP refresh (`/api/network/refresh` + live TLS SAN cert regeneration), and `BootReceiver` auto-start option.
- Background persistence when pressing `Back` or `Home`, notification bar `Resume` and `Stop OpenPod` actions, optional floating corner background indicator (`● OpenPod • PIN <pin>`), and TV-remote D-pad `SettingsOverlay` drawer.
- Scan-and-join QR support: `/api/qr.svg` encodes `https://<lan-ip>:8443/join.html?pin=<pin>`, HTTP `:8080/join` redirects (`302`) to HTTPS while preserving query parameters, and `join.html` auto-joins with the scanned PIN and clears it from browser history.
- Presenter connection feedback: 4-second TV toast banner on connect/disconnect, persistent idle `Connected:` pill, and explicit `Disconnect` button in `join.html`.
- Edge-to-edge full-screen WebRTC stage with 3-second auto-hiding HUD (`chrome-hidden`), `Fullscreen` toggle, `Mute`/`Unmute` autoplay fallback, and mobile browser guidance on `join.html`.

### Changed
- Scoped the OpenPod repository exclusively to Android TV (`io.openpod.tv`), removing legacy Linux 6.12 platform files, `systemd` units, Fleet Controller, and old manual `adb push` workflow docs.
- Rewrote WebRTC SDP/ICE `.local` mDNS host candidates on the Go signaling server (`rewriteMDNS()`) so Android WebView connects reliably to laptop browsers without mDNS resolution failures.
- Enabled `mediaPlaybackRequiresUserGesture = false` in native `WebView` settings for unmuted shared audio playback.
