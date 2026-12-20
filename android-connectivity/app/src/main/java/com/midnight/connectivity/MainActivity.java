package com.midnight.connectivity;

import android.app.Activity;
import android.content.Context;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.os.Bundle;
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
    private ConnectivityManager connectivity;
    private ConnectivityManager.NetworkCallback callback;
    private final ExecutorService workers = Executors.newFixedThreadPool(2);
    private TextView output;
    private volatile boolean alive = true;

    @Override
    public void onCreate(Bundle state) {
        super.onCreate(state);

        connectivity = (ConnectivityManager)
                getSystemService(Context.CONNECTIVITY_SERVICE);

        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);
        page.setPadding(28, 28, 28, 28);

        TextView heading = new TextView(this);
        heading.setText("MIDNIGHT 2030 | CONNECTIVITY");
        heading.setTextSize(20);
        page.addView(heading);

        TextView note = new TextView(this);
        note.setText(
                "Read-only network diagnostics. No network settings are changed."
        );
        note.setPadding(0, 12, 0, 18);
        page.addView(note);

        Button refresh = new Button(this);
        refresh.setText("REFRESH NETWORK STATUS");
        refresh.setOnClickListener(v -> refreshNetworks());
        page.addView(refresh);

        output = new TextView(this);
        output.setTextSize(15);
        output.setPadding(0, 18, 0, 0);

        ScrollView scroll = new ScrollView(this);
        scroll.addView(output);
        page.addView(scroll, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f));

        setContentView(page);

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

        runOnUiThread(() -> output.setText(
                "Checking available networks independently...\n"));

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
            final String validation =
                    caps.hasCapability(
                            NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                    ? "VALIDATED" : "NOT VALIDATED";

            runOnUiThread(() ->
                    output.append("\n" + kind + "\nAndroid: "
                            + validation + "\n"));

            workers.execute(() -> {
                String result = probe(network);

                if (alive) {
                    runOnUiThread(() ->
                            output.append(kind
                                    + " independent probe: "
                                    + result + "\n"));
                }
            });
        }

        if (found == 0) {
            runOnUiThread(() -> output.setText(
                    "No available Wi-Fi or cellular network "
                    + "with INTERNET capability.\n"));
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
