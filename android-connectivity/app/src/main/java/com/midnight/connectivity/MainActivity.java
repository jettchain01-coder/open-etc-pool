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
import android.view.Gravity;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class MainActivity extends Activity {
    private static final int BLACK = Color.rgb(5, 7, 9);
    private static final int GRAPHITE = Color.rgb(17, 21, 25);
    private static final int SILVER = Color.rgb(232, 237, 241);
    private static final int MUTED = Color.rgb(139, 151, 161);
    private static final int CYAN = Color.rgb(65, 211, 235);
    private static final int MINT = Color.rgb(111, 225, 184);

    private ConnectivityManager connectivity;
    private ConnectivityManager.NetworkCallback callback;
    private final ExecutorService workers = Executors.newFixedThreadPool(2);
    private TextView output;
    private volatile boolean alive = true;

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
                "ETHEREUM CLASSIC  ·  MINING OPERATIONS", MUTED, 11);
        subtitle.setPadding(0, dp(5), 0, dp(22));
        content.addView(subtitle);

        LinearLayout status = card();
        TextView statusTitle = label("POOL CONNECTION", MUTED, 10);
        status.addView(statusTitle);

        TextView statusValue = label("NOT CONNECTED", CYAN, 16);
        statusValue.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        statusValue.setPadding(0, dp(8), 0, dp(5));
        status.addView(statusValue);

        status.addView(label(
                "Live pool telemetry will appear when a verified feed is connected.",
                MUTED, 12));
        content.addView(status);

        TextView section = label("MINING INTELLIGENCE", SILVER, 12);
        section.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        section.setPadding(0, dp(24), 0, dp(10));
        content.addView(section);

        LinearLayout metrics = new LinearLayout(this);
        metrics.setOrientation(LinearLayout.HORIZONTAL);
        metrics.addView(metric("—", "HASHRATE"));
        metrics.addView(metric("—", "ACCEPTED"));
        metrics.addView(metric("—", "WORKERS"));
        content.addView(metrics);

        TextView pending = label(
                "AWAITING VERIFIED POOL DATA  ·  NO SIMULATED METRICS",
                MUTED, 10);
        pending.setPadding(0, dp(10), 0, dp(4));
        content.addView(pending);

        TextView networkTitle = label("NETWORK INTELLIGENCE", SILVER, 12);
        networkTitle.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        networkTitle.setPadding(0, dp(25), 0, dp(10));
        content.addView(networkTitle);

        LinearLayout networkCard = card();
        networkCard.addView(label(
                "DEVICE CONNECTIVITY", CYAN, 10));

        output = label("Checking available networks...", SILVER, 13);
        output.setPadding(0, dp(12), 0, 0);
        networkCard.addView(output);
        content.addView(networkCard);

        Button refresh = new Button(this);
        refresh.setText("REFRESH NETWORK STATUS");
        refresh.setTextColor(BLACK);
        refresh.setTextSize(12);
        refresh.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        refresh.setAllCaps(true);
        refresh.setBackground(round(CYAN, 12));
        refresh.setOnClickListener(v -> refreshNetworks());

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
                + "Connected diagnostics and verified data only.",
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
                "MIDNIGHT 2030  ·  ANDROID FOUNDATION",
                MUTED, 10);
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
    }

    private LinearLayout metric(String value, String name) {
        LinearLayout box = card();
        LinearLayout.LayoutParams params =
                new LinearLayout.LayoutParams(0,
                        LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        params.setMargins(dp(3), 0, dp(3), 0);
        box.setLayoutParams(params);

        TextView number = label(value, CYAN, 22);
        number.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        box.addView(number);

        TextView caption = label(name, MUTED, 9);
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
