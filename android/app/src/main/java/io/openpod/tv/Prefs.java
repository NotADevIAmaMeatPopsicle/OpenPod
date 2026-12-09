package io.openpod.tv;

import android.content.Context;
import android.content.SharedPreferences;

public final class Prefs {
    private static final String NAME = "openpod_prefs";
    private static final String KEY_ROOM_NAME = "room_name";
    private static final String KEY_SIGNAGE_URL = "signage_url";
    private static final String KEY_SIGNAGE_IDLE = "signage_idle_sec";
    private static final String KEY_CALENDAR_URL = "calendar_url";
    private static final String KEY_MQTT_BROKER = "mqtt_broker";
    private static final String KEY_MQTT_USER = "mqtt_user";
    private static final String KEY_MQTT_PASS = "mqtt_pass";
    private static final String KEY_KEEP_BG = "keep_running_in_background";
    private static final String KEY_SHOW_IND = "show_background_indicator";
    private static final String KEY_BOOT = "launch_on_boot";

    private Prefs() {}

    private static SharedPreferences sp(Context ctx) {
        return ctx.getApplicationContext().getSharedPreferences(NAME, Context.MODE_PRIVATE);
    }

    public static String getRoomName(Context ctx) {
        return sp(ctx).getString(KEY_ROOM_NAME, "OpenPod TV");
    }

    public static void setRoomName(Context ctx, String val) {
        sp(ctx).edit().putString(KEY_ROOM_NAME, val == null ? "OpenPod TV" : val.trim()).apply();
    }

    public static String getSignageUrl(Context ctx) {
        return sp(ctx).getString(KEY_SIGNAGE_URL, "");
    }

    public static void setSignageUrl(Context ctx, String val) {
        sp(ctx).edit().putString(KEY_SIGNAGE_URL, val == null ? "" : val.trim()).apply();
    }

    public static int getSignageIdleSec(Context ctx) {
        return sp(ctx).getInt(KEY_SIGNAGE_IDLE, 0);
    }

    public static void setSignageIdleSec(Context ctx, int val) {
        sp(ctx).edit().putInt(KEY_SIGNAGE_IDLE, Math.max(0, val)).apply();
    }

    public static String getCalendarUrl(Context ctx) {
        return sp(ctx).getString(KEY_CALENDAR_URL, "");
    }

    public static void setCalendarUrl(Context ctx, String val) {
        sp(ctx).edit().putString(KEY_CALENDAR_URL, val == null ? "" : val.trim()).apply();
    }

    public static String getMqttBroker(Context ctx) {
        return sp(ctx).getString(KEY_MQTT_BROKER, "");
    }

    public static void setMqttBroker(Context ctx, String val) {
        sp(ctx).edit().putString(KEY_MQTT_BROKER, val == null ? "" : val.trim()).apply();
    }

    public static String getMqttUser(Context ctx) {
        return sp(ctx).getString(KEY_MQTT_USER, "");
    }

    public static void setMqttUser(Context ctx, String val) {
        sp(ctx).edit().putString(KEY_MQTT_USER, val == null ? "" : val.trim()).apply();
    }

    public static String getMqttPass(Context ctx) {
        return sp(ctx).getString(KEY_MQTT_PASS, "");
    }

    public static void setMqttPass(Context ctx, String val) {
        sp(ctx).edit().putString(KEY_MQTT_PASS, val == null ? "" : val).apply();
    }

    public static boolean isKeepRunningInBackground(Context ctx) {
        return sp(ctx).getBoolean(KEY_KEEP_BG, true);
    }

    public static void setKeepRunningInBackground(Context ctx, boolean v) {
        sp(ctx).edit().putBoolean(KEY_KEEP_BG, v).apply();
    }

    public static boolean isShowBackgroundIndicator(Context ctx) {
        return sp(ctx).getBoolean(KEY_SHOW_IND, true);
    }

    public static void setShowBackgroundIndicator(Context ctx, boolean v) {
        sp(ctx).edit().putBoolean(KEY_SHOW_IND, v).apply();
    }

    public static boolean isLaunchOnBoot(Context ctx) {
        return sp(ctx).getBoolean(KEY_BOOT, false);
    }

    public static void setLaunchOnBoot(Context ctx, boolean v) {
        sp(ctx).edit().putBoolean(KEY_BOOT, v).apply();
    }
}
