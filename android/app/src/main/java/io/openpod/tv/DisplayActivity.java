package io.openpod.tv;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.drawable.GradientDrawable;
import android.hardware.display.DisplayManager;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.util.TypedValue;
import android.view.Display;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.JavascriptInterface;
import android.webkit.PermissionRequest;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;

public class DisplayActivity extends Activity {
    private static final String START_URL = "http://127.0.0.1:8080/?display=1";
    private static final String URL_DISPLAY_1 = "http://127.0.0.1:8080/?display=1";
    private static final String URL_DISPLAY_2 = "http://127.0.0.1:8080/?display=2";

    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private FrameLayout root;
    private WebView webView;
    private LinearLayout splashView;
    private TextView splashStatus;
    private SettingsOverlay settingsOverlay;
    private final HdmiAudioPlayer hdmiAudioPlayer = new HdmiAudioPlayer();
    private SecondaryPresentation secondaryPresentation = null;

    private volatile boolean pageLoaded = false;
    private volatile boolean stoppedByService = false;
    private volatile boolean activityForeground = false;
    private String currentMainUrl = URL_DISPLAY_1;

    private final BroadcastReceiver stopReceiver = new BroadcastReceiver() {
        @Override
        public void onReceive(Context context, Intent intent) {
            if (OpenPodService.ACTION_SERVICE_STOPPED.equals(intent.getAction())) {
                stoppedByService = true;
                finishAndRemoveTask();
            }
        }
    };

    private final Runnable waitEngineRunnable = new Runnable() {
        @Override
        public void run() {
            if (isFinishing() || isDestroyed() || pageLoaded) return;
            new Thread(() -> {
                EngineApi.StatusSnapshot snap = EngineApi.fetchStatus();
                mainHandler.post(() -> {
                    if (isFinishing() || isDestroyed() || pageLoaded) return;
                    if (snap.running) {
                        pageLoaded = true;
                        splashStatus.setText("Loading OpenPod Display...");
                        webView.loadUrl(currentMainUrl);
                    } else {
                        mainHandler.postDelayed(this, 300);
                    }
                });
            }, "openpod-wait").start();
        }
    };

    private final Runnable hdmiAudioWatchRunnable = new Runnable() {
        @Override
        public void run() {
            if (!activityForeground || isFinishing() || isDestroyed()) return;
            new Thread(() -> {
                EngineApi.StatusSnapshot snap = EngineApi.fetchStatus();
                boolean shouldPlay = activityForeground
                        && snap.running
                        && snap.hdmiAvailable
                        && snap.hdmiLocked
                        && snap.hdmiAudioPresent
                        && !snap.hdmiAudioMuted
                        && !"hidden".equals(snap.hdmiMode);
                hdmiAudioPlayer.setActive(shouldPlay);
                mainHandler.post(() -> {
                    if (activityForeground && !isFinishing() && !isDestroyed()) {
                        syncDualDisplay(snap);
                        mainHandler.removeCallbacks(hdmiAudioWatchRunnable);
                        mainHandler.postDelayed(hdmiAudioWatchRunnable, 1500);
                    }
                });
            }, "openpod-hdmi-watch").start();
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        getWindow().setDecorFitsSystemWindows(false);

        root = new FrameLayout(this);
        root.setBackgroundColor(0xFF090D16);

        buildWebView();
        buildSplashView();

        settingsOverlay = new SettingsOverlay(this, () -> {
            applyImmersiveFullscreen();
            if (webView != null) webView.requestFocus();
        });
        root.addView(webView, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));
        root.addView(splashView, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));
        root.addView(settingsOverlay.getView(), new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        setContentView(root);
        applyImmersiveFullscreen();
        maybeRequestNotifications();

        registerReceiver(stopReceiver, new IntentFilter(OpenPodService.ACTION_SERVICE_STOPPED), Context.RECEIVER_NOT_EXPORTED);
        startForegroundService(new Intent(this, OpenPodService.class).setAction(OpenPodService.ACTION_APP_FOREGROUND));
        mainHandler.post(waitEngineRunnable);
    }

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    private void buildWebView() {
        webView = new WebView(this);
        webView.setBackgroundColor(0xFF090D16);
        WebSettings ws = webView.getSettings();
        ws.setJavaScriptEnabled(true);
        ws.setDomStorageEnabled(true);
        ws.setMediaPlaybackRequiresUserGesture(false);
        ws.setMixedContentMode(WebSettings.MIXED_CONTENT_ALWAYS_ALLOW);
        ws.setUseWideViewPort(true);
        ws.setLoadWithOverviewMode(true);
        ws.setCacheMode(WebSettings.LOAD_NO_CACHE);

        webView.addJavascriptInterface(new JsBridge(), "OpenPodNative");
        webView.setWebViewClient(new WebViewClient() {
            @Override
            public void onPageFinished(WebView view, String url) {
                super.onPageFinished(view, url);
                splashView.setVisibility(View.GONE);
                applyImmersiveFullscreen();
            }

            @Override
            public void onReceivedError(WebView view, WebResourceRequest req, WebResourceError err) {
                super.onReceivedError(view, req, err);
                if (req != null && req.isForMainFrame()) {
                    pageLoaded = false;
                    splashView.setVisibility(View.VISIBLE);
                    splashStatus.setText("Reconnecting to OpenPod engine...");
                    mainHandler.postDelayed(waitEngineRunnable, 600);
                }
            }

            @Override
            public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
                if (isFinishing() || isDestroyed()) return true;
                mainHandler.post(() -> {
                    if (isFinishing() || isDestroyed()) return;
                    if (webView != null) {
                        root.removeView(webView);
                        webView.destroy();
                    }
                    pageLoaded = false;
                    splashView.setVisibility(View.VISIBLE);
                    splashStatus.setText("Recovering OpenPod display...");
                    buildWebView();
                    root.addView(webView, 0, new FrameLayout.LayoutParams(
                            FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));
                    mainHandler.post(waitEngineRunnable);
                });
                return true;
            }
        });
        webView.setWebChromeClient(new WebChromeClient() {
            @Override
            public void onPermissionRequest(PermissionRequest request) {
                Uri origin = request.getOrigin();
                if (origin != null && "127.0.0.1".equals(origin.getHost())) {
                    request.grant(request.getResources());
                } else {
                    request.deny();
                }
            }
        });
    }

    private void buildSplashView() {
        splashView = new LinearLayout(this);
        splashView.setOrientation(LinearLayout.VERTICAL);
        splashView.setGravity(Gravity.CENTER);
        splashView.setBackgroundColor(0xFF090D16);

        TextView badge = new TextView(this);
        badge.setText("OP");
        badge.setTextColor(0xFF07101F);
        badge.setTextSize(TypedValue.COMPLEX_UNIT_SP, 28);
        badge.setGravity(Gravity.CENTER);
        int sz = dp(76);
        GradientDrawable gd = new GradientDrawable(
                GradientDrawable.Orientation.TL_BR, new int[]{0xFF38BDF8, 0xFF10B981});
        gd.setCornerRadius(dp(20));
        badge.setBackground(gd);
        splashView.addView(badge, new LinearLayout.LayoutParams(sz, sz));

        TextView title = new TextView(this);
        title.setText("OpenPod");
        title.setTextColor(Color.WHITE);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 26);
        title.setPadding(0, dp(18), 0, dp(6));
        splashView.addView(title);

        splashStatus = new TextView(this);
        splashStatus.setText("Starting local collaboration engine...");
        splashStatus.setTextColor(0xFF94A3B8);
        splashStatus.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        splashView.addView(splashStatus);
    }

    private void applyImmersiveFullscreen() {
        getWindow().setDecorFitsSystemWindows(false);
        WindowInsetsController ctrl = getWindow().getInsetsController();
        if (ctrl != null) {
            ctrl.hide(WindowInsets.Type.statusBars() | WindowInsets.Type.navigationBars());
            ctrl.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
        }
    }

    private void maybeRequestNotifications() {
        if (checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, 101);
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        activityForeground = true;
        stoppedByService = false;
        applyImmersiveFullscreen();
        startForegroundService(new Intent(this, OpenPodService.class).setAction(OpenPodService.ACTION_APP_FOREGROUND));
        mainHandler.removeCallbacks(hdmiAudioWatchRunnable);
        mainHandler.post(hdmiAudioWatchRunnable);
    }

    @Override
    protected void onPause() {
        activityForeground = false;
        mainHandler.removeCallbacks(hdmiAudioWatchRunnable);
        hdmiAudioPlayer.stop();
        dismissSecondary();
        super.onPause();
    }

    private void syncDualDisplay(EngineApi.StatusSnapshot snap) {
        String dualMode = snap.dualDisplayMode != null ? snap.dualDisplayMode : "mirror";
        if ("mirror".equals(dualMode) || !snap.running) {
            dismissSecondary();
            if (pageLoaded && !URL_DISPLAY_1.equals(currentMainUrl)) {
                currentMainUrl = URL_DISPLAY_1;
                if (webView != null) webView.loadUrl(URL_DISPLAY_1);
            }
            return;
        }
        Display secDisplay = findSecondaryDisplay();
        if (secDisplay == null) {
            dismissSecondary();
            return;
        }
        String wantMain = snap.dualDisplaySwap ? URL_DISPLAY_2 : URL_DISPLAY_1;
        String wantSec = snap.dualDisplaySwap ? URL_DISPLAY_1 : URL_DISPLAY_2;
        if (pageLoaded && !wantMain.equals(currentMainUrl)) {
            currentMainUrl = wantMain;
            if (webView != null) webView.loadUrl(wantMain);
        }
        if (secondaryPresentation != null && (!secondaryPresentation.isShowing()
                || secondaryPresentation.getDisplay().getDisplayId() != secDisplay.getDisplayId())) {
            dismissSecondary();
        }
        if (secondaryPresentation == null) {
            secondaryPresentation = new SecondaryPresentation(this, secDisplay);
            secondaryPresentation.show();
        }
        secondaryPresentation.loadDisplayUrl(wantSec);
    }

    private Display findSecondaryDisplay() {
        DisplayManager dm = getSystemService(DisplayManager.class);
        if (dm == null) return null;
        Display[] pres = dm.getDisplays(DisplayManager.DISPLAY_CATEGORY_PRESENTATION);
        for (Display d : pres) {
            if (d.getState() == Display.STATE_ON && d.getDisplayId() != Display.DEFAULT_DISPLAY) {
                return d;
            }
        }
        return null;
    }

    private void dismissSecondary() {
        if (secondaryPresentation != null) {
            try { secondaryPresentation.destroyWebView(); } catch (Exception ignored) {}
            try { secondaryPresentation.dismiss(); } catch (Exception ignored) {}
            secondaryPresentation = null;
        }
    }

    @Override
    protected void onStop() {
        super.onStop();
        if (!isChangingConfigurations() && !stoppedByService) {
            startService(new Intent(this, OpenPodService.class).setAction(OpenPodService.ACTION_APP_BACKGROUND));
        }
    }

    @Override
    public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (hasFocus) applyImmersiveFullscreen();
    }

    @Override
    public boolean dispatchKeyEvent(KeyEvent event) {
        if (event.getAction() == KeyEvent.ACTION_DOWN) {
            int code = event.getKeyCode();
            if (code == KeyEvent.KEYCODE_MENU || code == KeyEvent.KEYCODE_SETTINGS || code == KeyEvent.KEYCODE_INFO) {
                if (settingsOverlay.isOpen()) {
                    settingsOverlay.close();
                } else {
                    settingsOverlay.open();
                }
                return true;
            }
            if (code == KeyEvent.KEYCODE_BACK) {
                if (settingsOverlay.isOpen()) {
                    settingsOverlay.close();
                } else {
                    moveTaskToBack(true);
                }
                return true;
            }
        }
        return super.dispatchKeyEvent(event);
    }

    @Override
    protected void onDestroy() {
        activityForeground = false;
        mainHandler.removeCallbacks(waitEngineRunnable);
        mainHandler.removeCallbacks(hdmiAudioWatchRunnable);
        hdmiAudioPlayer.stop();
        dismissSecondary();
        try { unregisterReceiver(stopReceiver); } catch (Exception ignored) {}
        if (webView != null) {
            webView.destroy();
        }
        super.onDestroy();
    }

    private int dp(int v) {
        return Math.round(TypedValue.applyDimension(
                TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics()));
    }

    private final class JsBridge {
        @JavascriptInterface
        public void openSettings() {
            mainHandler.post(() -> settingsOverlay.open());
        }

        @JavascriptInterface
        public String getAppVersion() {
            return "1.0.0";
        }

        @JavascriptInterface
        public void stopOpenPod() {
            mainHandler.post(() -> startService(
                    new Intent(DisplayActivity.this, OpenPodService.class).setAction(OpenPodService.ACTION_STOP)));
        }
    }
}
