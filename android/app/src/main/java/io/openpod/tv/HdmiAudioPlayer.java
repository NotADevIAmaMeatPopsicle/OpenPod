package io.openpod.tv;

import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioTrack;
import android.util.Log;

import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;

/**
 * Streams 48 kHz 16-bit stereo PCM from pod-hdmi-daemon into AudioTrack while OpenPod DisplayActivity is foreground.
 */
public final class HdmiAudioPlayer {
    private static final String TAG = "HdmiAudioPlayer";
    private static final String AUDIO_URL = "http://127.0.0.1:8085/audio.pcm";
    private static final int SAMPLE_RATE = 48000;
    private static final int CHUNK_BYTES = 3840; // 20 ms stereo 16-bit PCM

    private final Object lock = new Object();
    private volatile boolean running = false;
    private Thread workerThread = null;
    private volatile HttpURLConnection activeConn = null;

    public synchronized void setActive(boolean active) {
        if (active) {
            if (!running) {
                running = true;
                workerThread = new Thread(this::streamLoop, "openpod-hdmi-audio");
                workerThread.start();
            }
        } else {
            stop();
        }
    }

    public synchronized void stop() {
        running = false;
        HttpURLConnection conn = activeConn;
        activeConn = null;
        if (conn != null) {
            new Thread(() -> {
                try { conn.disconnect(); } catch (Exception ignored) {}
            }, "openpod-hdmi-audio-close").start();
        }
        if (workerThread != null) {
            workerThread.interrupt();
            workerThread = null;
        }
    }

    public boolean isStreaming() {
        return running;
    }

    private void streamLoop() {
        int minBuf = AudioTrack.getMinBufferSize(
                SAMPLE_RATE, AudioFormat.CHANNEL_OUT_STEREO, AudioFormat.ENCODING_PCM_16BIT);
        int bufSize = Math.max(minBuf, CHUNK_BYTES * 4);
        byte[] buf = new byte[CHUNK_BYTES];

        while (running) {
            HttpURLConnection conn = null;
            AudioTrack track = null;
            try {
                conn = (HttpURLConnection) new URL(AUDIO_URL).openConnection();
                conn.setConnectTimeout(2000);
                conn.setReadTimeout(2500);
                activeConn = conn;
                if (conn.getResponseCode() != 200) {
                    throw new IllegalStateException("HTTP " + conn.getResponseCode());
                }

                track = new AudioTrack.Builder()
                        .setAudioAttributes(new AudioAttributes.Builder()
                                .setUsage(AudioAttributes.USAGE_MEDIA)
                                .setContentType(AudioAttributes.CONTENT_TYPE_MOVIE)
                                .build())
                        .setAudioFormat(new AudioFormat.Builder()
                                .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                                .setSampleRate(SAMPLE_RATE)
                                .setChannelMask(AudioFormat.CHANNEL_OUT_STEREO)
                                .build())
                        .setBufferSizeInBytes(bufSize)
                        .setTransferMode(AudioTrack.MODE_STREAM)
                        .build();
                track.play();

                InputStream is = conn.getInputStream();
                int carry = 0;
                while (running) {
                    int n = is.read(buf, carry, buf.length - carry);
                    if (n < 0) break;
                    int total = carry + n;
                    int aligned = total & ~3; // preserve 4-byte stereo 16-bit frame alignment
                    if (aligned > 0) {
                        track.write(buf, 0, aligned, AudioTrack.WRITE_BLOCKING);
                    }
                    carry = total - aligned;
                    if (carry > 0) {
                        System.arraycopy(buf, aligned, buf, 0, carry);
                    }
                }
            } catch (Exception e) {
                if (running) {
                    Log.d(TAG, "HDMI audio stream retry: " + e.getMessage());
                }
            } finally {
                if (activeConn == conn) activeConn = null;
                if (conn != null) {
                    try { conn.disconnect(); } catch (Exception ignored) {}
                }
                if (track != null) {
                    try { track.pause(); } catch (Exception ignored) {}
                    try { track.flush(); } catch (Exception ignored) {}
                    try { track.release(); } catch (Exception ignored) {}
                }
            }

            if (running) {
                try { Thread.sleep(500); } catch (InterruptedException ignored) { break; }
            }
        }
    }
}
