package io.openpod.tv;

import android.app.Application;
import android.app.NotificationChannel;
import android.app.NotificationManager;

public class OpenPodApp extends Application {
    public static final String CHANNEL_SERVICE = "openpod_service";

    @Override
    public void onCreate() {
        super.onCreate();
        NotificationManager nm = getSystemService(NotificationManager.class);
        if (nm != null) {
            NotificationChannel ch = new NotificationChannel(
                    CHANNEL_SERVICE,
                    "OpenPod Background Service",
                    NotificationManager.IMPORTANCE_LOW
            );
            ch.setDescription("Keeps wireless screen sharing, Fleet status, and MQTT active in background");
            ch.setShowBadge(false);
            ch.setSound(null, null);
            ch.enableVibration(false);
            nm.createNotificationChannel(ch);
        }
    }
}
