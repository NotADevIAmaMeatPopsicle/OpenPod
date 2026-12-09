package io.openpod.tv;

import android.content.Context;
import android.content.Intent;
import android.graphics.Color;
import android.net.Uri;
import android.provider.Settings;
import android.text.InputType;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Switch;
import android.widget.TextView;

import org.json.JSONObject;

public class SettingsOverlay {
    private final Context ctx;
    private final FrameLayout rootContainer;
    private final LinearLayout drawer;
    private final Runnable onClosed;

    private TextView diagText;
    private Button btnOverlayPerm;
    private Button btnFirstFocus;
    private Switch swKeepBg;
    private Switch swShowInd;
    private Switch swBoot;
    private EditText etRoom;
    private EditText etSignageUrl;
    private EditText etSignageIdle;
    private EditText etCalendarUrl;
    private EditText etMqttBroker;
    private EditText etMqttUser;
    private EditText etMqttPass;
    private TextView saveFeedback;

    public SettingsOverlay(Context ctx, Runnable onClosed) {
        this.ctx = ctx;
        this.onClosed = onClosed;

        rootContainer = new FrameLayout(ctx);
        rootContainer.setBackgroundColor(0x99050810);
        rootContainer.setVisibility(View.GONE);
        rootContainer.setClickable(true);
        rootContainer.setOnClickListener(v -> close());

        ScrollView scroller = new ScrollView(ctx);
        scroller.setBackgroundResource(R.drawable.bg_drawer_panel);
        scroller.setPadding(dp(22), dp(20), dp(22), dp(24));
        scroller.setClickable(true);
        FrameLayout.LayoutParams slp = new FrameLayout.LayoutParams(dp(440), FrameLayout.LayoutParams.MATCH_PARENT);
        slp.gravity = Gravity.END;
        slp.topMargin = dp(14);
        slp.bottomMargin = dp(14);
        slp.rightMargin = dp(14);
        rootContainer.addView(scroller, slp);

        drawer = new LinearLayout(ctx);
        drawer.setOrientation(LinearLayout.VERTICAL);
        scroller.addView(drawer);

        buildUi();
    }

    public View getView() {
        return rootContainer;
    }

    public boolean isOpen() {
        return rootContainer.getVisibility() == View.VISIBLE;
    }

    public void open() {
        syncFromState();
        rootContainer.setVisibility(View.VISIBLE);
        if (btnFirstFocus != null) {
            btnFirstFocus.post(btnFirstFocus::requestFocus);
        }
    }

    public void close() {
        if (rootContainer.getVisibility() != View.GONE) {
            rootContainer.setVisibility(View.GONE);
            if (onClosed != null) onClosed.run();
        }
    }

    private void buildUi() {
        LinearLayout header = new LinearLayout(ctx);
        header.setOrientation(LinearLayout.HORIZONTAL);
        header.setGravity(Gravity.CENTER_VERTICAL);
        TextView title = new TextView(ctx);
        title.setText("OpenPod Settings");
        title.setTextColor(Color.WHITE);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 20);
        title.setLayoutParams(new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        header.addView(title);

        btnFirstFocus = makeBtn("Close");
        btnFirstFocus.setOnClickListener(v -> close());
        header.addView(btnFirstFocus);
        drawer.addView(header);

        drawer.addView(sectionTitle("Live Room Status"));
        diagText = new TextView(ctx);
        diagText.setTextColor(0xFFCBD5E1);
        diagText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        diagText.setPadding(0, dp(4), 0, dp(8));
        drawer.addView(diagText);

        btnOverlayPerm = makeBtn("Grant Background Overlay Permission");
        btnOverlayPerm.setOnClickListener(v -> {
            Intent i = new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
                    Uri.parse("package:" + ctx.getPackageName()));
            i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            ctx.startActivity(i);
        });
        drawer.addView(btnOverlayPerm, rowMargin());

        drawer.addView(sectionTitle("Quick Actions"));
        LinearLayout actRow1 = new LinearLayout(ctx);
        actRow1.setOrientation(LinearLayout.HORIZONTAL);
        Button btnRotate = makeBtn("Rotate PIN");
        btnRotate.setOnClickListener(v -> runApi("/api/pin/rotate", "PIN rotated"));
        Button btnClear = makeBtn("Clear Stage");
        btnClear.setOnClickListener(v -> runApi("/api/clear", "Stage cleared"));
        addWeighted(actRow1, btnRotate, 1f, 0);
        addWeighted(actRow1, btnClear, 1f, 8);
        drawer.addView(actRow1, rowMargin());

        LinearLayout actRow2 = new LinearLayout(ctx);
        actRow2.setOrientation(LinearLayout.HORIZONTAL);
        Button btnRestart = makeBtn("Restart Engine");
        btnRestart.setOnClickListener(v -> {
            ctx.startService(new Intent(ctx, OpenPodService.class).setAction(OpenPodService.ACTION_RESTART_ENGINE));
            setFeedback("Restarting engine...");
        });
        Button btnStopAll = makeBtn("Stop OpenPod");
        btnStopAll.setTextColor(0xFFFCA5A5);
        btnStopAll.setOnClickListener(v -> {
            close();
            ctx.startService(new Intent(ctx, OpenPodService.class).setAction(OpenPodService.ACTION_STOP));
        });
        addWeighted(actRow2, btnRestart, 1f, 0);
        addWeighted(actRow2, btnStopAll, 1f, 8);
        drawer.addView(actRow2, rowMargin());

        drawer.addView(sectionTitle("Background & Startup"));
        swKeepBg = makeSwitch("Keep running in background");
        swKeepBg.setOnCheckedChangeListener((b, checked) -> Prefs.setKeepRunningInBackground(ctx, checked));
        drawer.addView(swKeepBg);

        swShowInd = makeSwitch("Show background indicator");
        swShowInd.setOnCheckedChangeListener((b, checked) -> {
            Prefs.setShowBackgroundIndicator(ctx, checked);
            ctx.startService(new Intent(ctx, OpenPodService.class).setAction(OpenPodService.ACTION_REFRESH_INDICATOR));
        });
        drawer.addView(swShowInd);

        swBoot = makeSwitch("Launch on boot");
        swBoot.setOnCheckedChangeListener((b, checked) -> Prefs.setLaunchOnBoot(ctx, checked));
        drawer.addView(swBoot);

        drawer.addView(sectionTitle("Room & Integrations"));
        etRoom = addField("Room Name", "OpenPod TV", InputType.TYPE_CLASS_TEXT);
        etSignageUrl = addField("Digital Signage URL (optional)", "https://...", InputType.TYPE_TEXT_VARIATION_URI);
        etSignageIdle = addField("Signage Idle Delay (seconds, 0 = off)", "0", InputType.TYPE_CLASS_NUMBER);
        etCalendarUrl = addField("ICS Calendar URL (optional)", "https://...", InputType.TYPE_TEXT_VARIATION_URI);
        etMqttBroker = addField("MQTT Broker (host:1883, optional)", "", InputType.TYPE_CLASS_TEXT);
        etMqttUser = addField("MQTT Username (optional)", "", InputType.TYPE_CLASS_TEXT);
        etMqttPass = addField("MQTT Password (optional)", "", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);

        Button btnSave = makeBtn("Save & Apply Config");
        btnSave.setOnClickListener(v -> saveAndApply());
        drawer.addView(btnSave, rowMargin());

        saveFeedback = new TextView(ctx);
        saveFeedback.setTextColor(0xFF7DD3FC);
        saveFeedback.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        saveFeedback.setPadding(0, dp(6), 0, dp(10));
        drawer.addView(saveFeedback);
    }

    private void syncFromState() {
        EngineApi.StatusSnapshot snap = OpenPodService.getLatestSnapshot();
        long up = OpenPodService.getUptimeSeconds();
        boolean canOverlay = Settings.canDrawOverlays(ctx);
        String hdmiStr = snap.hdmiAvailable ? "Available" : "Offline (Phase 2 camera kernel)";
        diagText.setText(
                "Engine: " + (snap.running ? "Running (" + up + "s uptime)" : "Starting...") + "\n"
                        + "LAN IP: " + snap.lanIP + "   •   PIN: " + snap.pin + "\n"
                        + "Join URL: " + (snap.joinUrl.isEmpty() ? "N/A" : snap.joinUrl) + "\n"
                        + "Presenters: " + snap.clientCount + "   •   HDMI-IN: " + hdmiStr + "\n"
                        + "Overlay Badge Permission: " + (canOverlay ? "Granted" : "Not Granted")
        );
        btnOverlayPerm.setVisibility(canOverlay ? View.GONE : View.VISIBLE);

        swKeepBg.setChecked(Prefs.isKeepRunningInBackground(ctx));
        swShowInd.setChecked(Prefs.isShowBackgroundIndicator(ctx));
        swBoot.setChecked(Prefs.isLaunchOnBoot(ctx));

        etRoom.setText(snap.running && !snap.roomName.isEmpty() ? snap.roomName : Prefs.getRoomName(ctx));
        etSignageUrl.setText(Prefs.getSignageUrl(ctx));
        etSignageIdle.setText(String.valueOf(Prefs.getSignageIdleSec(ctx)));
        etCalendarUrl.setText(Prefs.getCalendarUrl(ctx));
        etMqttBroker.setText(Prefs.getMqttBroker(ctx));
        etMqttUser.setText(Prefs.getMqttUser(ctx));
        etMqttPass.setText(Prefs.getMqttPass(ctx));
        setFeedback("");
    }

    private void runApi(String path, String okMsg) {
        new Thread(() -> {
            String res = EngineApi.postJson(path, null);
            rootContainer.post(() -> {
                setFeedback(res != null ? okMsg : "Engine unreachable");
                syncFromState();
            });
        }).start();
    }

    private void saveAndApply() {
        String room = etRoom.getText().toString().trim();
        if (room.isEmpty()) room = "OpenPod TV";
        String signage = etSignageUrl.getText().toString().trim();
        int idleSec = 0;
        try { idleSec = Integer.parseInt(etSignageIdle.getText().toString().trim()); } catch (Exception ignored) {}
        String cal = etCalendarUrl.getText().toString().trim();
        String mqtt = etMqttBroker.getText().toString().trim();
        String mUser = etMqttUser.getText().toString().trim();
        String mPass = etMqttPass.getText().toString();

        Prefs.setRoomName(ctx, room);
        Prefs.setSignageUrl(ctx, signage);
        Prefs.setSignageIdleSec(ctx, idleSec);
        Prefs.setCalendarUrl(ctx, cal);
        Prefs.setMqttBroker(ctx, mqtt);
        Prefs.setMqttUser(ctx, mUser);
        Prefs.setMqttPass(ctx, mPass);

        String finalRoom = room;
        int finalIdle = idleSec;
        new Thread(() -> {
            try {
                JSONObject obj = new JSONObject();
                obj.put("roomName", finalRoom);
                obj.put("signageUrl", signage);
                obj.put("signageIdleSec", finalIdle);
                obj.put("calendarUrl", cal);
                obj.put("mqttBroker", mqtt);
                obj.put("mqttUser", mUser);
                obj.put("mqttPass", mPass);
                String res = EngineApi.postJson("/api/config", obj);
                rootContainer.post(() -> setFeedback(res != null ? "Saved & applied live!" : "Saved locally; engine starting"));
            } catch (Exception e) {
                rootContainer.post(() -> setFeedback("Save error: " + e.getMessage()));
            }
        }).start();
    }

    private void setFeedback(String s) {
        if (saveFeedback != null) saveFeedback.setText(s);
    }

    private TextView sectionTitle(String txt) {
        TextView tv = new TextView(ctx);
        tv.setText(txt.toUpperCase());
        tv.setTextColor(0xFF38BDF8);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        tv.setPadding(0, dp(14), 0, dp(4));
        return tv;
    }

    private Button makeBtn(String label) {
        Button b = new Button(ctx);
        b.setText(label);
        b.setAllCaps(false);
        b.setTextColor(Color.WHITE);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        b.setBackgroundResource(R.drawable.bg_focus_btn);
        b.setFocusable(true);
        b.setPadding(dp(12), dp(8), dp(12), dp(8));
        b.setMinHeight(0);
        b.setMinimumHeight(0);
        return b;
    }

    private Switch makeSwitch(String label) {
        Switch sw = new Switch(ctx);
        sw.setText(label);
        sw.setTextColor(0xFFF1F5F9);
        sw.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        sw.setPadding(dp(8), dp(8), dp(8), dp(8));
        sw.setBackgroundResource(R.drawable.bg_focus_btn);
        sw.setFocusable(true);
        LinearLayout.LayoutParams lp = rowMargin();
        sw.setLayoutParams(lp);
        return sw;
    }

    private EditText addField(String label, String hint, int inputType) {
        TextView tv = new TextView(ctx);
        tv.setText(label);
        tv.setTextColor(0xFF94A3B8);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        tv.setPadding(0, dp(6), 0, dp(2));
        drawer.addView(tv);

        EditText et = new EditText(ctx);
        et.setHint(hint);
        et.setHintTextColor(0xFF64748B);
        et.setTextColor(Color.WHITE);
        et.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        et.setInputType(inputType);
        et.setSingleLine(true);
        et.setBackgroundResource(R.drawable.bg_focus_btn);
        et.setPadding(dp(10), dp(8), dp(10), dp(8));
        drawer.addView(et, rowMargin());
        return et;
    }

    private LinearLayout.LayoutParams rowMargin() {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.topMargin = dp(6);
        return lp;
    }

    private void addWeighted(LinearLayout parent, View child, float weight, int startMarginDp) {
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, weight);
        if (startMarginDp > 0) lp.setMarginStart(dp(startMarginDp));
        parent.addView(child, lp);
    }

    private int dp(int v) {
        return Math.round(TypedValue.applyDimension(
                TypedValue.COMPLEX_UNIT_DIP, v, ctx.getResources().getDisplayMetrics()));
    }
}
