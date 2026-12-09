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

        public StatusSnapshot(boolean running, String pin, String lanIP, String joinUrl,
                              String roomName, String osLabel, int clientCount, boolean hdmiAvailable) {
            this.running = running;
            this.pin = pin;
            this.lanIP = lanIP;
            this.joinUrl = joinUrl;
            this.roomName = roomName;
            this.osLabel = osLabel;
            this.clientCount = clientCount;
            this.hdmiAvailable = hdmiAvailable;
        }

        public static StatusSnapshot offline() {
            return new StatusSnapshot(false, "----", "Offline", "", "", "Android 15", 0, false);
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
                    hdmi != null && hdmi.optBoolean("available", false)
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
