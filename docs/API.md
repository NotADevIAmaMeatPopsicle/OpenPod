# OpenPod REST API, WebSocket & Home Assistant MQTT Reference

All Pod HTTP endpoints are served on the `-http` listener (default `:8080`, bound inside the Android TV app) with CORS enabled (`Access-Control-Allow-Origin: *`) for LAN automation scripts and dashboards.

---

## Pod HTTP Endpoints (`:8080` & `:8443`)

### State, QR & Presenter Redirect

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` | `/api/status` | Full JSON state snapshot (`config`, current 4-digit `pin`, `lanIP`, `joinUrl`, `os`, connected `clients`, `hdmi` Phase 2 state, `calendar`, `capabilities`). |
| `GET` | `/api/qr.svg` | Dynamically generated ISO/IEC 18004 QR code SVG encoding `https://<lan-ip>:8443/join.html?pin=<pin>` for instant scan-and-join. |
| `GET` | `/join` or `/join.html` | On HTTP `:8080`, returns `302 Found` redirecting cleanly to `https://<lan-ip>:8443/join.html` while preserving `?pin=` and `?name=` query parameters. |

### Room & Session Controls

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` / `POST` | `/api/config` | Read current persistent configuration (`GET`) or update JSON fields (`POST`: `roomName`, `signageUrl`, `signageIdleSec`, `calendarUrl`, `moderationEnabled`, `locked`, `mqttBroker`, `mqttUser`, `mqttPass`). |
| `GET` / `POST` | `/api/pin/rotate` | Immediately rotate the 4-digit Screen Key and broadcast the updated PIN and QR URL to all connected displays. |
| `GET` / `POST` | `/api/clear` | Stop all active wireless WebRTC shares and return the TV display to the idle welcome screen. |
| `GET` / `POST` | `/api/network/refresh` | Re-detect active Pod LAN IP, regenerate the local TLS SAN certificate if the IP changed, and broadcast the updated `joinUrl`. |

---

## WebSocket Protocol (`/ws`)

Connect via `ws://127.0.0.1:8080/ws` (in-app display WebView) or `wss://<pod-ip>:8443/ws` (LAN presenter browsers):

- **Display client:** `/ws?role=display`
- **Presenter client:** `/ws?role=client&name=<display-name>&pin=<4-digit-key>`

Key JSON message types:
- Server to Client: `welcome`, `state`, `approved`, `kicked`, `peer_left`, `force_stop`, `error`, plus WebRTC `offer` / `answer` / `ice` relay (with `.local` mDNS hostnames rewritten to the client's LAN IP) and `annotate` / `annotate_clear` vector ink strokes.
- Client to Server: `offer`, `answer`, `ice`, `stop_share`, `annotate`, `annotate_clear`, `layout`, and `moderate` (`action`: `approve`, `deny`, `kick`, `dock`, `lock`, `moderation`, `clear_all`).

---

## Home Assistant MQTT Auto-Discovery

Configure `mqttBroker` (`host:1883`), optional `mqttUser`, and `mqttPass` in the TV **OpenPod Settings** drawer (or via `POST /api/config`). OpenPod connects with a built-in pure-Go MQTT v3.1.1 client and publishes retained Home Assistant auto-discovery payloads automatically:

- **State topic (JSON):** `openpod/<node-id>/state`
- **Discovery entities:**
  - `homeassistant/binary_sensor/openpod_<node-id>/hdmi_lock/config` : **HDMI-IN Signal** (`ON` / `OFF`, `device_class: connectivity`, active once Phase 2 HDMI-IN hardware capture is enabled)
  - `homeassistant/sensor/openpod_<node-id>/pin/config` : **Screen Key** (current 4-digit PIN)
  - `homeassistant/sensor/openpod_<node-id>/clients/config` : **Connected Users** (active presenter count)

Example automation trigger: dim conference room lights whenever `sensor.openpod_<node>_connected_users` rises above `0`.
