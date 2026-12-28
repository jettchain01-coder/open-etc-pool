package com.midnight.connectivity;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.IBinder;

import minerbridge.Minerbridge;

import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;

public final class MidnightMinerService extends Service {
    public static final String ACTION_START =
            "com.midnight.connectivity.action.START_MINER";
    public static final String ACTION_STOP =
            "com.midnight.connectivity.action.STOP_MINER";

    public static final String EXTRA_HOST = "miner_host";
    public static final String EXTRA_PORT = "miner_port";
    public static final String EXTRA_WALLET = "miner_wallet";
    public static final String EXTRA_PASSWORD = "miner_password";

    private static final String CHANNEL_ID = "midnight_device_miner";
    private static final int NOTIFICATION_ID = 7301;
    private static final String PREFS = "midnight_device_miner";

    private final AtomicBoolean startRequested = new AtomicBoolean(false);
    private final AtomicBoolean stopRequested = new AtomicBoolean(false);

    private ScheduledExecutorService worker;
    private ScheduledExecutorService telemetryWorker;
    private ScheduledFuture<?> telemetryTask;

    @Override
    public void onCreate() {
        super.onCreate();
        worker = Executors.newSingleThreadScheduledExecutor();
        telemetryWorker = Executors.newSingleThreadScheduledExecutor();
        createNotificationChannel();
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent == null) {
            stopSelf(startId);
            return START_NOT_STICKY;
        }

        String action = intent.getAction();

        if (ACTION_STOP.equals(action)) {
            stopMining();
            return START_NOT_STICKY;
        }

        if (!ACTION_START.equals(action)) {
            stopSelf(startId);
            return START_NOT_STICKY;
        }

        if (!startRequested.compareAndSet(false, true)) {
            return START_NOT_STICKY;
        }

        String host = intent.getStringExtra(EXTRA_HOST);
        String port = intent.getStringExtra(EXTRA_PORT);
        String wallet = intent.getStringExtra(EXTRA_WALLET);
        String password = intent.getStringExtra(EXTRA_PASSWORD);

        if (host == null || host.trim().isEmpty()
                || port == null || port.trim().isEmpty()
                || wallet == null
                || !wallet.matches("(?i)^0x[0-9a-f]{40}$")) {
            saveState("configuration_required", "");
            stopSelf(startId);
            return START_NOT_STICKY;
        }

        startForegroundCompat(buildNotification("Starting native miner…"));

        worker.execute(() -> {
            try {
                Minerbridge.touch();
                Minerbridge.start(
                        host.trim(),
                        port.trim(),
                        wallet.trim(),
                        password == null ? "" : password
                );

                saveState("starting", "");
                beginTelemetryUpdates();
            } catch (Exception error) {
                saveState("start_failed", error.getMessage());
                updateNotification("Native miner could not start");
                stopForeground(STOP_FOREGROUND_REMOVE);
                stopSelf();
            }
        });

        return START_NOT_STICKY;
    }

    private void beginTelemetryUpdates() {
        telemetryTask = telemetryWorker.scheduleAtFixedRate(() -> {
            try {
                String snapshot = Minerbridge.snapshot();
                saveState("running", snapshot);
                updateNotification("Native miner active • telemetry updating");
            } catch (Exception error) {
                saveState("telemetry_unavailable", error.getMessage());
            }
        }, 0, 2, TimeUnit.SECONDS);
    }

    private void stopMining() {
        if (!stopRequested.compareAndSet(false, true)) {
            return;
        }

        if (telemetryTask != null) {
            telemetryTask.cancel(false);
        }

        worker.execute(() -> {
            try {
                Minerbridge.stop();
            } catch (Exception ignored) {
                // The engine may already have stopped.
            }

            saveState("stopped", "");
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
        });
    }

    private void saveState(String state, String telemetry) {
        getSharedPreferences(PREFS, MODE_PRIVATE)
                .edit()
                .putString("state", state)
                .putString("telemetry", telemetry == null ? "" : telemetry)
                .putLong("updated_at", System.currentTimeMillis())
                .apply();
    }

    private void createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            NotificationChannel channel = new NotificationChannel(
                    CHANNEL_ID,
                    "MIDNIGHT Device Miner",
                    NotificationManager.IMPORTANCE_LOW
            );
            channel.setDescription(
                    "Persistent status for user-started native mining"
            );

            NotificationManager manager =
                    getSystemService(NotificationManager.class);

            if (manager != null) {
                manager.createNotificationChannel(channel);
            }
        }
    }

    private Notification buildNotification(String message) {
        Intent stopIntent = new Intent(this, MidnightMinerService.class);
        stopIntent.setAction(ACTION_STOP);

        PendingIntent stopPendingIntent = PendingIntent.getService(
                this,
                7302,
                stopIntent,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE
        );

        Notification.Builder builder;

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            builder = new Notification.Builder(this, CHANNEL_ID);
        } else {
            builder = new Notification.Builder(this);
        }

        return builder
                .setSmallIcon(android.R.drawable.stat_notify_sync)
                .setContentTitle("MIDNIGHT • Device Miner")
                .setContentText(message)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .addAction(
                        android.R.drawable.ic_media_pause,
                        "STOP MINING",
                        stopPendingIntent
                )
                .build();
    }

    private void startForegroundCompat(Notification notification) {
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(
                    NOTIFICATION_ID,
                    notification,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
            );
        } else {
            startForeground(NOTIFICATION_ID, notification);
        }
    }

    private void updateNotification(String message) {
        NotificationManager manager =
                getSystemService(NotificationManager.class);

        if (manager != null) {
            manager.notify(NOTIFICATION_ID, buildNotification(message));
        }
    }

    @Override
    public void onDestroy() {
        if (telemetryTask != null) {
            telemetryTask.cancel(false);
        }

        if (telemetryWorker != null) {
            telemetryWorker.shutdownNow();
        }

        if (worker != null) {
            worker.shutdown();
        }

        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
