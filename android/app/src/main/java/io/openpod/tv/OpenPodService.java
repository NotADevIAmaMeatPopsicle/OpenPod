package io.openpod.tv;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.graphics.Color;
import android.graphics.PixelFormat;
import android.graphics.drawable.GradientDrawable;
import android.hardware.display.DisplayManager;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.provider.Settings;
import android.util.Log;
import android.util.TypedValue;
import android.view.Display;
import android.view.Gravity;
import android.view.View;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

import java.io.BufferedReader;
import java.io.File;
import java.io.InputStreamReader;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.atomic.AtomicBoolean;

public class OpenPodService extends Service {
    private static final String TAG = "OpenPodService";
    private static final int NOTIF_ID = 1001;

    public static final String ACTION_START = "io.openpod.tv.ACTION_START";
    public static final String ACTION_STOP = "io.openpod.tv.ACTION_STOP";
    public static final String ACTION_APP_FOREGROUND = "io.openpod.tv.ACTION_APP_FOREGROUND";
    public static final String ACTION_APP_BACKGROUND = "io.openpod.tv.ACTION_APP_BACKGROUND";
    public static final String ACTION_REFRESH_INDICATOR = "io.openpod.tv.ACTION_REFRESH_INDICATOR";
    public static final String ACTION_RESTART_ENGINE = "io.openpod.tv.ACTION_RESTART_ENGINE";

    public static final String ACTION_SERVICE_STOPPED = "io.openpod.tv.SERVICE_STOPPED";

    private static volatile EngineApi.StatusSnapshot latestSnapshot = EngineApi.StatusSnapshot.offline();
    private static volatile long startTimeMs = 0L;

    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private final AtomicBoolean shouldRun = new AtomicBoolean(false);
    private volatile boolean appInForeground = false;

    private Process engineProcess;
    private Thread supervisorThread;
    private ConnectivityManager.NetworkCallback netCallback;
    private DisplayManager.DisplayListener displayListener;
    private volatile int lastReportedDispW = 0;
    private volatile int lastReportedDispH = 0;
    private volatile int lastReportedDispCount = 0;

    private WindowManager windowManager;
    private View overlayRoot;
    private TextView pillLabel;
    private LinearLayout popupMenu;
    private final Runnable collapseMenuRunnable = () -> {
        if (popupMenu != null) popupMenu.setVisibility(View.GONE);
    };

    public static EngineApi.StatusSnapshot getLatestSnapshot() {
        return latestSnapshot;
    }

    public static long getUptimeSeconds() {
        if (startTimeMs <= 0L || !latestSnapshot.running) return 0L;
        return Math.max(0L, (System.currentTimeMillis() - startTimeMs) / 1000L);
    }

    @Override
    public void onCreate() {
        super.onCreate();
        windowManager = getSystemService(WindowManager.class);
        registerNetworkWatcher();
        registerDisplayWatcher();
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent != null ? intent.getAction() : ACTION_START;
        if (ACTION_STOP.equals(action)) {
            stopEverythingAndFinish();
            return START_NOT_STICKY;
        }
        if (ACTION_APP_FOREGROUND.equals(action)) {
            appInForeground = true;
            ensureStarted();
            mainHandler.post(this::updateBackgroundOverlay);
            return START_STICKY;
        }
        if (ACTION_APP_BACKGROUND.equals(action)) {
            appInForeground = false;
            if (!Prefs.isKeepRunningInBackground(this)) {
                stopEverythingAndFinish();
                return START_NOT_STICKY;
            }
            mainHandler.post(this::updateBackgroundOverlay);
            return START_STICKY;
        }
        if (ACTION_REFRESH_INDICATOR.equals(action)) {
            mainHandler.post(this::updateBackgroundOverlay);
            return START_STICKY;
        }
        if (ACTION_RESTART_ENGINE.equals(action)) {
            ensureStarted();
            restartEngineAsync();
            return START_STICKY;
        }

        ensureStarted();
        mainHandler.post(this::updateBackgroundOverlay);
        return START_STICKY;
    }

    private void ensureStarted() {
        startForeground(
                NOTIF_ID,
                buildNotification(latestSnapshot),
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
        );
        if (shouldRun.compareAndSet(false, true)) {
            startTimeMs = System.currentTimeMillis();
            supervisorThread = new Thread(this::superviseLoop, "openpod-supervisor");
            supervisorThread.start();
        }
    }

    private void restartEngineAsync() {
        new Thread(() -> {
            stopEngineProcess();
        }, "openpod-restart").start();
    }

    private void superviseLoop() {
        while (shouldRun.get()) {
            try {
                if (engineProcess == null || !engineProcess.isAlive()) {
                    spawnEngineProcess();
                    Thread.sleep(1200);
                }
                EngineApi.StatusSnapshot snap = EngineApi.fetchStatus();
                latestSnapshot = snap;
                if (snap.running && (snap.displayWidth == 0 || snap.displayHeight == 0)) {
                    reportAttachedDisplaySync();
                }
                updateNotification(snap);
                mainHandler.post(this::refreshOverlayText);
                Thread.sleep(3000);
            } catch (InterruptedException ignored) {
                break;
            } catch (Throwable t) {
                Log.w(TAG, "Supervisor loop error", t);
                try { Thread.sleep(2000); } catch (InterruptedException ignored) { break; }
            }
        }
    }

    private synchronized void spawnEngineProcess() {
        if (!shouldRun.get()) return;
        File exe = new File(getApplicationInfo().nativeLibraryDir, "libopenpod.so");
        if (!exe.exists()) {
            Log.e(TAG, "Bundled engine binary missing at " + exe.getAbsolutePath());
            return;
        }
        File dataDir = new File(getFilesDir(), "openpod-data");
        if (!dataDir.exists()) dataDir.mkdirs();

        List<String> cmd = new ArrayList<>();
        cmd.add(exe.getAbsolutePath());
        cmd.add("-data-dir");
        cmd.add(dataDir.getAbsolutePath());
        cmd.add("-http");
        cmd.add(":8080");
        cmd.add("-https");
        cmd.add(":8443");
        cmd.add("-room");
        cmd.add(Prefs.getRoomName(this));

        String signage = Prefs.getSignageUrl(this);
        if (!signage.isEmpty()) {
            cmd.add("-signage");
            cmd.add(signage);
            cmd.add("-signage-idle");
            cmd.add(String.valueOf(Prefs.getSignageIdleSec(this)));
        }
        String cal = Prefs.getCalendarUrl(this);
        if (!cal.isEmpty()) {
            cmd.add("-calendar");
            cmd.add(cal);
        }
        String mqtt = Prefs.getMqttBroker(this);
        if (!mqtt.isEmpty()) {
            cmd.add("-mqtt");
            cmd.add(mqtt);
        }

        try {
            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.directory(dataDir);
            pb.redirectErrorStream(true);
            engineProcess = pb.start();
            final Process proc = engineProcess;
            new Thread(() -> {
                try (BufferedReader br = new BufferedReader(new InputStreamReader(proc.getInputStream()))) {
                    String line;
                    while ((line = br.readLine()) != null) {
                        Log.i("OpenPodEngine", line);
                    }
                } catch (Exception ignored) {}
            }, "openpod-log-drain").start();
        } catch (Exception e) {
            Log.e(TAG, "Failed to start libopenpod.so", e);
        }
    }

    private synchronized void stopEngineProcess() {
        if (engineProcess != null) {
            try {
                engineProcess.destroy();
                if (engineProcess.isAlive()) {
                    engineProcess.destroyForcibly();
                }
            } catch (Exception ignored) {}
            engineProcess = null;
        }
    }

    private void stopEverythingAndFinish() {
        shouldRun.set(false);
        if (supervisorThread != null) {
            supervisorThread.interrupt();
            supervisorThread = null;
        }
        stopEngineProcess();
        latestSnapshot = EngineApi.StatusSnapshot.offline();
        mainHandler.post(this::removeOverlay);
        sendBroadcast(new Intent(ACTION_SERVICE_STOPPED).setPackage(getPackageName()));
        stopForeground(STOP_FOREGROUND_REMOVE);
        stopSelf();
    }

    private Notification buildNotification(EngineApi.StatusSnapshot snap) {
        Intent resumeIntent = new Intent(this, DisplayActivity.class);
        resumeIntent.setFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        PendingIntent resumePi = PendingIntent.getActivity(
                this, 1, resumeIntent, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );

        Intent stopIntent = new Intent(this, OpenPodService.class);
        stopIntent.setAction(ACTION_STOP);
        PendingIntent stopPi = PendingIntent.getService(
                this, 2, stopIntent, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );

        String title = snap.running
                ? "OpenPod Active \u2022 PIN " + snap.pin
                : "Starting OpenPod...";
        String body = snap.running
                ? snap.lanIP + " \u2022 " + snap.clientCount + " connected"
                : "Preparing local collaboration server";

        return new Notification.Builder(this, OpenPodApp.CHANNEL_SERVICE)
                .setSmallIcon(R.drawable.ic_stat_openpod)
                .setContentTitle(title)
                .setContentText(body)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setContentIntent(resumePi)
                .addAction(new Notification.Action.Builder(null, "Resume", resumePi).build())
                .addAction(new Notification.Action.Builder(null, "Stop OpenPod", stopPi).build())
                .build();
    }

    private void updateNotification(EngineApi.StatusSnapshot snap) {
        NotificationManager nm = getSystemService(NotificationManager.class);
        if (nm != null && shouldRun.get()) {
            nm.notify(NOTIF_ID, buildNotification(snap));
        }
    }

    private void registerNetworkWatcher() {
        ConnectivityManager cm = getSystemService(ConnectivityManager.class);
        if (cm == null) return;
        netCallback = new ConnectivityManager.NetworkCallback() {
            @Override
            public void onAvailable(Network network) {
                triggerNetworkRefresh();
            }

            @Override
            public void onLost(Network network) {
                triggerNetworkRefresh();
            }

            @Override
            public void onLinkPropertiesChanged(Network network, LinkProperties linkProperties) {
                triggerNetworkRefresh();
            }
        };
        try {
            cm.registerDefaultNetworkCallback(netCallback);
        } catch (Exception e) {
            Log.w(TAG, "NetworkCallback registration failed", e);
        }
    }

    private void registerDisplayWatcher() {
        DisplayManager dm = getSystemService(DisplayManager.class);
        if (dm == null) return;
        displayListener = new DisplayManager.DisplayListener() {
            @Override
            public void onDisplayAdded(int displayId) {
                reportAttachedDisplayAsync();
            }

            @Override
            public void onDisplayRemoved(int displayId) {
                reportAttachedDisplayAsync();
            }

            @Override
            public void onDisplayChanged(int displayId) {
                reportAttachedDisplayAsync();
            }
        };
        dm.registerDisplayListener(displayListener, mainHandler);
    }

    private void reportAttachedDisplayAsync() {
        if (!shouldRun.get()) return;
        new Thread(this::reportAttachedDisplaySync, "openpod-disp-report").start();
    }

    private void reportAttachedDisplaySync() {
        DisplayManager dm = getSystemService(DisplayManager.class);
        if (dm == null) return;
        Display[] displays = dm.getDisplays();
        Display primary = dm.getDisplay(Display.DEFAULT_DISPLAY);
        Display secondary = null;
        int activeCount = 0;
        for (Display d : displays) {
            if (d.getState() == Display.STATE_ON) {
                activeCount++;
                if (d.getDisplayId() != Display.DEFAULT_DISPLAY && secondary == null) {
                    secondary = d;
                }
            }
        }
        if (primary == null && displays.length > 0) primary = displays[0];
        if (primary == null) return;
        Display.Mode pMode = primary.getMode();
        if (pMode == null) return;
        int pw = pMode.getPhysicalWidth();
        int ph = pMode.getPhysicalHeight();
        int sw = 0, sh = 0;
        String sName = "";
        if (secondary != null) {
            Display.Mode sMode = secondary.getMode();
            if (sMode != null) {
                sw = sMode.getPhysicalWidth();
                sh = sMode.getPhysicalHeight();
                sName = secondary.getName() != null ? secondary.getName() : "";
            }
        }
        if (pw <= 0 || ph <= 0) return;
        if (activeCount < 1) activeCount = 1;
        if (pw != lastReportedDispW || ph != lastReportedDispH || activeCount != lastReportedDispCount
                || latestSnapshot.displayWidth == 0 || latestSnapshot.displayCount != activeCount) {
            lastReportedDispW = pw;
            lastReportedDispH = ph;
            lastReportedDispCount = activeCount;
            EngineApi.reportDisplayInfo(pw, ph, primary.getName(), activeCount, sw, sh, sName);
        }
    }

    private void triggerNetworkRefresh() {
        if (!shouldRun.get()) return;
        new Thread(() -> {
            EngineApi.postJson("/api/network/refresh", null);
            latestSnapshot = EngineApi.fetchStatus();
            updateNotification(latestSnapshot);
            mainHandler.post(this::refreshOverlayText);
        }, "openpod-net-refresh").start();
    }

    private int dp(int v) {
        return Math.round(TypedValue.applyDimension(
                TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics()));
    }

    private void updateBackgroundOverlay() {
        boolean wantOverlay = shouldRun.get()
                && !appInForeground
                && Prefs.isKeepRunningInBackground(this)
                && Prefs.isShowBackgroundIndicator(this)
                && Settings.canDrawOverlays(this);

        if (!wantOverlay) {
            removeOverlay();
            return;
        }
        if (overlayRoot != null) {
            refreshOverlayText();
            return;
        }
        if (windowManager == null) return;

        LinearLayout container = new LinearLayout(this);
        container.setOrientation(LinearLayout.VERTICAL);
        container.setGravity(Gravity.END);

        LinearLayout pill = new LinearLayout(this);
        pill.setOrientation(LinearLayout.HORIZONTAL);
        pill.setGravity(Gravity.CENTER_VERTICAL);
        pill.setPadding(dp(12), dp(7), dp(12), dp(7));
        GradientDrawable pillBg = new GradientDrawable();
        pillBg.setColor(0xD90F172A);
        pillBg.setCornerRadius(dp(999));
        pillBg.setStroke(dp(1), 0x8038BDF8);
        pill.setBackground(pillBg);

        View dot = new View(this);
        LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(8), dp(8));
        dotLp.setMarginEnd(dp(8));
        dot.setLayoutParams(dotLp);
        GradientDrawable dotBg = new GradientDrawable();
        dotBg.setShape(GradientDrawable.OVAL);
        dotBg.setColor(0xFF10B981);
        dot.setBackground(dotBg);
        pill.addView(dot);

        pillLabel = new TextView(this);
        pillLabel.setTextColor(Color.WHITE);
        pillLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        pill.addView(pillLabel);
        refreshOverlayText();

        popupMenu = new LinearLayout(this);
        popupMenu.setOrientation(LinearLayout.HORIZONTAL);
        popupMenu.setPadding(dp(8), dp(8), dp(8), dp(8));
        popupMenu.setVisibility(View.GONE);
        LinearLayout.LayoutParams menuLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        menuLp.topMargin = dp(6);
        popupMenu.setLayoutParams(menuLp);
        GradientDrawable menuBg = new GradientDrawable();
        menuBg.setColor(0xEB0F172A);
        menuBg.setCornerRadius(dp(12));
        menuBg.setStroke(dp(1), 0x6038BDF8);
        popupMenu.setBackground(menuBg);

        Button btnResume = makeOverlayButton("Resume", 0xFF38BDF8, 0xFF07101F);
        btnResume.setOnClickListener(v -> {
            popupMenu.setVisibility(View.GONE);
            Intent i = new Intent(this, DisplayActivity.class);
            i.setFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP);
            startActivity(i);
        });
        Button btnStop = makeOverlayButton("Stop OpenPod", 0xFFF43F5E, Color.WHITE);
        LinearLayout.LayoutParams stopLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        stopLp.setMarginStart(dp(8));
        btnStop.setLayoutParams(stopLp);
        btnStop.setOnClickListener(v -> stopEverythingAndFinish());

        popupMenu.addView(btnResume);
        popupMenu.addView(btnStop);

        pill.setOnClickListener(v -> {
            if (popupMenu.getVisibility() == View.VISIBLE) {
                popupMenu.setVisibility(View.GONE);
                mainHandler.removeCallbacks(collapseMenuRunnable);
            } else {
                popupMenu.setVisibility(View.VISIBLE);
                mainHandler.removeCallbacks(collapseMenuRunnable);
                mainHandler.postDelayed(collapseMenuRunnable, 6000);
            }
        });

        container.addView(pill);
        container.addView(popupMenu);

        WindowManager.LayoutParams lp = new WindowManager.LayoutParams(
                WindowManager.LayoutParams.WRAP_CONTENT,
                WindowManager.LayoutParams.WRAP_CONTENT,
                WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,
                WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE | WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
                PixelFormat.TRANSLUCENT
        );
        lp.gravity = Gravity.TOP | Gravity.END;
        lp.x = dp(18);
        lp.y = dp(16);

        try {
            windowManager.addView(container, lp);
            overlayRoot = container;
        } catch (Exception e) {
            Log.w(TAG, "Unable to attach background overlay", e);
        }
    }

    private Button makeOverlayButton(String label, int bgColor, int textColor) {
        Button b = new Button(this);
        b.setText(label);
        b.setAllCaps(false);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        b.setTextColor(textColor);
        b.setMinHeight(0);
        b.setMinimumHeight(0);
        b.setPadding(dp(12), dp(6), dp(12), dp(6));
        GradientDrawable gd = new GradientDrawable();
        gd.setColor(bgColor);
        gd.setCornerRadius(dp(8));
        b.setBackground(gd);
        return b;
    }

    private void refreshOverlayText() {
        if (pillLabel == null) return;
        EngineApi.StatusSnapshot snap = latestSnapshot;
        if (snap.clientCount > 0) {
            pillLabel.setText("OpenPod \u2022 " + snap.clientCount + " active");
        } else {
            pillLabel.setText("OpenPod \u2022 PIN " + snap.pin);
        }
    }

    private void removeOverlay() {
        mainHandler.removeCallbacks(collapseMenuRunnable);
        if (overlayRoot != null && windowManager != null) {
            try {
                windowManager.removeView(overlayRoot);
            } catch (Exception ignored) {}
        }
        overlayRoot = null;
        pillLabel = null;
        popupMenu = null;
    }

    @Override
    public void onDestroy() {
        ConnectivityManager cm = getSystemService(ConnectivityManager.class);
        if (cm != null && netCallback != null) {
            try { cm.unregisterNetworkCallback(netCallback); } catch (Exception ignored) {}
        }
        DisplayManager dm = getSystemService(DisplayManager.class);
        if (dm != null && displayListener != null) {
            try { dm.unregisterDisplayListener(displayListener); } catch (Exception ignored) {}
        }
        shouldRun.set(false);
        if (supervisorThread != null) supervisorThread.interrupt();
        stopEngineProcess();
        removeOverlay();
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
