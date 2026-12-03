# OpenPod REST API, WebSocket & Home Assistant MQTT Reference

All Pod HTTP endpoints are served on the `-http` listener (default `:8080`) with permissive CORS headers (`Access-Control-Allow-Origin: *`) for LAN room-control panels and automation scripts.

---

## Pod REST API (`:8080`)

### State, QR & Live Stream

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` | `/api/status` | Full JSON state snapshot (room config, current 4-digit PIN, LAN IP, OS, connected clients, HDMI-IN status, calendar, protocols, BYOM, AP). |
| `GET` | `/api/qr.svg` | Dynamically generated ISO/IEC 18004 QR code SVG pointing to `https://<lan-ip>:<https-port>/join.html`. |
| `GET` | `/stream/hdmi.mjpg` | Live `multipart/x-mixed-replace` MJPEG stream from the front `TC358840` HDMI-IN bridge (Linux 6.12). |

### Room & Session Controls

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` / `POST` | `/api/config` | Read current persistent configuration (`GET`) or update JSON fields (`POST`: `roomName`, `signageUrl`, `signageIdleSec`, `calendarUrl`, `moderationEnabled`, `locked`, `hdmiMode`, `mqttBroker`, `mqttUser`, `mqttPass`). |
| `GET` / `POST` | `/api/pin/rotate` | Immediately rotate the 4-digit Screen Key and broadcast to all display clients. |
| `GET` / `POST` | `/api/clear` | Stop all active wireless WebRTC shares and clear the stage. |
| `GET` / `POST` | `/api/reboot` | Reboot the host Pod (`sudo reboot`, after a 500 ms response grace delay). |

### Front HDMI-IN (`TC358840`) & Display Controls

| Method | Endpoint | Query Parameters / Notes |
| --- | --- | --- |
| `GET` / `POST` | `/api/hdmi/init` | Re-initialize the `TC358840` -> `qcom-camss` media pipeline asynchronously. |
| `GET` / `POST` | `/api/hdmi/mode` | `?mode=persistent\|auto\|off` — Keep HDMI-IN pinned on stage, auto-hide when idle, or disable. |
| `GET` / `POST` | `/api/hdmi/audio` | `?mute=1\|0` (or `true\|false`) — Mute or unmute `QUAT_MI2S_TX` HDMI-IN stereo audio loopback. |
| `GET` / `POST` | `/api/hdmi/edid` | `?profile=1080p60-audio\|720p60-audio\|vga-640x480` — Load a new EDID profile onto the front HDMI-IN bridge. |
| `GET` / `POST` | `/api/display/mode` | `?mode=single\|mirror\|extend` — Configure dual HDMI outputs via `xrandr`. |
| `GET` / `POST` | `/api/audio/sink` | `?sink=hdmi1\|hdmi2\|jack` — Switch active audio output sink. |
| `GET` / `POST` | `/api/cec/on` | Send HDMI-CEC Image View On / Active Source wake command to the connected TV. |
| `GET` / `POST` | `/api/cec/off` | Send HDMI-CEC Standby command to the connected TV. |

### Wireless Protocols, BYOM USB & Guest AP

| Method | Endpoint | Query Parameters / Notes |
| --- | --- | --- |
| `GET` / `POST` | `/api/airplay/start` | Start the local `uxplay` AirPlay receiver using the current room name. |
| `GET` / `POST` | `/api/airplay/stop` | Stop the `uxplay` AirPlay receiver. |
| `GET` | `/api/byom/status` | Refresh and return attached USB devices and active `usbip` export state. |
| `GET` / `POST` | `/api/byom/start` | `?host=<client-ip>&busid=<usb-busid>` — Bind and share a Pod USB device via `usbipd`. |
| `GET` / `POST` | `/api/byom/stop` | Unbind exported BYOM USB devices and stop sharing. |
| `GET` / `POST` | `/api/network/ap` | `?action=start&ssid=<name>&pass=<password>` or `?action=stop` — Start/stop local Guest Wi-Fi AP via `nmcli`. |

---

## WebSocket Protocol (`/ws`)

Connect via `ws://<pod-ip>:8080/ws` (local display kiosk) or `wss://<pod-ip>:8443/ws` (LAN presenter browsers):

- **Display client:** `/ws?role=display`
- **Presenter client:** `/ws?role=client&name=<display-name>&pin=<4-digit-key>`

Key JSON message types:
- Server → Client: `welcome`, `state`, `approved`, `kicked`, `force_stop`, `error`, plus WebRTC `offer` / `answer` / `ice` relay and `annotate` / `annotate_clear` vector strokes.
- Client → Server: `offer`, `answer`, `ice`, `stop_share`, `annotate`, `annotate_clear`, `layout`, and `moderate` (`action`: `approve`, `deny`, `kick`, `dock`, `lock`, `moderation`, `clear_all`).

---

## Home Assistant MQTT Auto-Discovery

Pass `-mqtt <broker-host>:1883` at startup (or set `mqttBroker`, `mqttUser`, `mqttPass` via `POST /api/config`). OpenPod connects using a built-in pure-Go MQTT v3.1.1 publisher and publishes retained Home Assistant discovery payloads automatically:

- **State topic (JSON):** `openpod/<node-id>/state`
- **Discovery entities:**
  - `homeassistant/binary_sensor/openpod_<node-id>/hdmi_lock/config` — **HDMI-IN Signal** (`ON` / `OFF`, `device_class: connectivity`)
  - `homeassistant/sensor/openpod_<node-id>/pin/config` — **Screen Key** (current 4-digit PIN)
  - `homeassistant/sensor/openpod_<node-id>/clients/config` — **Connected Users** (active presenter count)

Example Home Assistant automation trigger: turn on room lights or switch an AVR input whenever `binary_sensor.openpod_<room>_hdmi_in_signal` turns `ON`.

---

## Fleet Controller REST API (`:8090`)

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` | `/api/fleet` | Aggregated JSON summary (`total`, `online`, `activeSessions`, `linux`, `android`, and per-Pod status array). |
| `GET` / `POST` | `/api/fleet/add?url=<pod-url>` | Register a Pod URL (e.g., `http://192.168.1.50:8080`) and persist to `fleet-pods.json`. |
| `GET` / `POST` | `/api/fleet/remove?url=<pod-url>` | Remove a Pod from the fleet inventory. |
| `GET` / `POST` | `/api/fleet/action?url=<pod-url\|all>&action=<act>&val=<v>` | Trigger a single-Pod or fleet-wide action (`cec_on`, `cec_off`, `clear`, `pin_rotate`, `edid`, `signage`). |
