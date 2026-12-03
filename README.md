# OpenPod

### Local, open-source wireless collaboration, HDMI-IN, digital signage, BYOM conferencing, and fleet management for reclaimed **Mersive Solstice Pod Gen3 (`SP8096`)** hardware.

Retired Solstice Pod Gen3 boxes were built to sit behind a conference room TV and handle multi-user wireless screen sharing, front-panel HDMI ingest, room scheduling, digital signage, USB camera/mic sharing, and multi-room IT management — until the cloud subscription expired or Android 7 aged out. **OpenPod** brings that full feature set back as a single static ARM64 Go binary (zero external Go dependencies, embedded web UI) running on **[Solstice-Pod-Linux](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Linux)** (Mainline Linux `6.12` LTS) or **[Solstice-Pod-Android](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Android)** (Android 15), with **no cloud account, no license server, and no mandatory client install**.

<p>
  <img src="https://img.shields.io/badge/Language-Go_(Zero_Deps)-00ADD8?style=flat" alt="Go Zero Dependencies" height="18">
  <img src="https://img.shields.io/badge/Target-SP8096_ARM64-2274c7?style=flat" alt="SP8096 ARM64" height="18">
  <img src="https://img.shields.io/badge/OS-Linux_6.12_%7C_Android_15-2ea44f?style=flat" alt="Linux 6.12 and Android 15" height="18">
  <img src="https://img.shields.io/badge/Home_Assistant-MQTT_Discovery-41BDF5?style=flat" alt="Home Assistant MQTT" height="18">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue?style=flat" alt="MIT License" height="18"></a>
</p>

**[Screenshots](#screenshots)** · **[Features](#features)** · **[Honest limitations](#honest-limitations)** · **[Quick start](#quick-start)** · **[API & Home Assistant](docs/API.md)** · **[Build from source](#building-from-source)** · **[Related projects](#related-projects)**

---

## Screenshots

| Idle Welcome Screen (QR, Screen Key & Room Schedule) | Live 1080p HDMI-IN Stage & Compositor |
| :---: | :---: |
| ![OpenPod idle welcome display with scannable QR code, 4-digit Screen Key, live clock, protocol status pills, and room schedule sidebar](docs/images/screenshot-idle.png) | ![OpenPod active display stage showing live 1920x1080 front-panel HDMI-IN capture with Moderator, HDMI Audio, Ink, and Dock controls](docs/images/screenshot-hdmi-stage.png) |

| Browser WebRTC Join, Touchless Markup & Room Controls | Central Fleet Controller (Linux + Android Mixed Fleet) |
| :---: | :---: |
| ![OpenPod browser presenter client showing Share Screen button, Touchless Markup drawing pad, HDMI-IN EDID profiles, display and audio routing, AirPlay, and BYOM USB toggles](docs/images/screenshot-join.png) | ![OpenPod Fleet Controller web dashboard managing multiple Linux 6.12 and Android 15 Pods with live HDMI-IN status, Screen Keys, CEC wake/standby, and bulk signage push](docs/images/screenshot-fleet.png) |

---

## Features

Everything runs locally on your LAN. Guests point a laptop, phone, or tablet browser at the Pod (or scan the on-screen QR code), enter the 4-digit Screen Key, and share — no proprietary desktop installer required.

| Capability | How OpenPod handles it |
| --- | --- |
| **Wireless Multi-User Sharing** | Browser-native WebRTC (`getDisplayMedia()`) over auto-generated local HTTPS (`:8443`), tiled stage compositor, dock/undock tiles, and rotating 4-digit Screen Key + scannable SVG QR code (`/api/qr.svg`). |
| **Touchless Markup** | Vector ink overlay drawn straight from any connected phone or laptop onto the TV display in real time (Cyan, Amber, Coral, and one-tap Clear Ink). |
| **Moderation & Room Lock** | Built-in Moderator drawer on the display UI to toggle approval mode, accept/deny incoming presenters, lock the room, dock or kick individual shares, or clear the stage. |
| **Front-Panel HDMI-IN (`TC358840`)** | Automatic `qcom-camss` + `TC358840` subdevice discovery on Linux 6.12, live `1920×1080` MJPEG feed (`/stream/hdmi.mjpg`), `QUAT_MI2S_TX` stereo audio loopback with mute toggle, Persistent vs. Auto-Hide modes, and live EDID switching (`1080p60-audio`, `720p60-audio`, `vga-640x480`). |
| **AirPlay, Miracast & Dual-Display** | Managed native AirPlay receiver via `uxplay`, `ath10k` Wi-Fi Direct / Miracast capability detection, `xrandr` display modes (`single`, `mirror`, `extend` across HDMI 1 + HDMI 2), and audio output routing (`hdmi1`, `hdmi2`, `3.5mm` jack). |
| **Wireless BYOM (Room USB)** | USB-over-IP (`usbip` / `usbipd`) device enumeration and bind/unbind controls so laptops can mount USB webcams, speakerphones, or capture dongles plugged into the Pod's rear USB 3.0 ports. |
| **Room Calendar & Digital Signage** | Built-in ICS/CalDAV parser for the idle Room Schedule sidebar plus configurable idle-timeout HTML5 Digital Signage iframe overlay. |
| **HDMI-CEC & Guest Wi-Fi AP** | One-click TV wake/standby via `cec-ctl` / `cec-client` and optional local Guest Wi-Fi hotspot control via `nmcli`. |
| **Home Assistant & REST API** | Pure-Go MQTT v3.1.1 client with automatic Home Assistant MQTT Discovery (HDMI-IN signal binary sensor, live Screen Key sensor, connected users sensor) plus an open HTTP REST API (`docs/API.md`). |
| **Central Fleet Controller** | Companion **`openpod-fleet`** dashboard (`fleet/`, single binary or Docker Compose) that polls mixed Linux + Android Pods, shows online/HDMI-IN status and Screen Keys, and pushes bulk CEC wake/standby, EDID profiles, PIN rotations, or digital signage URLs. |

---

## Honest limitations

A few real-world hardware and protocol boundaries to know up front:

- **No HDCP decryption on front HDMI-IN:** The onboard `TC358840` capture path handles unencrypted HDMI sources (laptops, Raspberry Pis, cameras, consoles with HDCP off, another Pod). HDCP-protected streaming sticks/players will not decode.
- **AirPlay DRM:** AirPlay mirroring works through open-source `uxplay`, which handles standard screen mirroring and unencrypted video/audio, not FairPlay DRM streaming apps (Netflix, Apple TV+, etc.).
- **No Mersive OEM app protocol:** Mersive's proprietary desktop/mobile Solstice client apps will not talk to OpenPod. Presenters use any modern desktop or mobile browser instead.
- **Self-signed LAN TLS certificate:** Browsers require HTTPS for `getDisplayMedia()` on non-localhost LAN IPs, so OpenPod generates a local ECDSA P-256 certificate (`:8443`) on first run. First-time LAN users accept the browser warning once (or you can put OpenPod behind a local reverse proxy / internal CA).
- **Android 15 HDMI-IN streaming:** The exact same static ARM64 `openpod` binary runs on Android 15 for the welcome screen, QR/Screen Key, browser WebRTC sharing, annotation, moderation, signage, calendar, MQTT, and Fleet management. Front-panel `TC358840` video + stereo audio capture on Android 15 is currently verified at the kernel/CLI layer in **[Solstice-Pod-Android](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Android)** and is not yet wired into the Android `openpod` MJPEG stream endpoint.

---

## Quick start

### 1. Linux 6.12 Pod (`Solstice-Pod-Linux` / Debian 12 ARM64)

Install the optional runtime utilities used for live HDMI-IN streaming, AirPlay, CEC, and BYOM USB sharing:

```bash
sudo apt-get update
sudo apt-get install -y ffmpeg v4l-utils alsa-utils cec-utils uxplay usbip
```

Build or copy the `openpod` binary to `/usr/local/bin/openpod`, then install the included systemd service and Chromium kiosk launcher from `deploy/`:

```bash
sudo install -m 0755 openpod /usr/local/bin/openpod
sudo install -m 0755 deploy/openpod-kiosk.sh /usr/local/bin/openpod-kiosk.sh
sudo install -m 0644 deploy/openpod.service /etc/systemd/system/openpod.service

sudo systemctl daemon-reload
sudo systemctl enable --now openpod.service
```

Launch the TV kiosk display locally (or add `/usr/local/bin/openpod-kiosk.sh` to your XFCE session autostart):

```bash
/usr/local/bin/openpod-kiosk.sh
```

By default, OpenPod listens on:
- **Display / Kiosk UI & REST API:** `http://<pod-ip>:8080/`
- **Presenter WebRTC Join & Markup (HTTPS):** `https://<pod-ip>:8443/join.html`
- **Live HDMI-IN MJPEG Stream:** `http://<pod-ip>:8080/stream/hdmi.mjpg`

### 2. Android 15 Pod (`Solstice-Pod-Android`)

Because `openpod` is compiled as a static Linux ARM64 binary with `CGO_ENABLED=0`, the **exact same executable** runs directly on Android 15 Pods over ADB:

```bash
adb push openpod /data/local/tmp/openpod
adb shell "chmod +x /data/local/tmp/openpod"
adb shell "cd /data/local/tmp && setsid /data/local/tmp/openpod -room 'Conference Room B' >/data/local/tmp/openpod.log 2>&1 </dev/null &"
```

Open `http://127.0.0.1:8080/` in a fullscreen browser/kiosk on the Pod, and connect laptops/phones to `https://<pod-ip>:8443/join.html`.

### 3. Central Fleet Controller (`openpod-fleet`)

Run the fleet dashboard on any Linux server, Raspberry Pi, homelab Docker host, or directly on one of your Pods.

**Option A — Docker Compose (recommended for homelabs / servers):**

```bash
cd fleet
docker compose up -d --build
```

**Option B — Native systemd service on a Linux Pod:**

```bash
sudo install -m 0755 openpod-fleet /usr/local/bin/openpod-fleet
sudo install -m 0644 deploy/openpod-fleet.service /etc/systemd/system/openpod-fleet.service
sudo systemctl daemon-reload
sudo systemctl enable --now openpod-fleet.service
```

Open `http://<controller-ip>:8090/`, enter each Pod's base URL (for example `http://192.168.1.50:8080`), and click **+ Add Pod**. The pod list is persisted automatically in `fleet-pods.json`.

---

## Configuration & CLI flags

OpenPod saves runtime changes (room name, signage URL, calendar URL, HDMI mode, EDID profile, moderation/lock state, and MQTT credentials) to `~/.openpod/config.json` on Linux (or `/data/local/tmp/openpod-data/config.json` on Android).

| Flag | Default | Description |
| --- | --- | --- |
| `-room` | `Conference Room A` | Display room name shown on the welcome screen and AirPlay receiver |
| `-http` | `:8080` | HTTP listen address for the kiosk display UI and REST API |
| `-https` | `:8443` | HTTPS listen address for LAN browser WebRTC screen sharing |
| `-signage` | *(empty)* | Optional HTML5 digital signage URL shown while idle |
| `-signage-idle` | `0` | Idle timeout in seconds before switching to digital signage (`0` disables) |
| `-calendar` | *(empty)* | Optional ICS/CalDAV room calendar feed URL |
| `-mqtt` | *(empty)* | Optional Home Assistant MQTT broker (`host:1883`) for auto-discovery |

For the full **HTTP REST API**, **Fleet Controller API**, **WebSocket protocol**, and **Home Assistant MQTT Auto-Discovery** topics, see **[docs/API.md](docs/API.md)**.

---

## Building from source

Requires **Go 1.22+** and zero third-party Go modules (standard library only; web assets are bundled via `//go:embed`).

```bash
# Build static ARM64 Pod daemon (runs on both Linux 6.12 and Android 15 SP8096)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o openpod .

# Build Central Fleet Controller (change GOARCH=amd64 for x86_64 hosts)
cd fleet
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o openpod-fleet .
```

### Repository layout

- `main.go`, `ws.go`, `qr.go` — HTTP/HTTPS server, RFC 6455 WebSocket signaling hub, auto-TLS ECDSA cert generator, pure-Go ISO/IEC 18004 QR SVG encoder
- `hdmi_linux.go`, `edid.go` — Dynamic `TC358840` + `qcom-camss` pipeline manager, live MJPEG fan-out, `QUAT_MI2S_TX` audio loopback, EDID profile switcher
- `protocols_linux.go`, `byom_linux.go`, `cec_linux.go`, `ap_linux.go` — `uxplay` AirPlay, `ath10k` Miracast detection, `xrandr` dual-display, audio sinks, `usbip` BYOM, HDMI-CEC, Guest Wi-Fi AP
- `calendar.go`, `mqtt.go` — ICS/CalDAV room calendar parser and pure-Go Home Assistant MQTT v3.1.1 auto-discovery bridge
- `web/` — Embedded dark-glassmorphic display UI (`index.html`, `display.js`) and presenter/markup client (`join.html`, `join.js`, `app.css`)
- `fleet/` — Standalone Central Fleet Controller (`main.go`, embedded `web/index.html`, `Dockerfile`, `docker-compose.yml`)
- `deploy/` — Ready-to-use `systemd` unit files (`openpod.service`, `openpod-fleet.service`) and Chromium kiosk launcher (`openpod-kiosk.sh`)

---

## Related projects

- **[Solstice-Pod-Linux](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Linux)** — Mainline Linux `6.12` LTS kernel, device tree, dual-HDMI, and live `TC358840` 1080p60 video + 48 kHz stereo HDMI-IN audio capture port for SP8096.
- **[Solstice-Pod-Android](https://github.com/NotADevIAmaMeatPopsicle/Solstice-Pod-Android)** — Cold-booting Android 15 (LineageOS 22.2) TV port for SP8096 with 4K@60 HDMI, HDMI-CEC, and kernel/CLI HDMI-IN capture tools.
- **[Pod-Patcher](https://github.com/NotADevIAmaMeatPopsicle/Pod-Patcher)** — Single-file cross-platform Rust GUI tool for flashing, upgrading, backing up, and provisioning SP8096 Pods.

## License

[MIT](LICENSE). Independent open-source project unaffiliated with Mersive Technologies.
