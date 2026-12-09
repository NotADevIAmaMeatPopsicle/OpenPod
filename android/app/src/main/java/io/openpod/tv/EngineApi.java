package io.openpod.tv;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;

public final class EngineApi {
    private static final String BASE = "http://127.0.0.1:8080";

    private EngineApi() {}

    public static final class StatusSnapshot {
        public final boolean running;
        public final String pin;
        public final String lanIP;
        public final String joinUrl;
        public final String roomName;
        public final String osLabel;
        public final int clientCount;
        public final boolean hdmiAvailable;
        public final boolean hdmiLocked;
        public final int hdmiWidth;
        public final int hdmiHeight;
        public final double hdmiFps;
        public final boolean hdmiAudioPresent;
        public final int hdmiAudioRate;
        public final boolean hdmiAudioMuted;
        public final String hdmiMode;
        public final String hdmiEdid;
        public final String hdmiEdidMode;
        public final int displayWidth;
        public final int displayHeight;

        public StatusSnapshot(boolean running, String pin, String lanIP, String joinUrl,
                              String roomName, String osLabel, int clientCount,
                              boolean hdmiAvailable, boolean hdmiLocked, int hdmiWidth, int hdmiHeight,
                              double hdmiFps, boolean hdmiAudioPresent, int hdmiAudioRate,
                              boolean hdmiAudioMuted, String hdmiMode, String hdmiEdid,
                              String hdmiEdidMode, int displayWidth, int displayHeight) {
            this.running = running;
            this.pin = pin;
            this.lanIP = lanIP;
            this.joinUrl = joinUrl;
            this.roomName = roomName;
            this.osLabel = osLabel;
            this.clientCount = clientCount;
            this.hdmiAvailable = hdmiAvailable;
            this.hdmiLocked = hdmiLocked;
            this.hdmiWidth = hdmiWidth;
            this.hdmiHeight = hdmiHeight;
            this.hdmiFps = hdmiFps;
            this.hdmiAudioPresent = hdmiAudioPresent;
            this.hdmiAudioRate = hdmiAudioRate;
            this.hdmiAudioMuted = hdmiAudioMuted;
            this.hdmiMode = hdmiMode;
            this.hdmiEdid = hdmiEdid;
            this.hdmiEdidMode = hdmiEdidMode;
            this.displayWidth = displayWidth;
            this.displayHeight = displayHeight;
        }

        public static StatusSnapshot offline() {
            return new StatusSnapshot(false, "----", "Offline", "", "", "Android 15", 0,
                    false, false, 0, 0, 0.0, false, 0, false, "auto", "1080p60-audio", "auto", 0, 0);
        }
    }

    public static StatusSnapshot fetchStatus() {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(BASE + "/api/status").openConnection();
            conn.setConnectTimeout(1500);
            conn.setReadTimeout(1500);
            if (conn.getResponseCode() != 200) {
                return StatusSnapshot.offline();
            }
            String body = readAll(conn);
            JSONObject obj = new JSONObject(body);
            JSONObject cfg = obj.optJSONObject("config");
            JSONObject hdmi = obj.optJSONObject("hdmi");
            JSONArray clients = obj.optJSONArray("clients");
            return new StatusSnapshot(
                    true,
                    obj.optString("pin", "----"),
                    obj.optString("lanIP", "127.0.0.1"),
                    obj.optString("joinUrl", ""),
                    cfg != null ? cfg.optString("roomName", "OpenPod TV") : "OpenPod TV",
                    obj.optString("os", "Android 15 (SP8096)"),
                    clients != null ? clients.length() : 0,
                    hdmi != null && hdmi.optBoolean("available", false),
                    hdmi != null && hdmi.optBoolean("locked", false),
                    hdmi != null ? hdmi.optInt("width", 0) : 0,
                    hdmi != null ? hdmi.optInt("height", 0) : 0,
                    hdmi != null ? hdmi.optDouble("fps", 0.0) : 0.0,
                    hdmi != null && hdmi.optBoolean("audioPresent", false),
                    hdmi != null ? hdmi.optInt("audioRate", 0) : 0,
                    hdmi != null && hdmi.optBoolean("audioMuted", false),
                    hdmi != null ? hdmi.optString("mode", "auto") : "auto",
                    hdmi != null ? hdmi.optString("edid", "1080p60-audio") : "1080p60-audio",
                    hdmi != null ? hdmi.optString("edidMode", "auto") : "auto",
                    hdmi != null ? hdmi.optInt("displayWidth", 0) : 0,
                    hdmi != null ? hdmi.optInt("displayHeight", 0) : 0
            );
        } catch (Exception ignored) {
            return StatusSnapshot.offline();
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    public static String postJson(String path, JSONObject payload) {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(BASE + path).openConnection();
            conn.setRequestMethod("POST");
            conn.setConnectTimeout(2000);
            conn.setReadTimeout(2000);
            if (payload != null) {
                conn.setDoOutput(true);
                conn.setRequestProperty("Content-Type", "application/json");
                byte[] bytes = payload.toString().getBytes(StandardCharsets.UTF_8);
                try (OutputStream os = conn.getOutputStream()) {
                    os.write(bytes);
                }
            }
            if (conn.getResponseCode() >= 200 && conn.getResponseCode() < 300) {
                return readAll(conn);
            }
        } catch (Exception ignored) {
        } finally {
            if (conn != null) conn.disconnect();
        }
        return null;
    }

    public static String setHdmiMode(String mode) {
        try {
            JSONObject obj = new JSONObject();
            obj.put("mode", mode);
            return postJson("/api/hdmi/mode", obj);
        } catch (Exception ignored) {
            return null;
        }
    }

    public static String setHdmiAudioMuted(boolean muted) {
        try {
            JSONObject obj = new JSONObject();
            obj.put("muted", muted);
            return postJson("/api/hdmi/audio", obj);
        } catch (Exception ignored) {
            return null;
        }
    }

    public static String setHdmiEdid(String profile) {
        try {
            JSONObject obj = new JSONObject();
            obj.put("profile", profile);
            return postJson("/api/hdmi/edid", obj);
        } catch (Exception ignored) {
            return null;
        }
    }

    public static String reinitHdmi() {
        return postJson("/api/hdmi/init", null);
    }

    public static String reportDisplayInfo(int width, int height, String name) {
        try {
            JSONObject obj = new JSONObject();
            obj.put("width", width);
            obj.put("height", height);
            obj.put("name", name != null ? name : "");
            return postJson("/api/display/info", obj);
        } catch (Exception ignored) {
            return null;
        }
    }

    private static String readAll(HttpURLConnection conn) throws Exception {
        StringBuilder sb = new StringBuilder();
        try (BufferedReader br = new BufferedReader(new InputStreamReader(conn.getInputStream(), StandardCharsets.UTF_8))) {
            String line;
            while ((line = br.readLine()) != null) {
                sb.append(line);
            }
        }
        return sb.toString();
    }
}
