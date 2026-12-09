package io.openpod.tv;

import android.annotation.SuppressLint;
import android.app.Presentation;
import android.content.Context;
import android.graphics.Color;
import android.os.Bundle;
import android.view.Display;
import android.view.ViewGroup;
import android.view.WindowManager;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

/**
 * Secondary-display Presentation window for Dual-Display mode (HDMI 1 + HDMI 2).
 */
public class SecondaryPresentation extends Presentation {
    private FrameLayout container;
    private WebView webView;
    private String currentUrl = null;

    public SecondaryPresentation(Context outerContext, Display display) {
        super(outerContext, display);
    }

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        if (getWindow() != null) {
            getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }
        container = new FrameLayout(getContext());
        container.setBackgroundColor(Color.BLACK);
        buildWebView();
        container.addView(webView, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        setContentView(container);
        if (currentUrl != null) {
            webView.loadUrl(currentUrl);
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    private void buildWebView() {
        webView = new WebView(getContext());
        webView.setBackgroundColor(0xFF090D16);
        WebSettings ws = webView.getSettings();
        ws.setJavaScriptEnabled(true);
        ws.setDomStorageEnabled(true);
        ws.setMediaPlaybackRequiresUserGesture(false);
        ws.setMixedContentMode(WebSettings.MIXED_CONTENT_ALWAYS_ALLOW);
        ws.setUseWideViewPort(true);
        ws.setLoadWithOverviewMode(true);
        ws.setCacheMode(WebSettings.LOAD_NO_CACHE);
        webView.setWebViewClient(new WebViewClient() {
            @Override
            public void onPageFinished(WebView view, String url) {
                super.onPageFinished(view, url);
                if (view != null) {
                    view.evaluateJavascript(
                        "(function(){var w=window.innerWidth||document.documentElement.clientWidth||1280;" +
                        "if(w>1400){document.documentElement.style.zoom=(w/1280).toFixed(3);}})();",
                        null);
                }
            }
            @Override
            public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
                if (container == null) return true;
                container.post(() -> {
                    if (container == null) return;
                    if (webView != null) {
                        container.removeView(webView);
                        webView.destroy();
                    }
                    buildWebView();
                    container.addView(webView, new FrameLayout.LayoutParams(
                            ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
                    if (currentUrl != null) {
                        webView.loadUrl(currentUrl);
                    }
                });
                return true;
            }
        });
    }

    public void loadDisplayUrl(String url) {
        if (url == null || url.equals(currentUrl)) return;
        currentUrl = url;
        if (webView != null) {
            webView.loadUrl(url);
        }
    }

    @Override
    protected void onStop() {
        destroyWebView();
        super.onStop();
    }

    public void destroyWebView() {
        if (webView != null) {
            try {
                if (container != null) container.removeView(webView);
                webView.destroy();
            } catch (Exception ignored) {}
            webView = null;
        }
        currentUrl = null;
    }
}
