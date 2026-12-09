# Changelog

All notable changes to OpenPod are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

- Phase 2 front-panel HDMI-IN (`TC358840`) integration planned once the camera kernel is packaged in `Solstice-Pod-Android`.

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
