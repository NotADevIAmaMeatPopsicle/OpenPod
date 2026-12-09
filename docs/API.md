# OpenPod REST API, WebSocket & Home Assistant MQTT Reference

All Pod HTTP endpoints are served on the `-http` listener (default `:8080`, bound inside the Android TV app) with CORS enabled (`Access-Control-Allow-Origin: *`) for LAN automation scripts and dashboards.

---

## Pod HTTP Endpoints (`:8080` & `:8443`)

### State, QR & Presenter Redirect

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` | `/api/status` | Full JSON state snapshot (`config`, current 4-digit `pin`, `lanIP`, `joinUrl`, `os`, connected `clients`, live `hdmi` object, `dualDisplay` object, `calendar`, dynamic `capabilities` including `hdmiIn` and `dualDisplay`). |
| `GET` | `/api/qr.svg` | Dynamically generated ISO/IEC 18004 QR code SVG encoding `https://<lan-ip>:8443/join.html?pin=<pin>` for instant scan-and-join. |
| `GET` | `/join` or `/join.html` | On HTTP `:8080`, returns `302 Found` redirecting cleanly to `https://<lan-ip>:8443/join.html` while preserving `?pin=` and `?name=` query parameters. |

### Room & Session Controls

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` / `POST` | `/api/config` | Read current persistent configuration (`GET`) or update JSON fields (`POST`: `roomName`, `signageUrl`, `signageIdleSec`, `calendarUrl`, `moderationEnabled`, `locked`, `mqttBroker`, `mqttUser`, `mqttPass`). |
| `GET` / `POST` | `/api/pin/rotate` | Immediately rotate the 4-digit Screen Key and broadcast the updated PIN and QR URL to all connected displays. |
| `GET` / `POST` | `/api/clear` | Stop all active wireless WebRTC shares and return the TV display to the idle welcome screen. |
| `GET` / `POST` | `/api/network/refresh` | Re-detect active Pod LAN IP, regenerate the local TLS SAN certificate if the IP changed, and broadcast the updated `joinUrl`. |

### Front-Panel HDMI-IN & Display Endpoints (`capabilities.hdmiIn: true`)

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` | `/stream/hdmi.mjpg` | Chunked MJPEG stream proxied directly from `pod-hdmi-daemon` (`/stream.mjpg`), flushing frames continuously and cancelling upstream cleanly on client disconnect. |
| `POST` | `/api/hdmi/mode` | Update HDMI-IN stage behavior (`{"mode":"auto"\|"pinned"\|"hidden"}`). Passing `auto` or `pinned` increments `showSeq` to restore docked displays. |
| `POST` | `/api/hdmi/audio` | Mute or unmute TV HDMI-IN stereo playback (`{"muted":true\|false}` or query `?mute=1\|0`). |
| `POST` | `/api/hdmi/edid` | Set HDMI-IN resolution profile (`{"profile":"auto"\|"1080p60-audio"\|"720p60-audio"\|"xga-1024x768"\|"vga-640x480"}`) and trigger `TC358840` EDID + HPD renegotiation. |
| `POST` | `/api/hdmi/init` | Re-initialize the front-panel `TC358840` bridge and toggle HPD (`POST /reinit`). |
| `POST` | `/api/display/info` | Receive attached TV physical modes (`width`, `height`, `name`, `displayCount`, `secondaryWidth`, `secondaryHeight`, `secondaryName`) from `DisplayManager` so `"auto"` selects the highest matching EDID up to `1080p60` and sets `capabilities.dualDisplay` when `displayCount >= 2`. |
| `POST` | `/api/display/dual` | Switch Dual-Display layout (`{"mode":"mirror"\|"welcome"\|"hdmi2","swap":true\|false}`) when `capabilities.dualDisplay` is `true` (defaults to `mirror`, keeping single-TV behavior unchanged). |

### Local HDMI-IN Daemon Loopback (`127.0.0.1:8085`, `daemon/pod-hdmi-daemon.c`)

When running on the camera-enabled Android 15 kernel (`CONFIG_MSMB_CAMERA=y`), the root C daemon exposes loopback endpoints (overridable via `OPENPOD_HDMI_DAEMON`):

- `GET /status`: JSON state (`available`, `locked`, `width`, `height`, `fps`, `audioPresent`, `audioRate`, `edid`, `tpg`).
- `GET /stream.mjpg`: Continuous `multipart/x-mixed-replace` JPEG frames encoded in pure C directly from `UYVY` ION buffers.
- `GET /audio.pcm`: Raw `48000 Hz` stereo `S16_LE` PCM captured from `/dev/snd/pcmC0D0c` (`MultiMedia1 Mixer QUAT_MI2S_TX`), consumed by `HdmiAudioPlayer` while `DisplayActivity` is foreground (`409` if already open).
- `POST /edid?profile=<name>`, `POST /reinit`, `POST /tpg?enable=1|0`: Switch `256B` `"OpenPod HDMI"` EDID profile, re-init `TC358840`, or toggle CSID test-pattern generator.

---

## WebSocket Protocol (`/ws`)

Connect via `ws://127.0.0.1:8080/ws` (in-app display WebView) or `wss://<pod-ip>:8443/ws` (LAN presenter browsers):

- **Display client:** `/ws?role=display` (and `/ws?role=display2` for secondary Presentation webviews, receiving `state`/`annotation` broadcasts without intercepting primary WebRTC offers)
- **Presenter client:** `/ws?role=client&name=<display-name>&pin=<4-digit-key>`

Key JSON message types:
- Server to Client: `welcome`, `state`, `approved`, `kicked`, `peer_left`, `force_stop`, `error`, plus WebRTC `offer` / `answer` / `ice` relay (with `.local` mDNS hostnames rewritten to the client's LAN IP) and `annotate` / `annotate_clear` vector ink strokes.
- Client to Server: `offer`, `answer`, `ice`, `stop_share`, `annotate`, `annotate_clear`, `layout`, and `moderate` (`action`: `approve`, `deny`, `kick`, `dock`, `lock`, `moderation`, `clear_all`).

---

## Home Assistant MQTT Auto-Discovery

Configure `mqttBroker` (`host:1883`), optional `mqttUser`, and `mqttPass` in the TV **OpenPod Settings** drawer (or via `POST /api/config`). OpenPod connects with a built-in pure-Go MQTT v3.1.1 client and publishes retained Home Assistant auto-discovery payloads automatically:

- **State topic (JSON):** `openpod/<node-id>/state`
- **Discovery entities:**
  - `homeassistant/binary_sensor/openpod_<node-id>/hdmi_lock/config` : **HDMI-IN Signal** (`ON` / `OFF`, `device_class: connectivity`, active when the Phase 2 HDMI-IN daemon locks onto a live `TC358840` source)
  - `homeassistant/sensor/openpod_<node-id>/pin/config` : **Screen Key** (current 4-digit PIN)
  - `homeassistant/sensor/openpod_<node-id>/clients/config` : **Connected Users** (active presenter count)

Example automation trigger: dim conference room lights whenever `sensor.openpod_<node>_connected_users` rises above `0`.
