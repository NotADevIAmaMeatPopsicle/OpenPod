# OpenPod

Open-source wireless collaboration, HDMI-IN, digital signage, BYOM conferencing, Home Assistant MQTT, and fleet-management suite for reclaimed **Mersive Solstice Pod Gen3 (`SP8096`)** hardware running **Mainline Linux 6.12** or **Android 15**.

## Current Status — All 5 Phases Complete & Hardware-Verified

Both **OpenPod** (`openpod`, `6.1 MB` static ARM64 Go binary, zero external dependencies) and **OpenPod Fleet Controller** (`openpod-fleet`, `5.2 MB` static ARM64 Go binary + Docker image) are built and live-verified across **both** your Linux 6.12 Pod and Android 15 Pod:

| Phase | Scope | Status | Live Hardware Verification |
| --- | --- | --- | --- |
| **Phase 1 (MVP)** | Static ARM64 Go server, HTTP (`:8080`) + auto-TLS HTTPS (`:8443`), Screen Key, Browser WebRTC multi-share, live `TC358840` HDMI-IN Persistent Post + `QUAT_MI2S_TX` audio loopback/mute, Touchless Annotation, HTML5 Digital Signage idle overlay, OpenControl REST API, HDMI-CEC | **Complete** | Verified on Linux Pod (`192.168.87.32`): live 1920×1080@60 lock & `171,663`-byte live JPEG frame over `/stream/hdmi.mjpg` |
| **Phase 2** | Pure-Go Version 4-L scannable QR SVG (`/api/qr.svg`), ICS/CalDAV Room Calendar parser (`calendar.go`), Moderator Panel UI (Accept/Deny/Kick/Lock/Moderation), persistent `~/.openpod/config.json`, EDID profile switcher (`1080p60`/`720p60`/`VGA`), `openpod.service` + `openpod-kiosk.sh` | **Complete** | Verified `openpod.service` active on Linux Pod (`192.168.87.32`), `/api/qr.svg` serving valid 33×33 QR SVG |
| **Phase 3** | Native AirPlay (`uxplay` 1.62-1), Miracast Wi-Fi Direct P2P detection (`ath10k`), Dual-Display (`single`/`mirror`/`extend` via `xrandr`), Audio Sink selector (`hdmi1`/`hdmi2`/`jack`) | **Complete** | `uxplay` installed & detected (`airplayInstalled: true`), `miracastSupported: true` verified on `wlp1s0` |
| **Phase 4** | Wireless BYOM USB-over-IP (`usbip` / `usbipd` device enumeration & bind/unbind + live BYOM Display banner) + native Android 15 parity (same static ARM64 binary running on `b30b2d10`) | **Complete** | `usbip` live-enumerating attached USB devices on Linux Pod; same `openpod` binary verified live on Android 15 Pod (`192.168.87.75`) |
| **Phase 5** | Central Fleet Controller (`OpenPod/fleet/` + `Dockerfile` + `docker-compose.yml`), Home Assistant pure-Go MQTT v3.1.1 Auto-Discovery (`mqtt.go`), Guest Wi-Fi AP mode (`ap_linux.go` via `nmcli`) | **Complete** | `openpod-fleet.service` active on `192.168.87.32:8090` reporting `2/2 online` (`Linux: 1 · Android: 1`) |

## Live Lab Endpoints

- **Fleet Controller Dashboard (manages all Pods):** `http://192.168.87.32:8090/`
- **Linux 6.12 Pod (`192.168.87.32`):**
  - Display / Kiosk UI: `http://192.168.87.32:8080/`
  - Browser WebRTC Share & Markup: `https://192.168.87.32:8443/join.html`
  - Live HDMI-IN Stream: `http://192.168.87.32:8080/stream/hdmi.mjpg`
  - Local Kiosk Launcher: `/usr/local/bin/openpod-kiosk.sh`
- **Android 15 Pod (`192.168.87.75`):**
  - Display UI: `http://192.168.87.75:8080/`
  - Browser WebRTC Share & Markup: `https://192.168.87.75:8443/join.html`

## Building from Source (Zero External Go Dependencies)

```bash
# Pod daemon + embedded web UI (runs on both Linux 6.12 and Android 15 ARM64)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o openpod .

# Central Fleet Controller (runs on ARM64 Pod, x86_64 server, or Docker)
cd fleet && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o openpod-fleet .
```

## Remaining Optional Enhancements
- Wrap the verified Android 15 `msm_camera_v2` (`android_hdmi_cap`) + `QUAT_MI2S_TX` (`android_rec`) capture tools into a native Android WebView APK for turnkey HDMI-IN playback inside Android's UI (currently verified at the kernel/CLI layer on RAM-booted `android-hdmi-dev-s.img`).
- Optional: flash `android-hdmi-dev-s.img` to Android eMMC `boot` once you authorize flashing, and create a dedicated GitHub repo (`OpenPod`) if you'd like to publish it alongside `Solstice-Pod-Linux` and `Solstice-Pod-Android`.
