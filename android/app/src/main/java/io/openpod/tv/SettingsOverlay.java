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
    private LinearLayout hdmiSection;
    private Button btnHdmiAuto;
    private Button btnHdmiPin;
    private Button btnHdmiHide;
    private Button btnHdmiMute;
    private Button btnEdidAuto;
    private Button btnEdid1080;
    private Button btnEdid720;
    private Button btnEdidXga;
    private Button btnEdidVga;
    private LinearLayout dualSection;
    private Button btnDualMirror;
    private Button btnDualWelcome;
    private Button btnDualHdmi2;
    private Button btnDualSwap;
    private boolean latestHdmiMuted = false;
    private boolean latestDualSwap = false;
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
        new Thread(() -> {
            EngineApi.StatusSnapshot fresh = EngineApi.fetchStatus();
            rootContainer.post(() -> {
                if (isOpen()) applySnapshot(fresh);
            });
        }, "openpod-settings-refresh").start();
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

        hdmiSection = new LinearLayout(ctx);
        hdmiSection.setOrientation(LinearLayout.VERTICAL);
        hdmiSection.setVisibility(View.GONE);
        hdmiSection.addView(sectionTitle("HDMI-IN Control"));

        LinearLayout hdmiModeRow = new LinearLayout(ctx);
        hdmiModeRow.setOrientation(LinearLayout.HORIZONTAL);
        btnHdmiAuto = makeBtn("HDMI: Auto");
        btnHdmiAuto.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setHdmiMode("auto"), "HDMI-IN mode set to Auto"));
        btnHdmiPin = makeBtn("HDMI: Pin");
        btnHdmiPin.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setHdmiMode("pinned"), "HDMI-IN pinned on stage"));
        btnHdmiHide = makeBtn("HDMI: Hide");
        btnHdmiHide.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setHdmiMode("hidden"), "HDMI-IN hidden"));
        addWeighted(hdmiModeRow, btnHdmiAuto, 1f, 0);
        addWeighted(hdmiModeRow, btnHdmiPin, 1f, 6);
        addWeighted(hdmiModeRow, btnHdmiHide, 1f, 6);
        hdmiSection.addView(hdmiModeRow, rowMargin());

        LinearLayout hdmiActRow = new LinearLayout(ctx);
        hdmiActRow.setOrientation(LinearLayout.HORIZONTAL);
        btnHdmiMute = makeBtn("Mute Audio");
        btnHdmiMute.setOnClickListener(v -> {
            boolean targetMute = !latestHdmiMuted;
            runHdmiAction(() -> EngineApi.setHdmiAudioMuted(targetMute),
                    targetMute ? "HDMI-IN audio muted" : "HDMI-IN audio unmuted");
        });
        Button btnHdmiReinit = makeBtn("Re-init HDMI-IN");
        btnHdmiReinit.setOnClickListener(v -> runHdmiAction(EngineApi::reinitHdmi, "Re-initializing TC358840 bridge"));
        addWeighted(hdmiActRow, btnHdmiMute, 1f, 0);
        addWeighted(hdmiActRow, btnHdmiReinit, 1f, 8);
        hdmiSection.addView(hdmiActRow, rowMargin());

        LinearLayout hdmiEdidRow1 = new LinearLayout(ctx);
        hdmiEdidRow1.setOrientation(LinearLayout.HORIZONTAL);
        btnEdidAuto = makeBtn("EDID: Auto");
        btnEdidAuto.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setHdmiEdid("auto"), "HDMI-IN set to Auto (Match TV)"));
        btnEdid1080 = makeBtn("1080p60");
        btnEdid1080.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setHdmiEdid("1080p60-audio"), "EDID set to 1080p60 Audio"));
        btnEdid720 = makeBtn("720p60");
        btnEdid720.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setHdmiEdid("720p60-audio"), "EDID set to 720p60 Audio"));
        addWeighted(hdmiEdidRow1, btnEdidAuto, 1f, 0);
        addWeighted(hdmiEdidRow1, btnEdid1080, 1f, 6);
        addWeighted(hdmiEdidRow1, btnEdid720, 1f, 6);
        hdmiSection.addView(hdmiEdidRow1, rowMargin());

        LinearLayout hdmiEdidRow2 = new LinearLayout(ctx);
        hdmiEdidRow2.setOrientation(LinearLayout.HORIZONTAL);
        btnEdidXga = makeBtn("1024x768");
        btnEdidXga.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setHdmiEdid("xga-1024x768"), "EDID set to 1024x768"));
        btnEdidVga = makeBtn("640x480");
        btnEdidVga.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setHdmiEdid("vga-640x480"), "EDID set to 640x480"));
        addWeighted(hdmiEdidRow2, btnEdidXga, 1f, 0);
        addWeighted(hdmiEdidRow2, btnEdidVga, 1f, 8);
        hdmiSection.addView(hdmiEdidRow2, rowMargin());

        drawer.addView(hdmiSection);

        dualSection = new LinearLayout(ctx);
        dualSection.setOrientation(LinearLayout.VERTICAL);
        dualSection.setVisibility(View.GONE);
        dualSection.addView(sectionTitle("Dual Display (HDMI 1 + HDMI 2)"));

        LinearLayout dualModeRow = new LinearLayout(ctx);
        dualModeRow.setOrientation(LinearLayout.HORIZONTAL);
        btnDualMirror = makeBtn("Mirror");
        btnDualMirror.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setDualDisplay("mirror", null), "Dual Display: Mirror"));
        btnDualWelcome = makeBtn("Welcome + Stage");
        btnDualWelcome.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setDualDisplay("welcome", null), "Dual Display: Welcome + Stage"));
        btnDualHdmi2 = makeBtn("HDMI-IN TV 2");
        btnDualHdmi2.setOnClickListener(v -> runHdmiAction(() -> EngineApi.setDualDisplay("hdmi2", null), "Dual Display: Dedicated HDMI-IN TV 2"));
        addWeighted(dualModeRow, btnDualMirror, 1f, 0);
        addWeighted(dualModeRow, btnDualWelcome, 1f, 6);
        addWeighted(dualModeRow, btnDualHdmi2, 1f, 6);
        dualSection.addView(dualModeRow, rowMargin());

        btnDualSwap = makeBtn("Swap TV 1 / TV 2");
        btnDualSwap.setOnClickListener(v -> {
            boolean nextSwap = !latestDualSwap;
            runHdmiAction(() -> EngineApi.setDualDisplay(null, nextSwap),
                    nextSwap ? "Swapped TV 1 and TV 2 roles" : "Restored default TV 1 / TV 2 roles");
        });
        dualSection.addView(btnDualSwap, rowMargin());
        drawer.addView(dualSection);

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
        applySnapshot(OpenPodService.getLatestSnapshot());
    }

    private void applySnapshot(EngineApi.StatusSnapshot snap) {
        long up = OpenPodService.getUptimeSeconds();
        boolean canOverlay = Settings.canDrawOverlays(ctx);
        String hdmiStr;
        String tvStr = (snap.displayWidth > 0 && snap.displayHeight > 0)
                ? "TV: " + snap.displayWidth + "x" + snap.displayHeight + "   •   "
                : "";
        if (!snap.hdmiAvailable) {
            hdmiStr = "Offline";
        } else if (snap.hdmiLocked) {
            String fpsTxt = snap.hdmiFps > 0 ? String.format(java.util.Locale.US, " @ %.1f fps", snap.hdmiFps) : "";
            String audTxt = snap.hdmiAudioPresent
                    ? (snap.hdmiAudioMuted ? "Audio Muted" : snap.hdmiAudioRate + " Hz")
                    : "Video Only";
            hdmiStr = snap.hdmiWidth + "x" + snap.hdmiHeight + fpsTxt + " (" + audTxt + ", " + snap.hdmiMode + ", EDID: " + snap.hdmiEdidMode + " -> " + snap.hdmiEdid + ")";
        } else {
            hdmiStr = "Ready (No signal, " + snap.hdmiMode + ", EDID: " + snap.hdmiEdidMode + " -> " + snap.hdmiEdid + ")";
        }
        String dualLine = snap.dualDisplayAvailable
                ? "\nDual Display: " + snap.displayCount + " outputs (" + snap.dualDisplayMode + (snap.dualDisplaySwap ? ", swapped" : "") + ")"
                : "";
        diagText.setText(
                "Engine: " + (snap.running ? "Running (" + up + "s uptime)" : "Starting...") + "\n"
                        + "LAN IP: " + snap.lanIP + "   •   PIN: " + snap.pin + "\n"
                        + "Join URL: " + (snap.joinUrl.isEmpty() ? "N/A" : snap.joinUrl) + "\n"
                        + tvStr + "Presenters: " + snap.clientCount + "\n"
                        + "HDMI-IN: " + hdmiStr
                        + dualLine + "\n"
                        + "Overlay Badge Permission: " + (canOverlay ? "Granted" : "Not Granted")
        );
        btnOverlayPerm.setVisibility(canOverlay ? View.GONE : View.VISIBLE);

        latestHdmiMuted = snap.hdmiAudioMuted;
        latestDualSwap = snap.dualDisplaySwap;
        if (hdmiSection != null) {
            hdmiSection.setVisibility(snap.hdmiAvailable ? View.VISIBLE : View.GONE);
            if (snap.hdmiAvailable) {
                btnHdmiAuto.setTextColor("auto".equals(snap.hdmiMode) ? 0xFF38BDF8 : Color.WHITE);
                btnHdmiPin.setTextColor(("pinned".equals(snap.hdmiMode) || "persistent".equals(snap.hdmiMode)) ? 0xFF38BDF8 : Color.WHITE);
                btnHdmiHide.setTextColor("hidden".equals(snap.hdmiMode) ? 0xFF38BDF8 : Color.WHITE);
                btnHdmiMute.setText(snap.hdmiAudioMuted ? "Unmute Audio" : "Mute Audio");
                String em = snap.hdmiEdidMode != null ? snap.hdmiEdidMode : snap.hdmiEdid;
                btnEdidAuto.setTextColor("auto".equals(em) ? 0xFF38BDF8 : Color.WHITE);
                btnEdid1080.setTextColor("1080p60-audio".equals(em) ? 0xFF38BDF8 : Color.WHITE);
                btnEdid720.setTextColor("720p60-audio".equals(em) ? 0xFF38BDF8 : Color.WHITE);
                btnEdidXga.setTextColor("xga-1024x768".equals(em) ? 0xFF38BDF8 : Color.WHITE);
                btnEdidVga.setTextColor("vga-640x480".equals(em) ? 0xFF38BDF8 : Color.WHITE);
            }
        }
        if (dualSection != null) {
            dualSection.setVisibility(snap.dualDisplayAvailable ? View.VISIBLE : View.GONE);
            if (snap.dualDisplayAvailable) {
                btnDualMirror.setTextColor("mirror".equals(snap.dualDisplayMode) ? 0xFF38BDF8 : Color.WHITE);
                btnDualWelcome.setTextColor("welcome".equals(snap.dualDisplayMode) ? 0xFF38BDF8 : Color.WHITE);
                btnDualHdmi2.setTextColor("hdmi2".equals(snap.dualDisplayMode) ? 0xFF38BDF8 : Color.WHITE);
                btnDualSwap.setTextColor(snap.dualDisplaySwap ? 0xFF38BDF8 : Color.WHITE);
                btnDualSwap.setText(snap.dualDisplaySwap ? "Swap TV 1 / TV 2 (Active)" : "Swap TV 1 / TV 2");
            }
        }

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

    private void runHdmiAction(java.util.function.Supplier<String> action, String okMsg) {
        new Thread(() -> {
            String res = action.get();
            EngineApi.StatusSnapshot fresh = EngineApi.fetchStatus();
            rootContainer.post(() -> {
                applySnapshot(fresh);
                setFeedback(res != null ? okMsg : "HDMI-IN action failed");
            });
        }, "openpod-hdmi-act").start();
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
