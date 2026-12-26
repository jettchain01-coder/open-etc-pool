package com.midnight.connectivity;

import android.app.Activity;
import android.content.Context;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.Gravity;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.net.HttpURLConnection;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;

public final class MainActivity extends Activity {
    private static final int BLACK = Color.rgb(5, 7, 9);
    private static final int GRAPHITE = Color.rgb(17, 21, 25);
    private static final int SILVER = Color.rgb(232, 237, 241);
    private static final int MUTED = Color.rgb(139, 151, 161);
    private static final int CYAN = Color.rgb(65, 211, 235);
    private static final int MINT = Color.rgb(111, 225, 184);

    // Public, read-only Pages API. No pool credentials or miner controls are used.
    private static final String STATS_URL =
            "https://midnightetc.pages.dev/api/stats";
    private static final long POLL_INTERVAL_MS = 15000L;

    private ConnectivityManager connectivity;
    private ConnectivityManager.NetworkCallback callback;
    private final ExecutorService workers = Executors.newFixedThreadPool(2);
    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private final AtomicBoolean poolRequestRunning = new AtomicBoolean(false);
    private TextView output;
    private TextView poolStatus;
    private TextView poolHashrate;
    private TextView poolMiners;
    private TextView poolMatured;
    private TextView poolDetails;
    private volatile boolean alive = true;
    private boolean hasPoolSnapshot = false;

    private final Runnable poolPoll = new Runnable() {
        @Override
        public void run() {
            if (!alive) return;
            refreshPoolStats();
            mainHandler.postDelayed(this, POLL_INTERVAL_MS);
        }
    };

    @Override
    public void onCreate(Bundle state) {
        super.onCreate(state);

        getWindow().setStatusBarColor(BLACK);
        getWindow().setNavigationBarColor(BLACK);
        getWindow().getDecorView().setSystemUiVisibility(0);

        connectivity = (ConnectivityManager)
                getSystemService(Context.CONNECTIVITY_SERVICE);

        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setPadding(dp(20), dp(24), dp(20), dp(28));
        content.setBackgroundColor(BLACK);

        TextView eyebrow = label("MIDNIGHT  /  DIGITAL INFRASTRUCTURE", CYAN, 11);
        eyebrow.setLetterSpacing(0.12f);
        content.addView(eyebrow);

        TextView heading = label("Intelligence", SILVER, 30);
        heading.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        heading.setPadding(0, dp(8), 0, 0);
        content.addView(heading);

        TextView subtitle = label(
                "ETHEREUM CLASSIC  ·  MAINNET MINING OPERATIONS", MUTED, 11);
        subtitle.setPadding(0, dp(5), 0, dp(22));
        content.addView(subtitle);

        LinearLayout status = card();
        status.addView(label("POOL CONNECTION  /  READ-ONLY TELEMETRY", MUTED, 10));

        poolStatus = label("CONNECTING TO VERIFIED FEED", CYAN, 16);
        poolStatus.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        poolStatus.setPadding(0, dp(8), 0, dp(5));
        status.addView(poolStatus);
        status.addView(label(
                "MIDNIGHT public pool API · HTTPS · refreshed every 15 seconds",
                MUTED, 12));
        content.addView(status);

        TextView section = label("MINING INTELLIGENCE", SILVER, 12);
        section.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        section.setPadding(0, dp(24), 0, dp(10));
        content.addView(section);

        LinearLayout metrics = new LinearLayout(this);
        metrics.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams metricRow =
                new LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT,
                        LinearLayout.LayoutParams.WRAP_CONTENT);
        metrics.addView(metricValue("—", "POOL HASHRATE", 1f));
        metrics.addView(metricValue("—", "MINERS ONLINE", 1f));
        metrics.addView(metricValue("—", "MATURED BLOCKS", 1f));
        content.addView(metrics, metricRow);

        poolHashrate = (TextView) ((LinearLayout) metrics.getChildAt(0)).getChildAt(0);
        poolMiners = (TextView) ((LinearLayout) metrics.getChildAt(1)).getChildAt(0);
        poolMatured = (TextView) ((LinearLayout) metrics.getChildAt(2)).getChildAt(0);

        poolDetails = label(
                "Block candidates: —    Immature: —\nNetwork height: —",
                MUTED, 11);
        poolDetails.setPadding(0, dp(12), 0, dp(4));
        content.addView(poolDetails);

        TextView networkTitle = label("NETWORK INTELLIGENCE", SILVER, 12);
        networkTitle.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        networkTitle.setPadding(0, dp(25), 0, dp(10));
        content.addView(networkTitle);

        LinearLayout networkCard = card();
        networkCard.addView(label("DEVICE CONNECTIVITY", CYAN, 10));
        output = label("Checking available networks...", SILVER, 13);
        output.setPadding(0, dp(12), 0, 0);
        networkCard.addView(output);
        content.addView(networkCard);

        Button refresh = new Button(this);
        refresh.setText("REFRESH LIVE INTELLIGENCE");
        refresh.setTextColor(BLACK);
        refresh.setTextSize(12);
        refresh.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        refresh.setAllCaps(true);
        refresh.setBackground(round(CYAN, 12));
        refresh.setOnClickListener(v -> {
            refreshNetworks();
            refreshPoolStats();
        });

        LinearLayout.LayoutParams buttonParams =
                new LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT, dp(52));
        buttonParams.topMargin = dp(16);
        content.addView(refresh, buttonParams);

        LinearLayout jett = card();
        TextView jettTitle = label("JETT  /  OPERATIONS ASSISTANT", MINT, 11);
        jettTitle.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        jett.addView(jettTitle);
        TextView jettNote = label(
                "Operational intelligence interface foundation. "
                + "Pool figures are read from the live API; device diagnostics "
                + "are measured locally. No simulated mining metrics.",
                MUTED, 12);
        jettNote.setPadding(0, dp(8), 0, 0);
        jett.addView(jettNote);

        LinearLayout.LayoutParams jettParams =
                new LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT,
                        LinearLayout.LayoutParams.WRAP_CONTENT);
        jettParams.topMargin = dp(20);
        content.addView(jett, jettParams);

        TextView footer = label(
                "MIDNIGHT 2030  ·  ANDROID INTELLIGENCE", MUTED, 10);
        footer.setGravity(Gravity.CENTER);
        footer.setPadding(0, dp(26), 0, dp(4));
        content.addView(footer);

        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        scroll.setBackgroundColor(BLACK);
        scroll.addView(content);
        setContentView(scroll);

        NetworkRequest request = new NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .build();

        callback = new ConnectivityManager.NetworkCallback() {
            @Override
            public void onAvailable(Network network) {
                refreshNetworks();
                refreshPoolStats();
            }

            @Override
            public void onLost(Network network) {
                refreshNetworks();
            }

            @Override
            public void onCapabilitiesChanged(
                    Network network, NetworkCapabilities caps) {
                refreshNetworks();
            }
        };

        connectivity.registerNetworkCallback(request, callback);
        refreshNetworks();
        refreshPoolStats();
        mainHandler.postDelayed(poolPoll, POLL_INTERVAL_MS);
    }

    private LinearLayout metricValue(String value, String name, float weight) {
        LinearLayout box = card();
        LinearLayout.LayoutParams params =
                new LinearLayout.LayoutParams(0,
                        LinearLayout.LayoutParams.WRAP_CONTENT, weight);
        params.setMargins(dp(3), 0, dp(3), 0);
        box.setLayoutParams(params);

        TextView number = label(value, CYAN, 18);
        number.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        box.addView(number);

        TextView caption = label(name, MUTED, 8);
        caption.setPadding(0, dp(7), 0, 0);
        box.addView(caption);
        return box;
    }

    private LinearLayout card() {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(dp(15), dp(15), dp(15), dp(15));
        box.setBackground(round(GRAPHITE, 14));
        return box;
    }

    private TextView label(String value, int color, float size) {
        TextView view = new TextView(this);
        view.setText(value);
        view.setTextColor(color);
        view.setTextSize(size);
        return view;
    }

    private GradientDrawable round(int color, int radius) {
        GradientDrawable shape = new GradientDrawable();
        shape.setColor(color);
        shape.setCornerRadius(dp(radius));
        shape.setStroke(dp(1), Color.rgb(35, 44, 51));
        return shape;
    }

    private int dp(int value) {
        return (int) (value * getResources()
                .getDisplayMetrics().density + 0.5f);
    }

    private void refreshPoolStats() {
        if (!alive || !poolRequestRunning.compareAndSet(false, true)) return;
        workers.execute(() -> {
            HttpURLConnection connection = null;
            try {
                URL url = new URL(STATS_URL);
                connection = (HttpURLConnection) url.openConnection();
                connection.setRequestMethod("GET");
                connection.setConnectTimeout(8000);
                connection.setReadTimeout(8000);
                connection.setUseCaches(false);
                connection.setRequestProperty("Accept", "application/json");
                connection.setRequestProperty("Cache-Control", "no-cache");

                int code = connection.getResponseCode();
                if (code != HttpURLConnection.HTTP_OK) {
                    throw new IOException("HTTP " + code);
                }

                String body = readBody(connection.getInputStream());
                JSONObject root = new JSONObject(body);
                JSONObject stats = root.optJSONObject("stats");
                if (stats == null || !root.has("hashrate")
                        || !root.has("minersTotal")) {
                    throw new IOException("Pool stats snapshot not ready");
                }

                double hashrate = root.optDouble("hashrate", Double.NaN);
                int miners = root.optInt("minersTotal", -1);
                int matured = root.optInt("maturedTotal", -1);
                int immature = root.optInt("immatureTotal", -1);
                int candidates = root.optInt("candidatesTotal", -1);
                long height = highestNodeHeight(root.optJSONArray("nodes"));

                if (Double.isNaN(hashrate) || miners < 0
                        || matured < 0 || immature < 0 || candidates < 0) {
                    throw new IOException("Incomplete pool stats snapshot");
                }

                final String hrText = formatHashrate(hashrate);
                final String minersText = Integer.toString(miners);
                final String maturedText = Integer.toString(matured);
                final String details = "Block candidates: " + candidates
                        + "    Immature: " + immature
                        + "\nNetwork height: "
                        + (height > 0 ? Long.toString(height) : "unavailable");
                final String status = "LIVE  ·  " + new java.text.SimpleDateFormat(
                        "HH:mm:ss", Locale.getDefault()).format(new java.util.Date());

                runOnUiThread(() -> {
                    if (!alive) return;
                    poolHashrate.setText(hrText);
                    poolMiners.setText(minersText);
                    poolMatured.setText(maturedText);
                    poolDetails.setText(details);
                    poolStatus.setText(status);
                    poolStatus.setTextColor(MINT);
                    hasPoolSnapshot = true;
                });
            } catch (Exception error) {
                final String message = error.getClass().getSimpleName();
                runOnUiThread(() -> {
                    if (!alive) return;
                    poolStatus.setText(hasPoolSnapshot
                            ? "FEED INTERRUPTED  ·  LAST SNAPSHOT RETAINED"
                            : "FEED UNAVAILABLE  ·  " + message);
                    poolStatus.setTextColor(CYAN);
                    if (!hasPoolSnapshot) {
                        poolHashrate.setText("—");
                        poolMiners.setText("—");
                        poolMatured.setText("—");
                        poolDetails.setText(
                                "No verified pool snapshot available.\n"
                                + "Check connectivity and retry.");
                    }
                });
            } finally {
                if (connection != null) connection.disconnect();
                poolRequestRunning.set(false);
            }
        });
    }

    private String readBody(InputStream input) throws IOException {
        StringBuilder body = new StringBuilder();
        try (BufferedReader reader = new BufferedReader(
                new InputStreamReader(input, StandardCharsets.UTF_8))) {
            String line;
            while ((line = reader.readLine()) != null) body.append(line);
        }
        return body.toString();
    }

    private long highestNodeHeight(JSONArray nodes) {
        if (nodes == null) return 0L;
        long highest = 0L;
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject node = nodes.optJSONObject(i);
            if (node == null) continue;
            String value = node.optString("height", "0");
            try {
                highest = Math.max(highest, Long.parseLong(value));
            } catch (NumberFormatException ignored) {
            }
        }
        return highest;
    }

    private String formatHashrate(double value) {
        if (value < 0 || Double.isNaN(value) || Double.isInfinite(value)) {
            return "—";
        }
        String[] units = {"H/s", "KH/s", "MH/s", "GH/s", "TH/s", "PH/s"};
        int unit = 0;
        while (value >= 1000.0 && unit < units.length - 1) {
            value /= 1000.0;
            unit++;
        }
        return String.format(Locale.US, "%.2f %s", value, units[unit]);
    }

    private void refreshNetworks() {
        if (!alive) return;

        Network[] all = connectivity.getAllNetworks();
        List<Network> snapshot = new ArrayList<>();

        for (Network network : all) {
            NetworkCapabilities caps =
                    connectivity.getNetworkCapabilities(network);
            if (caps != null && caps.hasCapability(
                    NetworkCapabilities.NET_CAPABILITY_INTERNET)) {
                snapshot.add(network);
            }
        }

        runOnUiThread(() -> {
            if (alive) output.setText(
                    "Checking available networks independently...\n");
        });

        int found = 0;
        for (Network network : snapshot) {
            NetworkCapabilities caps =
                    connectivity.getNetworkCapabilities(network);
            if (caps == null) continue;

            boolean wifi = caps.hasTransport(
                    NetworkCapabilities.TRANSPORT_WIFI);
            boolean cellular = caps.hasTransport(
                    NetworkCapabilities.TRANSPORT_CELLULAR);

            if (!wifi && !cellular) continue;
            found++;

            final String kind = wifi ? "WI-FI" : "CELLULAR";
            final String validation = caps.hasCapability(
                    NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                    ? "VALIDATED" : "NOT VALIDATED";

            runOnUiThread(() -> {
                if (alive) output.append(
                        "\n" + kind + "\nAndroid: " + validation + "\n");
            });

            workers.execute(() -> {
                String result = probe(network);
                if (alive) {
                    runOnUiThread(() -> {
                        if (alive) output.append(
                                kind + " independent probe: "
                                        + result + "\n");
                    });
                }
            });
        }

        if (found == 0) {
            runOnUiThread(() -> {
                if (alive) output.setText(
                        "No available Wi-Fi or cellular network "
                                + "with INTERNET capability.\n");
            });
        }
    }

    private String probe(Network network) {
        Socket socket = null;
        try {
            InetAddress[] addresses =
                    network.getAllByName("connectivitycheck.gstatic.com");
            if (addresses.length == 0) return "DNS FAILED";

            socket = network.getSocketFactory().createSocket();
            socket.connect(
                    new InetSocketAddress(addresses[0], 443), 4000);
            return "DNS OK; TCP/443 OK";
        } catch (Exception e) {
            return "UNAVAILABLE (" + e.getClass().getSimpleName() + ")";
        } finally {
            if (socket != null) {
                try {
                    socket.close();
                } catch (IOException ignored) {
                }
            }
        }
    }

    @Override
    protected void onDestroy() {
        alive = false;
        mainHandler.removeCallbacks(poolPoll);

        if (callback != null) {
            try {
                connectivity.unregisterNetworkCallback(callback);
            } catch (Exception ignored) {
            }
        }

        workers.shutdownNow();
        super.onDestroy();
    }
}
