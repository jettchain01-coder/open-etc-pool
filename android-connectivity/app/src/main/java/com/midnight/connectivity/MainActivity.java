package com.midnight.connectivity;

import androidx.fragment.app.FragmentActivity;
import com.midnight.connectivity.jett.JettOpenAiCompatibleProvider;
import com.midnight.connectivity.jett.JettConversationStore;
import com.midnight.connectivity.jett.JettCore;
import androidx.biometric.BiometricPrompt;
import androidx.core.content.ContextCompat;
import android.Manifest;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.speech.RecognitionListener;
import android.speech.RecognizerIntent;
import android.speech.SpeechRecognizer;
import android.speech.tts.TextToSpeech;
import android.speech.tts.Voice;
import android.view.Gravity;
import android.text.Editable;
import android.text.TextWatcher;
import android.text.InputType;
import android.view.View;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ImageView;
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
import java.util.Locale;
import java.util.ArrayList;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;

/**
 * MIDNIGHT Android command-centre foundation.
 * All displayed pool/network figures come from the public read-only API.
 * Wallet balances, individual worker identities and AI model answers are
 * intentionally not fabricated; those integrations require their own sources.
 */
public final class MainActivity extends FragmentActivity {
    private static final int BLACK = Color.rgb(5, 7, 9);
    private static final int PANEL = Color.rgb(17, 21, 25);
    private static final int PANEL_ALT = Color.rgb(23, 29, 34);
    private static final int WHITE = Color.rgb(235, 240, 244);
    private static final int MUTED = Color.rgb(139, 151, 161);
    private static final int CYAN = Color.rgb(65, 211, 235);
    private static final int MINT = Color.rgb(111, 225, 184);
    private static final int GOLD = Color.rgb(211, 184, 133);
    private static final String API = "https://midnightetc.pages.dev/api/";
    private static final String[] NAV_KEYS = {"COMMAND", "OPERATIONS", "ECOSYSTEM", "JETT", "SETTINGS"};
    private static final long POLL_MS = 15000L;

    private final Handler handler = new Handler(Looper.getMainLooper());
    private final ExecutorService io = Executors.newFixedThreadPool(3);
    private final AtomicBoolean jettBusy = new AtomicBoolean(false);
    private JettCore jettCore;

    // JETT native voice intelligence.
    private TextToSpeech jettTts;
    private SpeechRecognizer jettRecognizer;
    private EditText jettComposer;
    private TextView jettVoiceStatus;
    private TextView jettAutoSpeakControl;
    private String jettLastAnswer = "";
    private String jettPendingSpeech = "";
    private boolean jettTtsReady = false;

    private final AtomicBoolean statsBusy = new AtomicBoolean(false);
    private final AtomicBoolean minersBusy = new AtomicBoolean(false);
    private final AtomicBoolean blocksBusy = new AtomicBoolean(false);
    private final AtomicBoolean accountBusy = new AtomicBoolean(false);
    private volatile JSONObject accountSnapshot;
    private volatile String walletAddress = "";
    private volatile String walletAddressDraft = "";
    private volatile String accountStatus = "No pool account connected.";
    private EditText walletAddressInput;

    private volatile JSONObject minerRecords = new JSONObject();
    private volatile JSONArray candidateRecords;
    private volatile JSONArray immatureRecords;
    private volatile JSONArray maturedRecords;
    private volatile int blockCandidateCount = -1;
    private volatile int blockImmatureCount = -1;
    private volatile int blockMaturedCount = -1;

    private ConnectivityManager connectivity;
    private ConnectivityManager.NetworkCallback networkCallback;
    private LinearLayout appRoot;
    private LinearLayout pageBody;
    private LinearLayout navigationBar;
    private TextView feedBadge;
    private TextView poolHashrate;
    private TextView homeFeedState;
    private TextView minersOnline;
    private TextView commandOnlineValue;
    private TextView commandOfflineValue;
    private TextView commandWorkerState;
    private TextView commandFeedOverview;
    private TextView commandActivityTimeline;
    private final ArrayList<String> commandActivityEvents = new ArrayList<>();
    private TextView maturedBlocks;
    private TextView immatureBlocks;
    private TextView candidates;
    private TextView networkHeight;
    private TextView networkDifficulty;
    private TextView lastUpdated;
    private TextView minerSummary;
    private TextView blockSummary;
    private TextView networkSummary;
    private TextView jettSummary;
    private TextView commandBriefing;
    private TextView commandEnvironmentStatus;
    private TextView networkStatusText;
    private String networkStatus = "Checking Android connectivity...";

    private volatile boolean alive = true;
    private boolean hasStats = false;
    private boolean hasMiners = false;
    private boolean statsFresh = false;
    private boolean minersFresh = false;
    private JSONObject previousMinerSnapshot = null;
    private String jettLatestEvent = "";
    private LinearLayout jettEventCard;
    private TextView jettEventText;

    // Direct-edition device miner dashboard state.
    private EditText deviceMinerWalletInput;
    private EditText deviceMinerHostInput;
    private EditText deviceMinerPortInput;
    private EditText deviceMinerPasswordInput;
    private TextView deviceMinerStateText;
    private TextView deviceMinerRateText;
    private TextView deviceMinerStatsText;
    private TextView deviceMinerDetailsText;
    private String pendingMinerWallet = "";
    private String pendingMinerHost = "";
    private String pendingMinerPort = "";
    private String pendingMinerPassword = "";
    private boolean pendingMinerPermissionStart = false;
    private static final int DEVICE_MINER_NOTIFICATION_PERMISSION = 7302;

    private final Runnable deviceMinerRefresh = new Runnable() {
        @Override public void run() {
            if (!alive || !sessionUnlocked || !"MINING".equals(activePage)) return;
            refreshDeviceMinerPanel();
            handler.postDelayed(this, 2000L);
        }
    };
    private boolean hasBlocks = false;
    private boolean blocksFresh = false;
    private String activePage = "HOME";
    private MidnightEnvironment currentEnvironment = MidnightEnvironment.COMMAND;
    private String feedMessage = "CONNECTING TO VERIFIED FEED";
    private double currentHashrate = Double.NaN;
    private int currentMiners = -1;
    private int currentMatured = -1;
    private int currentImmature = -1;
    private int currentCandidates = -1;
    private int onlineMiners = -1;
    private int offlineMiners = -1;
    private long currentHeight = 0L;
    private String currentDifficulty = "Unavailable";
    private long lastSnapshotTime = 0L;

    private static final long LOCK_AFTER_MS = 50000L;
    private volatile boolean sessionUnlocked = false;
    private boolean backgrounded = false;
    private boolean authInProgress = false;
    private long backgroundStartedAt = 0L;
    private TextView lockStatusText;

    private final Runnable poll = new Runnable() {
        @Override public void run() {
            if (!alive || !sessionUnlocked) return;
            fetchStats();
            fetchMiners();
            fetchBlocks();
            handler.postDelayed(this, POLL_MS);
        }
    };

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        SharedPreferences accountPrefs = getSharedPreferences("midnight_account", MODE_PRIVATE);
        walletAddress = accountPrefs.getString("watch_address", "");
        walletAddressDraft = walletAddress;
        getWindow().setStatusBarColor(BLACK);
        getWindow().setNavigationBarColor(BLACK);
        getWindow().getDecorView().setSystemUiVisibility(0);
        connectivity = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
        boolean onboardingComplete = getSharedPreferences("midnight_onboarding", MODE_PRIVATE)
                .getBoolean("complete", false);
        if (onboardingComplete) {
            sessionUnlocked = false;
            showLockScreen();
        } else {
            renderWelcome();
        }
    }

    private void startProtectedServices() {
        if (!alive || !sessionUnlocked) return;
        handler.removeCallbacks(poll);
        registerNetworkMonitor();
        fetchStats();
        fetchMiners();
        fetchBlocks();

        if (!walletAddress.isEmpty()) {
            accountStatus = "Saved public address restored. Refreshing pool account…";
            walletAddressDraft = walletAddress;
            handler.postDelayed(() -> {
                if (alive && sessionUnlocked && !walletAddress.isEmpty()) {
                    connectPoolAccount();
                }
            }, 700L);
        }
        handler.postDelayed(poll, POLL_MS);
    }

    private void stopProtectedServices() {
        handler.removeCallbacks(poll);
        handler.removeCallbacks(deviceMinerRefresh);
        unregisterNetworkMonitor();
    }

    private void showLockScreen() {
        appRoot = new LinearLayout(this);
        appRoot.setOrientation(LinearLayout.VERTICAL);
        appRoot.setGravity(Gravity.CENTER);
        appRoot.setPadding(dp(28), dp(30), dp(28), dp(30));
        appRoot.setBackgroundColor(BLACK);

        ImageView emblem = new ImageView(this);
        emblem.setImageResource(R.drawable.midnight_pool_emblem);
        emblem.setScaleType(ImageView.ScaleType.FIT_CENTER);
        emblem.setContentDescription("Official MIDNIGHT POOL lunar mining emblem");
        LinearLayout.LayoutParams emblemParams =
                new LinearLayout.LayoutParams(dp(220), dp(220));
        appRoot.addView(emblem, emblemParams);

        TextView descriptor = text("ETHEREUM CLASSIC  •  MAINNET", CYAN, 10);
        descriptor.setGravity(Gravity.CENTER);
        descriptor.setLetterSpacing(0.12f);
        LinearLayout.LayoutParams descriptorParams =
                new LinearLayout.LayoutParams(-1, -2);
        descriptorParams.topMargin = dp(12);
        appRoot.addView(descriptor, descriptorParams);

        TextView heading = text("YOUR SESSION IS PROTECTED", WHITE, 15);
        heading.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        heading.setGravity(Gravity.CENTER);
        LinearLayout.LayoutParams headingParams =
                new LinearLayout.LayoutParams(-1, -2);
        headingParams.topMargin = dp(38);
        appRoot.addView(heading, headingParams);

        TextView detail = text(
                "Authenticate with your device biometrics or secure screen lock to continue.",
                MUTED, 13);
        detail.setGravity(Gravity.CENTER);
        detail.setLineSpacing(dp(5), 1f);
        LinearLayout.LayoutParams detailParams =
                new LinearLayout.LayoutParams(-1, -2);
        detailParams.topMargin = dp(12);
        appRoot.addView(detail, detailParams);

        lockStatusText = text("SECURE SESSION LOCKED", GOLD, 11);
        lockStatusText.setGravity(Gravity.CENTER);
        LinearLayout.LayoutParams statusParams =
                new LinearLayout.LayoutParams(-1, -2);
        statusParams.topMargin = dp(24);
        appRoot.addView(lockStatusText, statusParams);

        Button unlock = new Button(this);
        unlock.setText("UNLOCK MIDNIGHT");
        unlock.setTextColor(BLACK);
        unlock.setTextSize(12);
        unlock.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        unlock.setAllCaps(true);
        unlock.setBackground(round(CYAN, 14, CYAN));
        LinearLayout.LayoutParams buttonParams =
                new LinearLayout.LayoutParams(-1, dp(54));
        buttonParams.topMargin = dp(24);
        appRoot.addView(unlock, buttonParams);
        unlock.setOnClickListener(v -> authenticateSession());

        setContentView(appRoot);
    }

    private void authenticateSession() {
        if (!alive || sessionUnlocked || authInProgress) return;
        authInProgress = true;
        if (lockStatusText != null) {
            lockStatusText.setText("WAITING FOR DEVICE AUTHENTICATION");
        }

        BiometricPrompt prompt = new BiometricPrompt(
                this,
                ContextCompat.getMainExecutor(this),
                new BiometricPrompt.AuthenticationCallback() {
                    @Override
                    public void onAuthenticationError(int errorCode, CharSequence message) {
                        authInProgress = false;
                        if (!alive || sessionUnlocked) return;
                        if (lockStatusText != null) {
                            lockStatusText.setText("AUTHENTICATION REQUIRED  ·  " + message);
                        }
                    }

                    @Override
                    public void onAuthenticationFailed() {
                        if (lockStatusText != null) {
                            lockStatusText.setText("NOT RECOGNIZED  ·  TRY AGAIN");
                        }
                    }

                    @Override
                    public void onAuthenticationSucceeded(
                            BiometricPrompt.AuthenticationResult result) {
                        authInProgress = false;
                        if (!alive) return;
                        sessionUnlocked = true;
                        backgrounded = false;
                        buildShell();
                        renderPage();
                        startProtectedServices();
                    }
                });

        BiometricPrompt.PromptInfo info = new BiometricPrompt.PromptInfo.Builder()
                .setTitle("Unlock MIDNIGHT")
                .setSubtitle("Verify your identity to access your secure session")
                .setDeviceCredentialAllowed(true)
                .build();

        try {
            prompt.authenticate(info);
        } catch (Exception e) {
            authInProgress = false;
            if (lockStatusText != null) {
                lockStatusText.setText("DEVICE AUTHENTICATION UNAVAILABLE");
            }
        }
    }

    @Override protected void onStart() {
        super.onStart();
        if (!alive) return;

        boolean onboardingComplete = getSharedPreferences("midnight_onboarding", MODE_PRIVATE)
                .getBoolean("complete", false);

        if (!onboardingComplete) return;

        if (backgrounded && SystemClock.elapsedRealtime() - backgroundStartedAt > LOCK_AFTER_MS) {
            sessionUnlocked = false;
            stopProtectedServices();
            showLockScreen();
        }
        backgrounded = false;

        if (sessionUnlocked) {
            startProtectedServices();
        }

        if (!sessionUnlocked && !authInProgress) {
            authenticateSession();
        }
    }

    @Override protected void onStop() {
        if (sessionUnlocked && !authInProgress) {
            backgroundStartedAt = SystemClock.elapsedRealtime();
            backgrounded = true;
            stopProtectedServices();
        }
        super.onStop();
    }

    private void renderWelcome() {
        renderIntroduction(true);
    }

    private void renderIntroduction(boolean firstRun) {
        renderIntroductionPage(firstRun, 0);
    }

    private void renderIntroductionPage(boolean firstRun, int page) {
        final String[] systems = {
                "MIDNIGHT POOL",
                "MIDNIGHT WALLET",
                "MIDNIGHT NETWORK",
                "JETT INTELLIGENCE",
                "MIDNIGHT SOCIAL",
                "MIDNIGHT COMMAND"
        };

        final String[] labels = {
                "REAL ETC MAINNET MINING",
                "ACCOUNT AND ASSET VISIBILITY",
                "INFRASTRUCTURE INTELLIGENCE",
                "INDEPENDENT AI COMPANION",
                "COMMUNITY AND PARTICIPATION",
                "YOUR INTELLIGENCE HEADQUARTERS"
        };

        final String[] descriptions = {
                "Connect to Ethereum Classic Mainnet mining. Follow workers, shares, block progress, matured rewards and verified pool activity.",
                "Keep your mining account and public-address activity in view. Account visibility is the foundation for a more complete wallet experience.",
                "Understand the network behind the pool with node health, blockchain information and infrastructure status.",
                "Meet JETT: an independent MIDNIGHT intelligence companion for conversation, reasoning, planning and multilingual assistance.",
                "Bring miners and the wider MIDNIGHT community together through identity, participation, referrals and shared progress.",
                "One connected environment for pool intelligence, account visibility, network health, JETT and the MIDNIGHT ecosystem."
        };

        final String[] symbols = {
                "◉", "◇", "⌁", "✦", "◎", "M"
        };

        int index = Math.max(0, Math.min(page, systems.length - 1));

        appRoot = new LinearLayout(this);
        appRoot.setOrientation(LinearLayout.VERTICAL);
        appRoot.setGravity(Gravity.CENTER);
        appRoot.setPadding(dp(25), dp(25), dp(25), dp(22));
        appRoot.setBackgroundColor(BLACK);

        TextView topLabel = text("MIDNIGHT  /  THE CONNECTED ECOSYSTEM", CYAN, 9);
        topLabel.setGravity(Gravity.CENTER);
        topLabel.setLetterSpacing(0.10f);
        appRoot.addView(topLabel, new LinearLayout.LayoutParams(-1, -2));

        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setGravity(Gravity.CENTER);
        content.setPadding(dp(5), dp(15), dp(5), dp(15));

        TextView emblem = text(symbols[index], WHITE, 49);
        emblem.setGravity(Gravity.CENTER);
        emblem.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        emblem.setBackground(round(PANEL_ALT, 28, CYAN));
        LinearLayout.LayoutParams emblemParams =
                new LinearLayout.LayoutParams(dp(112), dp(112));
        emblemParams.bottomMargin = dp(25);
        content.addView(emblem, emblemParams);

        TextView counter = text(
                String.format(Locale.US, "%02d  /  06", index + 1), MINT, 10);
        counter.setGravity(Gravity.CENTER);
        counter.setLetterSpacing(0.14f);
        content.addView(counter);

        TextView title = text(systems[index], WHITE, 23);
        title.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        title.setGravity(Gravity.CENTER);
        title.setLetterSpacing(0.04f);
        LinearLayout.LayoutParams titleParams =
                new LinearLayout.LayoutParams(-1, -2);
        titleParams.topMargin = dp(13);
        content.addView(title, titleParams);

        TextView label = text(labels[index], CYAN, 9);
        label.setGravity(Gravity.CENTER);
        label.setLetterSpacing(0.09f);
        LinearLayout.LayoutParams labelParams =
                new LinearLayout.LayoutParams(-1, -2);
        labelParams.topMargin = dp(13);
        content.addView(label, labelParams);

        TextView description = text(descriptions[index], MUTED, 13);
        description.setGravity(Gravity.CENTER);
        description.setLineSpacing(dp(6), 1f);
        LinearLayout.LayoutParams descriptionParams =
                new LinearLayout.LayoutParams(-1, -2);
        descriptionParams.topMargin = dp(17);
        content.addView(description, descriptionParams);

        TextView progress = text(
                "INTRODUCTION  " + String.format(Locale.US, "%02d / 06", index + 1),
                index == 5 ? MINT : CYAN, 10);
        progress.setGravity(Gravity.CENTER);
        LinearLayout.LayoutParams progressParams =
                new LinearLayout.LayoutParams(-1, -2);
        progressParams.topMargin = dp(27);
        content.addView(progress, progressParams);

        appRoot.addView(content, new LinearLayout.LayoutParams(-1, 0, 1f));

        Button primary = new Button(this);
        primary.setText(index == 5 ? "ENTER MIDNIGHT" : "CONTINUE  →");
        primary.setTextColor(BLACK);
        primary.setTextSize(12);
        primary.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        primary.setAllCaps(true);
        primary.setBackground(round(CYAN, 14, CYAN));
        appRoot.addView(primary, new LinearLayout.LayoutParams(-1, dp(54)));

        primary.setOnClickListener(v -> {
            if (index < 5) {
                renderIntroductionPage(firstRun, index + 1);
            } else {
                finishIntroduction(firstRun, false);
            }
        });

        LinearLayout secondaryRow = new LinearLayout(this);
        secondaryRow.setGravity(Gravity.CENTER);
        secondaryRow.setOrientation(LinearLayout.HORIZONTAL);

        if (index > 0) {
            Button back = new Button(this);
            back.setText("← BACK");
            back.setTextColor(WHITE);
            back.setTextSize(10);
            back.setAllCaps(true);
            back.setBackground(round(PANEL_ALT, 12, PANEL_ALT));
            secondaryRow.addView(back, new LinearLayout.LayoutParams(0, dp(46), 1f));
            back.setOnClickListener(v ->
                    renderIntroductionPage(firstRun, index - 1));
        }

        if (firstRun || index < 5) {
            Button skip = new Button(this);
            skip.setText(firstRun ? "SKIP INTRODUCTION" : "CLOSE INTRODUCTION");
            skip.setTextColor(MUTED);
            skip.setTextSize(9);
            skip.setAllCaps(true);
            skip.setBackgroundColor(Color.TRANSPARENT);
            LinearLayout.LayoutParams skipParams =
                    new LinearLayout.LayoutParams(0, dp(46), 1f);
            if (index > 0) skipParams.leftMargin = dp(8);
            secondaryRow.addView(skip, skipParams);
            skip.setOnClickListener(v -> finishIntroduction(firstRun, false));
        }

        if (firstRun && index == 5) {
            Button connect = new Button(this);
            connect.setText("CONNECT ACCOUNT");
            connect.setTextColor(WHITE);
            connect.setTextSize(9);
            connect.setAllCaps(true);
            connect.setBackground(round(PANEL_ALT, 12, PANEL_ALT));
            LinearLayout.LayoutParams connectParams =
                    new LinearLayout.LayoutParams(0, dp(46), 1f);
            connectParams.leftMargin = dp(8);
            secondaryRow.addView(connect, connectParams);
            connect.setOnClickListener(v -> finishIntroduction(true, true));
        }

        LinearLayout.LayoutParams secondaryParams =
                new LinearLayout.LayoutParams(-1, -2);
        secondaryParams.topMargin = dp(8);
        appRoot.addView(secondaryRow, secondaryParams);

        setContentView(appRoot);
    }

    private void finishIntroduction(boolean firstRun, boolean connectAccount) {
        if (firstRun) {
            enterApp(connectAccount);
            return;
        }

        buildShell();
        renderPage();
    }

    private void enterApp(boolean connectAccount) {
        getSharedPreferences("midnight_onboarding", MODE_PRIVATE)
                .edit().putBoolean("complete", true).apply();
        activePage = connectAccount ? "WALLET" : "HOME";
        sessionUnlocked = true;
        backgrounded = false;
        buildShell();
        renderPage();
        startProtectedServices();
    }

    private void buildShell() {
        appRoot = new LinearLayout(this);
        appRoot.setOrientation(LinearLayout.VERTICAL);
        appRoot.setBackgroundColor(BLACK);

        LinearLayout header = new LinearLayout(this);
        header.setOrientation(LinearLayout.VERTICAL);
        header.setPadding(dp(22), dp(17), dp(22), dp(14));
        header.setBackgroundColor(BLACK);

        LinearLayout brandRow = new LinearLayout(this);
        brandRow.setGravity(Gravity.CENTER_VERTICAL);
        TextView brand = text("MIDNIGHT", WHITE, 19);
        brand.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        brand.setLetterSpacing(0.13f);
        brandRow.addView(brand, new LinearLayout.LayoutParams(0, -2, 1f));
        feedBadge = text("●  CONNECTING", CYAN, 9);
        feedBadge.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        feedBadge.setLetterSpacing(0.06f);
        brandRow.addView(feedBadge);
        header.addView(brandRow);

        TextView sub = text("ETHEREUM CLASSIC  /  MINING INTELLIGENCE", MUTED, 9);
        sub.setLetterSpacing(0.12f);
        sub.setPadding(0, dp(6), 0, 0);
        header.addView(sub);

        jettEventCard = new LinearLayout(this);
        jettEventCard.setOrientation(LinearLayout.VERTICAL);
        jettEventCard.setPadding(dp(14), dp(11), dp(14), dp(11));
        jettEventCard.setBackgroundColor(PANEL);
        LinearLayout.LayoutParams eventParams = new LinearLayout.LayoutParams(
            -1, -2);
        eventParams.topMargin = dp(13);
        jettEventCard.setVisibility(View.GONE);

        TextView eventLabel = text("JETT  /  NETWORK EVENT", CYAN, 9);
        eventLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        eventLabel.setLetterSpacing(0.10f);
        jettEventCard.addView(eventLabel);

        jettEventText = text("", WHITE, 12);
        jettEventText.setPadding(0, dp(7), 0, dp(9));
        jettEventCard.addView(jettEventText);

        Button askJett = new Button(this);
        askJett.setText("ASK JETT");
        askJett.setTextColor(CYAN);
        askJett.setOnClickListener(v -> {
            activePage = "JETT";
            renderPage();
        });
        jettEventCard.addView(askJett);
        header.addView(jettEventCard, eventParams);

        if (!jettLatestEvent.isEmpty()) {
            jettEventText.setText(jettLatestEvent);
            jettEventCard.setVisibility(View.VISIBLE);
        }

        appRoot.addView(header);

        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        pageBody = new LinearLayout(this);
        pageBody.setOrientation(LinearLayout.VERTICAL);
        pageBody.setPadding(dp(20), dp(5), dp(20), dp(24));
        scroll.addView(pageBody);
        appRoot.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1f));

        LinearLayout nav = new LinearLayout(this);
        navigationBar = nav;
        nav.setOrientation(LinearLayout.HORIZONTAL);
        nav.setGravity(Gravity.CENTER);
        nav.setPadding(dp(5), dp(8), dp(5), dp(8));
        nav.setBackground(round(PANEL, 18));
        String[][] items = {
                {"COMMAND", "⌂"}, {"OPERATIONS", "◈"},
                {"ECOSYSTEM", "◇"}, {"JETT", "✳"}, {"SETTINGS", "⚙"}
        };
        for (String[] item : items) {
            final String key = item[0];
            LinearLayout tab = new LinearLayout(this);
            tab.setOrientation(LinearLayout.VERTICAL);
            tab.setGravity(Gravity.CENTER);
            tab.setPadding(dp(3), dp(4), dp(3), dp(4));
            TextView glyph = text(item[1], key.equals(activePage) ? CYAN : MUTED, 18);
            glyph.setGravity(Gravity.CENTER);
            TextView label = text(key, key.equals(activePage) ? WHITE : MUTED, 8);
            label.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
            label.setGravity(Gravity.CENTER);
            tab.addView(glyph);
            tab.addView(label);
            tab.setOnClickListener(v -> {
                activePage = MidnightEnvironment.valueOf(key).defaultPage();
                renderPage();
            });
            nav.addView(tab, new LinearLayout.LayoutParams(0, -2, 1f));
        }
        LinearLayout.LayoutParams navParams = new LinearLayout.LayoutParams(-1, -2);
        navParams.setMargins(dp(14), dp(5), dp(14), dp(10));
        appRoot.addView(nav, navParams);
        setContentView(appRoot);
    }

    private void renderOperationsNavigation() {
        LinearLayout tabs = new LinearLayout(this);
        tabs.setOrientation(LinearLayout.HORIZONTAL);
        tabs.setGravity(Gravity.CENTER);
        tabs.setPadding(dp(5), dp(5), dp(5), dp(5));
        tabs.setBackground(round(PANEL, 12));

        String[] pages = {"MINING", "BLOCKS", "NETWORK"};
        for (String page : pages) {
            TextView tab = text(
                    page,
                    page.equals(activePage) ? CYAN : MUTED,
                    9);
            tab.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
            tab.setGravity(Gravity.CENTER);
            tab.setPadding(dp(8), dp(11), dp(8), dp(11));
            tab.setOnClickListener(v -> {
                activePage = page;
                renderPage();
            });
            tabs.addView(tab, new LinearLayout.LayoutParams(0, -2, 1f));
        }

        LinearLayout.LayoutParams params =
                new LinearLayout.LayoutParams(-1, -2);
        params.bottomMargin = dp(14);
        pageBody.addView(tabs, params);
    }

    private void renderPage() {
        if (pageBody == null) return;
        handler.removeCallbacks(deviceMinerRefresh);
        pageBody.removeAllViews();
        currentEnvironment = MidnightEnvironment.fromLegacyPage(activePage);
        if (currentEnvironment == MidnightEnvironment.OPERATIONS) {
            renderOperationsNavigation();
        }
        switch (activePage) {
            case "MINING": renderMining(); break;
            case "BLOCKS": renderBlocks(); break;
            case "NETWORK": renderNetwork(); break;
            case "WALLET": renderWallet(); break;
            case "JETT": renderJett(); break;
            case "SETTINGS": renderSettings(); break;
            default: renderHome(); break;
        }
        updateHeader();
        updateNavigation();
    }

    private void updateNavigation() {
        if (navigationBar == null) return;
        for (int i = 0; i < navigationBar.getChildCount(); i++) {
            LinearLayout tab = (LinearLayout) navigationBar.getChildAt(i);
            boolean selected = NAV_KEYS[i].equals(currentEnvironment.name());
            ((TextView) tab.getChildAt(0)).setTextColor(selected ? CYAN : MUTED);
            ((TextView) tab.getChildAt(1)).setTextColor(selected ? WHITE : MUTED);
        }
    }

    private void renderHome() {
        pageTitle("COMMAND",
                "MIDNIGHT  /  Mainnet intelligence environment");

        // Compact network performance hero.
        LinearLayout hero = card();
        hero.setPadding(dp(16), dp(16), dp(16), dp(15));
        hero.setBackground(round(
                Color.rgb(10, 14, 17), 15, Color.rgb(43, 57, 63)));

        TextView eyebrow = text(
                "MIDNIGHT  /  MAINNET TELEMETRY", CYAN, 8);
        eyebrow.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        eyebrow.setLetterSpacing(0.11f);
        hero.addView(eyebrow);

        TextView heroTitle = text(
                "POOL HASHRATE", MUTED, 8);
        heroTitle.setLetterSpacing(0.11f);
        heroTitle.setPadding(0, dp(17), 0, 0);
        hero.addView(heroTitle);

        poolHashrate = text(
                formatHashrate(currentHashrate), WHITE, 30);
        poolHashrate.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        poolHashrate.setPadding(0, dp(2), 0, 0);
        hero.addView(poolHashrate);

        homeFeedState = text(
                hasStats ? "●  VERIFIED POOL SNAPSHOT"
                        : "●  AWAITING VERIFIED SNAPSHOT",
                hasStats ? MINT : GOLD, 8);
        homeFeedState.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        homeFeedState.setPadding(0, dp(7), 0, 0);
        hero.addView(homeFeedState);

        TextView heroNote = text(
                "Aggregate pool measurement. Individual worker performance is separate.",
                MUTED, 10);
        heroNote.setPadding(0, dp(9), 0, 0);
        hero.addView(heroNote);
        add(hero);

        // Premium command shortcuts.
        section("QUICK ACCESS");

        LinearLayout shortcuts = horizontal();

        String[][] destinations = {
                {"◈", "MINING", "MINING"},
                {"▤", "BLOCKS", "BLOCKS"},
                {"⌁", "NETWORK", "NETWORK"},
                {"◇", "ACCOUNT", "WALLET"}
        };

        for (String[] destination : destinations) {
            final String target = destination[2];

            LinearLayout action = card();
            action.setGravity(Gravity.CENTER);
            action.setPadding(dp(3), dp(10), dp(3), dp(9));
            action.setBackground(round(
                    PANEL_ALT, 12, Color.rgb(43, 57, 63)));
            action.setClickable(true);
            action.setFocusable(true);
            action.setContentDescription(
                    "Open " + destination[1]);

            TextView symbol = text(destination[0], CYAN, 19);
            symbol.setGravity(Gravity.CENTER);
            action.addView(symbol);

            TextView name = text(destination[1], WHITE, 7);
            name.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
            name.setGravity(Gravity.CENTER);
            name.setPadding(0, dp(5), 0, 0);
            action.addView(name);

            action.setOnClickListener(v -> {
                activePage = target;
                renderPage();
            });

            LinearLayout.LayoutParams actionParams =
                    new LinearLayout.LayoutParams(0, dp(76), 1f);
            actionParams.setMargins(dp(3), 0, dp(3), 0);
            shortcuts.addView(action, actionParams);
        }

        add(shortcuts);

        LinearLayout briefing = card();
        briefing.setPadding(dp(15), dp(14), dp(15), dp(14));
        briefing.setBackground(round(
                Color.rgb(12, 17, 20), 14, Color.rgb(39, 58, 61)));

        TextView briefingLabel = text(
                "COMMAND BRIEFING  /  VERIFIED OBSERVATIONS", MINT, 8);
        briefingLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        briefingLabel.setLetterSpacing(0.09f);
        briefing.addView(briefingLabel);

        commandBriefing = text(buildCommandBriefing(), WHITE, 11);
        commandBriefing.setPadding(0, dp(9), 0, 0);
        briefing.addView(commandBriefing);
        add(briefing);

        // Unified feed-integrity overview.
        LinearLayout feedIntegrity = card();
        feedIntegrity.setPadding(dp(15), dp(13), dp(15), dp(13));
        feedIntegrity.setBackground(round(
                Color.rgb(12, 17, 20), 14, Color.rgb(43, 57, 63)));

        TextView integrityLabel = text(
                "COMMAND DATA INTEGRITY  /  FEED STATUS", CYAN, 8);
        integrityLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        integrityLabel.setLetterSpacing(0.09f);
        feedIntegrity.addView(integrityLabel);

        commandFeedOverview = text(
                buildCommandFeedOverview(), WHITE, 10);
        commandFeedOverview.setPadding(0, dp(10), 0, 0);
        commandFeedOverview.setLineSpacing(dp(5), 1f);
        feedIntegrity.addView(commandFeedOverview);
        add(feedIntegrity);

        // Evidence-based operational activity timeline.
        LinearLayout activity = card();
        activity.setPadding(dp(15), dp(13), dp(15), dp(13));
        activity.setBackground(round(
                Color.rgb(12, 17, 20), 14, Color.rgb(43, 57, 63)));

        TextView activityLabel = text(
                "OPERATIONAL ACTIVITY  /  OBSERVED EVENTS", MINT, 8);
        activityLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        activityLabel.setLetterSpacing(0.09f);
        activity.addView(activityLabel);

        commandActivityTimeline = text(
                buildCommandActivityTimeline(), WHITE, 10);
        commandActivityTimeline.setPadding(0, dp(10), 0, 0);
        commandActivityTimeline.setLineSpacing(dp(5), 1f);
        activity.addView(commandActivityTimeline);
        add(activity);

        // Operational metrics.
        section("OPERATIONAL INTELLIGENCE");

        LinearLayout row1 = horizontal();
        row1.addView(metricCard(
                currentMiners >= 0 ? String.valueOf(currentMiners) : "—",
                "REGISTERED MINERS", CYAN), weighted());
        row1.addView(metricCard(
                currentMatured >= 0 ? String.valueOf(currentMatured) : "—",
                "MATURED BLOCKS", MINT), weighted());
        add(row1);

        LinearLayout row2 = horizontal();
        row2.addView(metricCard(
                currentImmature >= 0 ? String.valueOf(currentImmature) : "—",
                "IMMATURE BLOCKS", GOLD), weighted());
        row2.addView(metricCard(
                currentCandidates >= 0 ? String.valueOf(currentCandidates) : "—",
                "CANDIDATES", CYAN), weighted());
        add(row2);

        // Dedicated worker activity intelligence.
        LinearLayout workerActivity = horizontal();

        workerActivity.addView(metricCard(
                onlineMiners >= 0 ? String.valueOf(onlineMiners) : "—",
                "ONLINE WORKERS", MINT), weighted());

        workerActivity.addView(metricCard(
                offlineMiners >= 0 ? String.valueOf(offlineMiners) : "—",
                "OFFLINE WORKERS", GOLD), weighted());

        add(workerActivity);

        commandWorkerState = text(
                minersFresh ? "●  LIVE WORKER SNAPSHOT"
                        : hasMiners ? "●  LAST KNOWN WORKER DATA · STALE"
                        : "●  WAITING FOR WORKER SNAPSHOT",
                minersFresh ? MINT : GOLD, 8);
        commandWorkerState.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        commandWorkerState.setPadding(dp(4), dp(7), 0, dp(2));
        add(commandWorkerState);

        commandOnlineValue = metricNumber(workerActivity, 0);
        commandOfflineValue = metricNumber(workerActivity, 1);

        minersOnline = metricNumber(row1, 0);
        maturedBlocks = metricNumber(row1, 1);
        immatureBlocks = metricNumber(row2, 0);
        candidates = metricNumber(row2, 1);

        // Mainnet network pulse.
        section("NETWORK INTELLIGENCE");

        LinearLayout network = card();

        TextView networkLabel = text(
                "ETC MAINNET  /  NODE OBSERVATION", CYAN, 8);
        networkLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        networkLabel.setLetterSpacing(0.09f);
        network.addView(networkLabel);

        networkHeight = text(
                currentHeight > 0 ? longNumber(currentHeight) : "UNAVAILABLE",
                WHITE, 24);
        networkHeight.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        networkHeight.setPadding(0, dp(10), 0, dp(2));
        network.addView(networkHeight);

        TextView heightLabel = text(
                "LATEST REPORTED BLOCK HEIGHT", MUTED, 8);
        heightLabel.setLetterSpacing(0.09f);
        network.addView(heightLabel);

        networkDifficulty = text(
                "DIFFICULTY  /  " + currentDifficulty, WHITE, 10);
        networkDifficulty.setPadding(0, dp(12), 0, 0);
        network.addView(networkDifficulty);

        networkSummary = text(
                "Waiting for a verified network snapshot.", MUTED, 10);
        networkSummary.setPadding(0, dp(8), 0, 0);
        network.addView(networkSummary);
        add(network);

        // Pool and block lifecycle observations.
        section("SYSTEM OBSERVATIONS");

        LinearLayout status = card();

        TextView statusLabel = text("POOL OPERATIONS", CYAN, 8);
        statusLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        statusLabel.setLetterSpacing(0.10f);
        status.addView(statusLabel);

        minerSummary = text(
                "Miner telemetry is loading.", WHITE, 10);
        minerSummary.setPadding(0, dp(10), 0, dp(8));
        status.addView(minerSummary);

        View divider = new View(this);
        divider.setBackgroundColor(Color.rgb(39, 47, 53));
        status.addView(divider,
                new LinearLayout.LayoutParams(-1, dp(1)));

        blockSummary = text(
                "Block lifecycle data is loading.", MUTED, 10);
        blockSummary.setPadding(0, dp(9), 0, 0);
        status.addView(blockSummary);

        lastUpdated = text(
                "LAST UPDATE  /  WAITING", MUTED, 8);
        lastUpdated.setPadding(0, dp(12), 0, 0);
        status.addView(lastUpdated);
        add(status);

        // Cross-environment awareness.
        section("MIDNIGHT ENVIRONMENT STATUS");

        LinearLayout environment = card();
        environment.setPadding(dp(14), dp(13), dp(14), dp(13));
        environment.setBackground(round(
                Color.rgb(12, 17, 20), 14, Color.rgb(39, 58, 61)));

        TextView environmentLabel = text(
                "CONNECTED SYSTEMS  /  LIVE AVAILABILITY", MINT, 8);
        environmentLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        environmentLabel.setLetterSpacing(0.09f);
        environment.addView(environmentLabel);

        commandEnvironmentStatus = text(
                buildCommandEnvironmentStatus(), WHITE, 10);
        commandEnvironmentStatus.setPadding(0, dp(10), 0, 0);
        environment.addView(commandEnvironmentStatus);
        add(environment);

        // Contextual JETT intelligence.
        section("JETT  /  INTELLIGENCE");

        LinearLayout intelligence = card();
        intelligence.setPadding(dp(14), dp(13), dp(14), dp(13));
        intelligence.setBackground(round(
                Color.rgb(12, 17, 20), 14, Color.rgb(39, 58, 61)));

        TextView jettLabel = text(
                "INTELLIGENCE OFFICER", MINT, 8);
        jettLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        jettLabel.setLetterSpacing(0.10f);
        intelligence.addView(jettLabel);

        jettSummary = text(buildJettInsight(), WHITE, 10);
        jettSummary.setPadding(0, dp(8), 0, 0);
        intelligence.addView(jettSummary);

        TextView jettAction = text(
                "OPEN JETT  →", CYAN, 8);
        jettAction.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        jettAction.setPadding(0, dp(11), 0, 0);
        intelligence.addView(jettAction);

        intelligence.setOnClickListener(v -> {
            activePage = "JETT";
            renderPage();
        });
        intelligence.setClickable(true);
        add(intelligence);

        addRefreshButton();
        updateMetrics();
    }

    private void renderMining() {
        pageTitle("MINING OPERATIONS", "Live worker records reported by the MIDNIGHT pool.");

        LinearLayout hero = card();
        hero.addView(text("POOL HASHRATE", MUTED, 9));
        TextView rate = text(formatHashrate(currentHashrate), WHITE, 28);
        rate.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        rate.setPadding(0, dp(7), 0, dp(3));
        hero.addView(rate);
        hero.addView(text(currentMiners >= 0
                ? currentMiners + " registered pool miners"
                : "Miner count awaiting verified data", MUTED, 11));
        add(hero);

        section("WORKER HEALTH");
        LinearLayout row = horizontal();
        row.addView(metricCard(onlineMiners >= 0 ? String.valueOf(onlineMiners) : "—",
                "ONLINE", MINT), weighted());
        row.addView(metricCard(offlineMiners >= 0 ? String.valueOf(offlineMiners) : "—",
                "OFFLINE", GOLD), weighted());
        add(row);

        section("INDIVIDUAL MINERS");
        JSONObject records = minerRecords;
        if (!hasMiners) {
            LinearLayout waiting = card();
            waiting.addView(text("WAITING FOR WORKER FEED", WHITE, 12));
            waiting.addView(spacedText("Individual worker records have not yet been received.", MUTED));
            add(waiting);
        } else if (records.length() == 0) {
            LinearLayout empty = card();
            empty.addView(text("NO WORKER RECORDS", WHITE, 12));
            empty.addView(spacedText("The API returned a valid miner feed with no worker entries.", MUTED));
            add(empty);
        } else {
            java.util.Iterator<String> keys = records.keys();
            while (keys.hasNext()) {
                String wallet = keys.next();
                JSONObject miner = records.optJSONObject(wallet);
                if (miner == null) continue;

                boolean offline = miner.optBoolean("offline", true);
                double workerRate = miner.optDouble("hr", Double.NaN);
                long heartbeat = miner.optLong("lastBeat", 0L);

                LinearLayout item = card();
                LinearLayout heading = horizontal();
                TextView identity = text(shortWallet(wallet), WHITE, 12);
                identity.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
                heading.addView(identity, new LinearLayout.LayoutParams(0, -2, 1f));

                TextView state = text(offline ? "● OFFLINE" : "● ONLINE",
                        offline ? GOLD : MINT, 9);
                state.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
                heading.addView(state);
                item.addView(heading);

                TextView hash = text(formatHashrate(workerRate), CYAN, 22);
                hash.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
                hash.setPadding(0, dp(10), 0, dp(2));
                item.addView(hash);
                item.addView(text("REPORTED WORKER HASHRATE", MUTED, 8));

                item.addView(spacedText(heartbeat > 0
                        ? formatHeartbeat(heartbeat)
                        : "LAST SEEN  /  NOT REPORTED", MUTED));
                add(item);
            }
        }

        LinearLayout note = card();
        note.addView(text("TELEMETRY INTEGRITY", CYAN, 9));
        note.addView(spacedText(
                "Worker rates and online states are displayed exactly from the pool miner feed. "
                + "A zero reported rate is not replaced with an estimate from pool-wide hashrate.",
                MUTED));
        add(note);
        renderDeviceMinerPanel();
        addRefreshButton();
    }


    private boolean isDirectEdition() {
        return "direct".equalsIgnoreCase(BuildConfig.FLAVOR);
    }

    private void renderDeviceMinerPanel() {
        if (!isDirectEdition()) return;

        section("LOCAL DEVICE MINER");

        LinearLayout panel = card();
        panel.addView(text("NATIVE ETCHASH ENGINE", CYAN, 9));

        deviceMinerStateText = text("Checking device miner…", WHITE, 13);
        deviceMinerStateText.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        deviceMinerStateText.setPadding(0, dp(9), 0, dp(4));
        panel.addView(deviceMinerStateText);

        deviceMinerRateText = text("—", MINT, 25);
        deviceMinerRateText.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        panel.addView(deviceMinerRateText);
        panel.addView(text("DEVICE HASHRATE  /  NATIVE TELEMETRY", MUTED, 8));

        deviceMinerStatsText = spacedText("Shares: awaiting native telemetry", MUTED);
        panel.addView(deviceMinerStatsText);
        deviceMinerDetailsText = spacedText("Worker and thermal status: awaiting native telemetry", MUTED);
        panel.addView(deviceMinerDetailsText);

        panel.addView(spacedText(
                "This is the hashrate of this phone only. It is separate from pool-wide hashrate. "
                + "Mining starts only after you confirm the ETC Mainnet payout address.",
                MUTED));

        deviceMinerWalletInput = new EditText(this);
        deviceMinerWalletInput.setSingleLine(true);
        deviceMinerWalletInput.setTextColor(WHITE);
        deviceMinerWalletInput.setHintTextColor(MUTED);
        deviceMinerWalletInput.setHint("ETC Mainnet payout wallet (0x…)");
        deviceMinerWalletInput.setText(walletAddress);
        deviceMinerWalletInput.setInputType(InputType.TYPE_CLASS_TEXT);
        panel.addView(deviceMinerWalletInput);

        deviceMinerHostInput = new EditText(this);
        deviceMinerHostInput.setSingleLine(true);
        deviceMinerHostInput.setTextColor(WHITE);
        deviceMinerHostInput.setHintTextColor(MUTED);
        deviceMinerHostInput.setHint("Stratum host");
        deviceMinerHostInput.setText("openport.pw");
        panel.addView(deviceMinerHostInput);

        deviceMinerPortInput = new EditText(this);
        deviceMinerPortInput.setSingleLine(true);
        deviceMinerPortInput.setTextColor(WHITE);
        deviceMinerPortInput.setHintTextColor(MUTED);
        deviceMinerPortInput.setHint("Stratum port");
        deviceMinerPortInput.setInputType(InputType.TYPE_CLASS_NUMBER);
        deviceMinerPortInput.setText("22212");
        panel.addView(deviceMinerPortInput);

        deviceMinerPasswordInput = new EditText(this);
        deviceMinerPasswordInput.setSingleLine(true);
        deviceMinerPasswordInput.setTextColor(WHITE);
        deviceMinerPasswordInput.setHintTextColor(MUTED);
        deviceMinerPasswordInput.setHint("Stratum password (default x)");
        deviceMinerPasswordInput.setInputType(
                InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        deviceMinerPasswordInput.setText("x");
        panel.addView(deviceMinerPasswordInput);

        Button start = new Button(this);
        start.setText("CONFIRM WALLET & START DEVICE MINER");
        start.setTextColor(CYAN);
        start.setOnClickListener(v -> requestDeviceMinerStart());
        panel.addView(start);

        Button stop = new Button(this);
        stop.setText("STOP DEVICE MINER");
        stop.setTextColor(GOLD);
        stop.setOnClickListener(v -> stopDeviceMiner());
        panel.addView(stop);

        add(panel);
        refreshDeviceMinerPanel();
        handler.removeCallbacks(deviceMinerRefresh);
        handler.postDelayed(deviceMinerRefresh, 2000L);
    }

    private void refreshDeviceMinerPanel() {
        if (!isDirectEdition() || deviceMinerStateText == null) return;

        SharedPreferences prefs = getSharedPreferences(
                "midnight_device_miner", Context.MODE_PRIVATE);
        String serviceState = prefs.getString("state", "not_started");
        String raw = prefs.getString("telemetry", "");
        long updatedAt = prefs.getLong("updated_at", 0L);

        JSONObject telemetry = null;
        if (raw != null && !raw.isEmpty()) {
            try {
                telemetry = new JSONObject(raw);
            } catch (Exception ignored) {
                telemetry = null;
            }
        }

        String state = telemetry != null
                ? telemetry.optString("state", serviceState)
                : serviceState;
        deviceMinerStateText.setText("SERVICE  /  " + state.toUpperCase(Locale.US));

        if (telemetry == null) {
            deviceMinerRateText.setText("—");
            deviceMinerStatsText.setText(
                    "Native telemetry has not been received yet.");
            deviceMinerDetailsText.setText(
                    "Service state: " + serviceState
                    + (updatedAt > 0 ? " · Updated " + time(updatedAt) : ""));
            return;
        }

        double rate = telemetry.optDouble("hashrate", Double.NaN);
        long totalHashes = telemetry.optLong("totalHashes", 0L);
        long accepted = telemetry.optLong("acceptedShares", 0L);
        long rejected = telemetry.optLong("rejectedShares", 0L);
        long height = telemetry.optLong("jobHeight", 0L);
        int workers = telemetry.optInt("workers", 0);
        int thermalLimit = telemetry.optInt("thermalLimit", 0);
        long nativeUpdated = telemetry.optLong("lastUpdatedUnix", 0L);

        deviceMinerRateText.setText(formatHashrate(rate));
        deviceMinerStatsText.setText(
                "Accepted: " + longNumber(accepted)
                + "   Rejected: " + longNumber(rejected)
                + "\nTotal hashes: " + longNumber(totalHashes));

        String detail = "Workers: " + workers
                + "   Job height: " + (height > 0 ? longNumber(height) : "—")
                + "\nThermal safeguard: " + (thermalLimit > 0 ? "ACTIVE" : "not active");
        if (nativeUpdated > 0) {
            detail += "\nNative update: " + time(nativeUpdated * 1000L);
        } else if (updatedAt > 0) {
            detail += "\nService update: " + time(updatedAt);
        }
        deviceMinerDetailsText.setText(detail);
    }

    private void requestDeviceMinerStart() {
        if (!isDirectEdition()) return;

        String wallet = deviceMinerWalletInput == null
                ? "" : deviceMinerWalletInput.getText().toString().trim();
        String host = deviceMinerHostInput == null
                ? "" : deviceMinerHostInput.getText().toString().trim();
        String port = deviceMinerPortInput == null
                ? "" : deviceMinerPortInput.getText().toString().trim();
        String password = deviceMinerPasswordInput == null
                ? "x" : deviceMinerPasswordInput.getText().toString();

        if (!wallet.matches("(?i)^0x[0-9a-f]{40}$")) {
            deviceMinerStateText.setText(
                    "SETUP REQUIRED  /  Enter a valid ETC Mainnet wallet.");
            return;
        }
        if (host.isEmpty() || !port.matches("[0-9]{1,5}")) {
            deviceMinerStateText.setText("SETUP REQUIRED  /  Check Stratum host and port.");
            return;
        }
        try {
            int portNumber = Integer.parseInt(port);
            if (portNumber < 1 || portNumber > 65535) {
                deviceMinerStateText.setText("SETUP REQUIRED  /  Invalid Stratum port.");
                return;
            }
        } catch (NumberFormatException e) {
            deviceMinerStateText.setText("SETUP REQUIRED  /  Invalid Stratum port.");
            return;
        }

        // The Start button is the explicit confirmation of this payout address.
        pendingMinerWallet = wallet;
        pendingMinerHost = host;
        pendingMinerPort = port;
        pendingMinerPassword = password;
        pendingMinerPermissionStart = true;

        if (Build.VERSION.SDK_INT >= 33
                && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)
                != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(
                    new String[]{Manifest.permission.POST_NOTIFICATIONS},
                    DEVICE_MINER_NOTIFICATION_PERMISSION);
            deviceMinerStateText.setText(
                    "NOTIFICATION PERMISSION  /  Allow notifications before starting.");
            return;
        }
        launchDeviceMiner();
    }

    private void launchDeviceMiner() {
        if (!pendingMinerPermissionStart || !isDirectEdition()) return;
        pendingMinerPermissionStart = false;

        Intent intent = new Intent();
        intent.setClassName(
                getPackageName(),
                "com.midnight.connectivity.MidnightMinerService");
        intent.setAction("com.midnight.connectivity.action.START_MINER");
        intent.putExtra("miner_host", pendingMinerHost);
        intent.putExtra("miner_port", pendingMinerPort);
        intent.putExtra("miner_wallet", pendingMinerWallet);
        intent.putExtra("miner_password", pendingMinerPassword);

        try {
            ContextCompat.startForegroundService(this, intent);
            if (deviceMinerStateText != null) {
                deviceMinerStateText.setText("START REQUESTED  /  Waiting for native engine.");
            }
        } catch (Exception e) {
            if (deviceMinerStateText != null) {
                deviceMinerStateText.setText(
                        "START FAILED  /  " + e.getClass().getSimpleName());
            }
        }
    }

    private void stopDeviceMiner() {
        if (!isDirectEdition()) return;
        Intent intent = new Intent();
        intent.setClassName(
                getPackageName(),
                "com.midnight.connectivity.MidnightMinerService");
        intent.setAction("com.midnight.connectivity.action.STOP_MINER");
        try {
            startService(intent);
            if (deviceMinerStateText != null) {
                deviceMinerStateText.setText("STOP REQUESTED");
            }
        } catch (Exception e) {
            if (deviceMinerStateText != null) {
                deviceMinerStateText.setText(
                        "STOP FAILED  /  " + e.getClass().getSimpleName());
            }
        }
    }

    @Override
    public void onRequestPermissionsResult(
            int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);

        if (requestCode == 7303) {
            if (grantResults.length > 0
                    && grantResults[0] == PackageManager.PERMISSION_GRANTED) {
                startJettListening();
            } else {
                setJettVoiceStatus(
                        "MICROPHONE PERMISSION DENIED.", GOLD);
            }
            return;
        }

        if (requestCode != DEVICE_MINER_NOTIFICATION_PERMISSION) return;

        if (grantResults.length > 0
                && grantResults[0] == PackageManager.PERMISSION_GRANTED) {
            launchDeviceMiner();
        } else {
            pendingMinerPermissionStart = false;
            if (deviceMinerStateText != null) {
                deviceMinerStateText.setText(
                        "START CANCELLED  /  Notification permission was not granted.");
            }
        }
    }

    private void renderBlocks() {
        pageTitle("BLOCK LEDGER", "Observed block lifecycle records from the MIDNIGHT API.");

        LinearLayout summary = horizontal();
        summary.addView(metricCard(blockCandidateCount >= 0
                ? String.valueOf(blockCandidateCount) : "—", "CANDIDATES", CYAN), weighted());
        summary.addView(metricCard(blockImmatureCount >= 0
                ? String.valueOf(blockImmatureCount) : "—", "IMMATURE", GOLD), weighted());
        summary.addView(metricCard(blockMaturedCount >= 0
                ? String.valueOf(blockMaturedCount) : "—", "MATURED", MINT), weighted());
        add(summary);

        LinearLayout lifecycle = card();
        lifecycle.setPadding(dp(15), dp(14), dp(15), dp(14));
        lifecycle.setBackground(round(
                Color.rgb(12, 17, 20), 14, Color.rgb(43, 57, 63)));

        TextView lifecycleLabel = text(
                "LIFECYCLE CONTROL  /  EVIDENCE STATUS", CYAN, 8);
        lifecycleLabel.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        lifecycleLabel.setLetterSpacing(0.09f);
        lifecycle.addView(lifecycleLabel);

        TextView lifecycleFlow = text(
                "CANDIDATE  →  IMMATURE  →  MATURED", WHITE, 11);
        lifecycleFlow.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        lifecycleFlow.setPadding(0, dp(11), 0, dp(6));
        lifecycle.addView(lifecycleFlow);

        TextView lifecycleEvidence = text(
                buildBlockLifecycleOverview(), MUTED, 10);
        lifecycleEvidence.setLineSpacing(dp(5), 1f);
        lifecycle.addView(lifecycleEvidence);

        TextView payoutBoundary = text(
                "PAYOUT STATUS  /  NOT ESTABLISHED BY BLOCK COUNTS",
                GOLD, 8);
        payoutBoundary.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        payoutBoundary.setPadding(0, dp(12), 0, 0);
        lifecycle.addView(payoutBoundary);
        add(lifecycle);

        renderBlockGroup("CANDIDATE BLOCKS", candidateRecords, blockCandidateCount, CYAN);
        renderBlockGroup("IMMATURE BLOCKS", immatureRecords, blockImmatureCount, GOLD);
        renderBlockGroup("MATURED BLOCKS", maturedRecords, blockMaturedCount, MINT);

        LinearLayout integrity = card();
        integrity.addView(text("BLOCK & PAYOUT INTEGRITY", GOLD, 9));
        integrity.addView(spacedText(
                "A candidate is not proof of canonical acceptance. An immature block is not matured. "
                + "A matured block is not a wallet payout. Payouts require a separate verified payment record.",
                MUTED));
        add(integrity);
        addRefreshButton();
    }

    private String buildBlockLifecycleOverview() {
        if (!hasBlocks) {
            return "AWAITING VERIFIED BLOCK SNAPSHOT. Lifecycle counts and records "
                    + "will appear after the block feed responds.";
        }

        StringBuilder overview = new StringBuilder();
        overview.append("FEED  /  ")
                .append(evidenceState(blocksFresh, hasBlocks))
                .append("\n");

        overview.append("CANDIDATE DETAILS  /  ")
                .append(candidateRecords == null ? "NOT SUPPLIED"
                        : candidateRecords.length() + " records returned")
                .append("  ·  REPORTED TOTAL  /  ")
                .append(blockCandidateCount >= 0
                        ? String.valueOf(blockCandidateCount) : "UNAVAILABLE")
                .append("\n");

        overview.append("IMMATURE DETAILS  /  ")
                .append(immatureRecords == null ? "NOT SUPPLIED"
                        : immatureRecords.length() + " records returned")
                .append("  ·  REPORTED TOTAL  /  ")
                .append(blockImmatureCount >= 0
                        ? String.valueOf(blockImmatureCount) : "UNAVAILABLE")
                .append("\n");

        overview.append("MATURED DETAILS  /  ")
                .append(maturedRecords == null ? "NOT SUPPLIED"
                        : maturedRecords.length() + " records returned")
                .append("  ·  REPORTED TOTAL  /  ")
                .append(blockMaturedCount >= 0
                        ? String.valueOf(blockMaturedCount) : "UNAVAILABLE");

        if (!blocksFresh) {
            overview.append("\nLAST VALID SNAPSHOT IS RETAINED; CURRENT BLOCK STATE IS UNCONFIRMED.");
        }
        return overview.toString();
    }

    private void renderBlockGroup(String heading, JSONArray records, int count, int accent) {
        section(heading);
        if (records == null || records.length() == 0) {
            LinearLayout empty = card();
            empty.addView(text(count == 0 ? "NO RECORDED BLOCKS" : "BLOCK DETAILS UNAVAILABLE",
                    WHITE, 12));
            empty.addView(spacedText(count == 0
                    ? "The API currently reports zero records in this lifecycle stage."
                    : "The API reports " + count + " records, but has not supplied their details.",
                    MUTED));
            add(empty);
            return;
        }

        int limit = Math.min(records.length(), 30);
        for (int i = 0; i < limit; i++) {
            Object value = records.opt(i);
            LinearLayout item = card();
            item.addView(text(heading + "  /  RECORD " + (i + 1), accent, 9));
            if (value instanceof JSONObject) {
                JSONObject record = (JSONObject) value;
                java.util.Iterator<String> fields = record.keys();
                int shown = 0;
                while (fields.hasNext() && shown < 10) {
                    String key = fields.next();
                    Object field = record.opt(key);
                    if (field == null || field == JSONObject.NULL
                            || field instanceof JSONObject || field instanceof JSONArray) {
                        continue;
                    }
                    String display = String.valueOf(field);
                    if (display.length() > 100) {
                        display = display.substring(0, 48) + "…"
                                + display.substring(display.length() - 12);
                    }
                    addPair(item, key.replace('_', ' ').toUpperCase(Locale.US), display);
                    shown++;
                }
                if (shown == 0) {
                    item.addView(spacedText("Record received; no scalar fields supplied.", MUTED));
                }
            } else {
                item.addView(spacedText(String.valueOf(value), WHITE));
            }
            add(item);
        }
        if (records.length() > limit) {
            LinearLayout more = card();
            more.addView(text((records.length() - limit) + " MORE RECORDS NOT DISPLAYED",
                    MUTED, 10));
            add(more);
        }
    }

    private String shortWallet(String wallet) {
        if (wallet == null || wallet.length() <= 18) return wallet == null ? "Unknown worker" : wallet;
        return wallet.substring(0, 10) + "…" + wallet.substring(wallet.length() - 8);
    }

    private String formatHeartbeat(long value) {
        long millis = value > 1000000000000L ? value : value * 1000L;
        long age = Math.max(0L, (System.currentTimeMillis() - millis) / 1000L);
        String ago = age < 60 ? age + "s ago"
                : (age < 3600 ? (age / 60) + "m ago" : (age / 3600) + "h ago");
        return "LAST SEEN  /  " + time(millis) + "  ·  " + ago;
    }

    private void renderNetwork() {
        pageTitle("ETC NETWORK", "Mainnet observations from MIDNIGHT's connected nodes.");
        LinearLayout hero = card();
        hero.addView(text("OBSERVED MAINNET HEIGHT", CYAN, 9));
        TextView height = text(currentHeight > 0 ? longNumber(currentHeight) : "UNAVAILABLE", WHITE, 27);
        height.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        height.setPadding(0, dp(8), 0, dp(3));
        hero.addView(height);
        hero.addView(text("Node observations are not a substitute for independent block-explorer verification.", MUTED, 10));
        add(hero);
        section("DEVICE CONNECTIVITY");
        LinearLayout connectivityCard = card();
        networkStatusText = text(networkStatus, WHITE, 11);
        connectivityCard.addView(networkStatusText);
        add(connectivityCard);

        section("NETWORK PARAMETERS");
        LinearLayout params = card();
        addPair(params, "Difficulty", currentDifficulty);
        addPair(params, "Pool candidates", currentCandidates >= 0 ? String.valueOf(currentCandidates) : "Unavailable");
        addPair(params, "Immature blocks", currentImmature >= 0 ? String.valueOf(currentImmature) : "Unavailable");
        addPair(params, "Matured blocks", currentMatured >= 0 ? String.valueOf(currentMatured) : "Unavailable");
        add(params);
        section("BLOCK LIFECYCLE");
        LinearLayout lifecycle = card();
        lifecycle.addView(text("CANDIDATE  →  ACCEPTED  →  CANONICAL  →  MATURED", CYAN, 10));
        lifecycle.addView(spacedText("A candidate is not yet a canonical Mainnet block. A matured block is not a wallet payout. MIDNIGHT keeps these stages separate.", WHITE));
        add(lifecycle);
        addRefreshButton();
    }


    private void renderWallet() {
        pageTitle("ACCOUNT", "MIDNIGHT pool identity and payment records");
        section("PUBLIC ETC ADDRESS");

        LinearLayout panel = card();
        TextView explanation = text(
            "Enter your public ETC address. This connects to your pool account only; never enter a recovery phrase or private key here.",
            Color.WHITE, 13);
        panel.addView(explanation);

        walletAddressInput = new EditText(this);
        walletAddressInput.setSingleLine(true);
        walletAddressInput.setInputType(InputType.TYPE_CLASS_TEXT);
        walletAddressInput.setHint("0x followed by 40 hexadecimal characters");
        walletAddressInput.setText(walletAddressDraft);
        walletAddressInput.setTextColor(Color.WHITE);
        walletAddressInput.setHintTextColor(Color.GRAY);
        panel.addView(walletAddressInput);

        Button connect = new Button(this);
        connect.setText("CONNECT POOL ACCOUNT");
        connect.setOnClickListener(v -> {
            walletAddressDraft = walletAddressInput.getText().toString().trim();
            connectPoolAccount();
        });
        panel.addView(connect);

        Button clear = new Button(this);
        clear.setText("DISCONNECT ACCOUNT");
        clear.setOnClickListener(v -> {
            getSharedPreferences("midnight_account", MODE_PRIVATE)
                .edit().remove("watch_address").apply();
            walletAddress = "";
            walletAddressDraft = "";
            accountSnapshot = null;
            accountStatus = "No pool account connected.";
            renderPage();
        });
        panel.addView(clear);
        add(panel);

        section("ACCOUNT STATUS");
        add(text(accountStatus, Color.WHITE, 14));

        if (accountBusy.get()) {
            add(text("Retrieving account records…", Color.CYAN, 13));
        }

        JSONObject data = accountSnapshot;
        if (data == null) return;

        section("POOL ACCOUNT RECORDS");
        add(text("Address: " + walletAddress, Color.WHITE, 12));
        add(text("Recorded payments: " +
            data.optString("paymentsTotal", "Unavailable"), Color.WHITE, 14));
        add(text("Current round shares: " +
            data.optString("roundShares", "Unavailable"), Color.WHITE, 14));

        section("RECENT PAYMENT ENTRIES");
        JSONArray payments = data.optJSONArray("payments");
        if (payments == null || payments.length() == 0) {
            add(text("No account-specific payment entries returned.", Color.GRAY, 13));
            return;
        }

        int limit = Math.min(payments.length(), 5);
        for (int i = 0; i < limit; i++) {
            JSONObject payment = payments.optJSONObject(i);
            if (payment == null) continue;

            LinearLayout entry = card();
            entry.addView(text("Transaction: " +
                payment.optString("tx", "Unavailable"), Color.WHITE, 12));
            entry.addView(text("Recorded amount (raw pool units): " +
                payment.optString("amount", "Unavailable"), Color.WHITE, 13));
            entry.addView(text("Timestamp: " +
                payment.optString("timestamp", "Unavailable"), Color.GRAY, 11));
            add(entry);
        }
    }

    private void connectPoolAccount() {
        if (!alive || !sessionUnlocked) return;
        final String address = walletAddressDraft.trim();

        if (!address.matches("(?i)^0x[0-9a-f]{40}$")) {
            accountSnapshot = null;
            accountStatus = "Invalid address. Enter a 42-character ETC public address.";
            renderPage();
            return;
        }

        if (!accountBusy.compareAndSet(false, true)) return;

        accountSnapshot = null;
        accountStatus = "Looking up pool account…";
        renderPage();

        io.execute(() -> {
            HttpURLConnection connection = null;
            try {
                connection = open("accounts/" + address);
                JSONObject result = new JSONObject(read(connection.getInputStream()));

                accountSnapshot = result;
                walletAddress = address;
                walletAddressDraft = address;
                getSharedPreferences("midnight_account", MODE_PRIVATE)
                    .edit().putString("watch_address", address).apply();
                accountStatus = "Pool account records retrieved successfully.";
            } catch (Exception e) {
                accountStatus = "Account lookup failed: " +
                    (e.getMessage() == null ? "unknown error" : e.getMessage());
            } finally {
                if (connection != null) connection.disconnect();
                accountBusy.set(false);
                runOnUiThread(() -> {
                    if ("WALLET".equals(activePage)) renderPage();
                });
            }
        });
    }

    private JettCore getJettCore() {
        if (jettCore == null) {
            jettCore = new JettCore(getApplicationContext());
        }
        return jettCore;
    }

    private JettOpenAiCompatibleProvider configureJettProvider() {
        SharedPreferences settings = getSharedPreferences(
                "midnight_jett_settings", MODE_PRIVATE);

        String languageTag = getSharedPreferences(
                "midnight_jett_voice", MODE_PRIVATE)
                .getString("language_tag", Locale.getDefault().toLanguageTag());

        Locale selectedLocale = Locale.forLanguageTag(languageTag);
        String responseLanguage = selectedLocale.getDisplayName(Locale.ENGLISH);

        JettOpenAiCompatibleProvider provider =
                new JettOpenAiCompatibleProvider(
                        settings.getString("endpoint", "http://localhost:9931/v1"),
                        settings.getString("model", "Qwen3-0.6B"),
                        "",
                        responseLanguage);

        getJettCore().setProvider(provider);
        return provider;
    }


    private void renderSettings() {
        pageTitle("SETTINGS", "MIDNIGHT  /  PLATFORM CONFIGURATION");

        LinearLayout identity = card();
        identity.addView(text("MIDNIGHT PLATFORM", MINT, 9));
        TextView identityTitle = text(
                "Your command environment", WHITE, 18);
        identityTitle.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        identityTitle.setPadding(0, dp(7), 0, dp(5));
        identity.addView(identityTitle);
        identity.addView(text(
                "Manage intelligence, account access and application preferences "
                + "from one dedicated control centre.",
                MUTED, 11));
        add(identity);

        section("JETT  /  MODEL CONNECTION");

        SharedPreferences modelPrefs = getSharedPreferences(
                "midnight_jett_settings", MODE_PRIVATE);

        LinearLayout modelCard = card();
        modelCard.addView(text("OPENAI-COMPATIBLE SERVER ENDPOINT", MINT, 9));

        EditText endpoint = new EditText(this);
        endpoint.setTextColor(WHITE);
        endpoint.setHintTextColor(MUTED);
        endpoint.setTextSize(12);
        endpoint.setSingleLine(true);
        endpoint.setInputType(InputType.TYPE_TEXT_VARIATION_URI);
        endpoint.setHint("https://your-model-server/v1");
        endpoint.setText(modelPrefs.getString(
                "endpoint", "http://localhost:9931/v1"));
        endpoint.setPadding(dp(11), dp(10), dp(11), dp(10));
        endpoint.setBackground(round(
                Color.rgb(12, 19, 25), 9, Color.rgb(45, 65, 73)));
        modelCard.addView(endpoint);

        TextView modelLabel = text("MODEL IDENTIFIER", MINT, 9);
        modelLabel.setPadding(0, dp(12), 0, dp(7));
        modelCard.addView(modelLabel);

        EditText model = new EditText(this);
        model.setTextColor(WHITE);
        model.setHintTextColor(MUTED);
        model.setTextSize(12);
        model.setSingleLine(true);
        model.setHint("Model identifier");
        model.setText(modelPrefs.getString("model", "Qwen3-0.6B"));
        model.setPadding(dp(11), dp(10), dp(11), dp(10));
        model.setBackground(round(
                Color.rgb(12, 19, 25), 9, Color.rgb(45, 65, 73)));
        modelCard.addView(model);

        TextView modelStatus = text(
                "SAVED MODEL SETTINGS ARE USED BY JETT.",
                MUTED, 10);
        modelStatus.setPadding(0, dp(10), 0, dp(5));
        modelCard.addView(modelStatus);

        TextView saveModel = jettVoiceButton(
                "SAVE MODEL CONFIGURATION",
                () -> {
                    String endpointValue = endpoint.getText().toString().trim();
                    String modelValue = model.getText().toString().trim();

                    if (endpointValue.isEmpty() || modelValue.isEmpty()) {
                        modelStatus.setText(
                                "ENTER BOTH THE SERVER ENDPOINT AND MODEL.");
                        modelStatus.setTextColor(GOLD);
                        return;
                    }

                    modelPrefs.edit()
                            .putString("endpoint", endpointValue)
                            .putString("model", modelValue)
                            .apply();

                    JettOpenAiCompatibleProvider provider =
                            configureJettProvider();

                    modelStatus.setText(provider.isAvailable()
                            ? "CONFIGURATION SAVED  /  READY FOR CONNECTION TEST"
                            : "CONFIGURATION INVALID  /  CHECK ENDPOINT AND MODEL");
                    modelStatus.setTextColor(
                            provider.isAvailable() ? MINT : GOLD);
                });
        LinearLayout.LayoutParams saveParams =
                new LinearLayout.LayoutParams(-1, -2);
        saveParams.topMargin = dp(10);
        modelCard.addView(saveModel, saveParams);
        add(modelCard);

        section("JETT  /  LANGUAGE AND SPEECH");

        LinearLayout languageCard = card();
        languageCard.addView(text("RESPONSE LANGUAGE", MINT, 9));

        String languageTag = getSharedPreferences(
                "midnight_jett_voice", MODE_PRIVATE)
                .getString("language_tag", Locale.getDefault().toLanguageTag());

        String languageName = Locale.forLanguageTag(languageTag)
                .getDisplayName(Locale.ENGLISH);

        languageCard.addView(text(
                languageName + "  /  " + languageTag, WHITE, 13));

        TextView chooseLanguage = jettVoiceButton(
                "MANAGE JETT LANGUAGES",
                () -> showJettVoices());
        LinearLayout.LayoutParams languageParams =
                new LinearLayout.LayoutParams(-1, -2);
        languageParams.topMargin = dp(10);
        languageCard.addView(chooseLanguage, languageParams);

        TextView speech = jettVoiceButton(
                "SPEECH AND VOICE SETTINGS",
                () -> showJettSpeechSettings());
        LinearLayout.LayoutParams speechParams =
                new LinearLayout.LayoutParams(-1, -2);
        speechParams.topMargin = dp(8);
        languageCard.addView(speech, speechParams);

        TextView autoSpeak = jettVoiceButton(
                "TOGGLE AUTOMATIC SPEECH",
                () -> {
                    SharedPreferences prefs = getSharedPreferences(
                            "midnight_jett_voice", Context.MODE_PRIVATE);
                    boolean enabled = !prefs.getBoolean("auto_speak", true);
                    prefs.edit().putBoolean("auto_speak", enabled).apply();
                    modelStatus.setText(
                            enabled ? "JETT AUTOMATIC SPEECH ENABLED."
                                    : "JETT AUTOMATIC SPEECH DISABLED.");
                    modelStatus.setTextColor(enabled ? MINT : GOLD);
                });
        LinearLayout.LayoutParams autoParams =
                new LinearLayout.LayoutParams(-1, -2);
        autoParams.topMargin = dp(8);
        languageCard.addView(autoSpeak, autoParams);
        add(languageCard);

        section("ACCOUNT AND SECURITY");

        LinearLayout accountCard = card();
        accountCard.addView(text(
                "WALLET WATCH ADDRESS  /  ACCOUNT",
                MINT, 9));
        accountCard.addView(text(
                walletAddress.isEmpty()
                        ? "No watch address connected."
                        : walletAddress,
                WHITE, 11));

        TextView accountButton = jettVoiceButton(
                "OPEN ACCOUNT AND WALLET",
                () -> {
                    activePage = "WALLET";
                    renderPage();
                });
        LinearLayout.LayoutParams accountParams =
                new LinearLayout.LayoutParams(-1, -2);
        accountParams.topMargin = dp(10);
        accountCard.addView(accountButton, accountParams);
        add(accountCard);

        section("MIDNIGHT INTRODUCTION");
        LinearLayout introduction = card();
        introduction.addView(text(
                "EXPLORE THE SIX CONNECTED MIDNIGHT SYSTEMS",
                MINT, 9));
        introduction.addView(text(
                "Revisit the platform introduction whenever you want. "
                + "Your account, security and JETT preferences remain unchanged.",
                MUTED, 11));
        TextView revisitIntroduction = jettVoiceButton(
                "REVISIT MIDNIGHT INTRODUCTION",
                () -> renderIntroduction(false));
        LinearLayout.LayoutParams introductionButtonParams =
                new LinearLayout.LayoutParams(-1, -2);
        introductionButtonParams.topMargin = dp(10);
        introduction.addView(revisitIntroduction, introductionButtonParams);
        add(introduction);

        section("SESSION SECURITY");

        LinearLayout security = card();
        addPair(security, "AUTOMATIC SESSION LOCK",
                "50 SECONDS OF BACKGROUND INACTIVITY");
        addPair(security, "AUTHENTICATION",
                "ANDROID BIOMETRIC PROMPT");
        add(security);

        section("PLATFORM INFORMATION");

        LinearLayout about = card();
        addPair(about, "PLATFORM", "MIDNIGHT 2030");
        addPair(about, "NETWORK", "ETHEREUM CLASSIC MAINNET");
        addPair(about, "APPLICATION", "MIDNIGHT COMMAND CENTRE");
        addPair(about, "INTELLIGENCE", "JETT");
        add(about);

        add(text(
                "Configuration changes are stored on this device. "
                + "Changing a model endpoint does not itself test server "
                + "reachability; send a message to JETT to test the connection.",
                MUTED, 10));
    }

    private void renderJett() {
        pageTitle("JETT", "INDEPENDENT INTELLIGENCE  /  MIDNIGHT");

        LinearLayout hero = card();
        hero.addView(text("JETT  /  INTELLIGENCE CORE", MINT, 9));

        TextView heading = text(
                "An intelligence beyond the interface", WHITE, 20);
        heading.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        heading.setPadding(0, dp(8), 0, dp(5));
        hero.addView(heading);

        hero.addView(text(
                "A conversational intelligence designed for broad knowledge, "
                + "clear reasoning and meaningful assistance. MIDNIGHT "
                + "operations evidence is an additional capability, not "
                + "the limit of JETT.",
                MUTED, 11));
        add(hero);

        JettOpenAiCompatibleProvider initialProvider = configureJettProvider();
        TextView connectionStatus = text(
                initialProvider.isAvailable()
                        ? "MODEL CONFIGURED  /  SETTINGS"
                        : "MODEL NOT CONFIGURED  /  OPEN SETTINGS",
                initialProvider.isAvailable() ? MINT : GOLD, 9);
        connectionStatus.setPadding(0, 0, 0, dp(10));
        section("CONVERSATION");

        LinearLayout conversation = card();
        conversation.addView(connectionStatus);

        android.widget.ScrollView transcriptScroll =
                new android.widget.ScrollView(this);
        transcriptScroll.setFillViewport(false);

        LinearLayout transcript = new LinearLayout(this);
        transcript.setOrientation(LinearLayout.VERTICAL);
        transcript.setPadding(0, 0, 0, dp(8));

        java.util.List<JettConversationStore.Message> history =
                getJettCore().history();

        if (history.isEmpty()) {
            transcript.addView(text(
                    "JETT  /  READY FOR CONNECTION\n\n"
                    + "Configure your model connection in Settings. "
                    + "Once connected, you can speak naturally with JETT "
                    + "about general knowledge, reasoning, technology, "
                    + "problem-solving and MIDNIGHT.",
                    MINT, 12));
        } else {
            for (JettConversationStore.Message item : history) {
                transcript.addView(text(
                        (item.user ? "YOU" : "JETT")
                                + "\n" + item.text,
                        item.user ? CYAN : WHITE, 12));

                View gap = new View(this);
                gap.setLayoutParams(
                        new LinearLayout.LayoutParams(1, dp(12)));
                transcript.addView(gap);
            }
        }

        transcriptScroll.addView(
                transcript,
                new android.widget.ScrollView.LayoutParams(-1, -2));

        conversation.addView(
                transcriptScroll,
                new LinearLayout.LayoutParams(-1, dp(260)));

        LinearLayout voiceControls = new LinearLayout(this);
        voiceControls.setOrientation(LinearLayout.HORIZONTAL);
        voiceControls.setGravity(Gravity.CENTER);
        voiceControls.setPadding(0, dp(10), 0, dp(4));

        String[] voiceLabels = {"MIC", "STOP", "REPLAY", "VOICE"};
        Runnable[] voiceActions = {
                () -> startJettListening(),
                () -> stopJettAudio(),
                () -> {
                    if (!jettLastAnswer.isEmpty()) {
                        speakJett(jettLastAnswer, true);
                    } else {
                        setJettVoiceStatus(
                                "NO JETT RESPONSE TO REPLAY YET.", GOLD);
                    }
                },
                () -> showJettVoices()
        };

        for (int i = 0; i < voiceLabels.length; i++) {
            TextView control = jettVoiceButton(
                    voiceLabels[i], voiceActions[i]);
            LinearLayout.LayoutParams controlParams =
                    new LinearLayout.LayoutParams(0, -2, 1f);
            controlParams.setMargins(dp(2), 0, dp(2), 0);
            voiceControls.addView(control, controlParams);
        }

        conversation.addView(voiceControls);

        LinearLayout speechSettings = new LinearLayout(this);
        speechSettings.setOrientation(LinearLayout.HORIZONTAL);
        speechSettings.setGravity(Gravity.CENTER_VERTICAL);

        jettAutoSpeakControl = jettVoiceButton(
                "AUTO SPEAK: ON", () -> {
                    android.content.SharedPreferences prefs =
                            getSharedPreferences(
                                    "midnight_jett_voice",
                                    Context.MODE_PRIVATE);
                    boolean enabled = !prefs.getBoolean(
                            "auto_speak", true);
                    prefs.edit().putBoolean("auto_speak", enabled).apply();
                    updateJettAutoSpeakLabel();
                    setJettVoiceStatus(
                            enabled ? "AUTOMATIC SPEECH ENABLED."
                                    : "AUTOMATIC SPEECH DISABLED.",
                            enabled ? MINT : GOLD);
                });

        TextView speechSettingsButton = jettVoiceButton(
                "SPEECH SETTINGS", () -> showJettSpeechSettings());

        speechSettings.addView(
                jettAutoSpeakControl,
                new LinearLayout.LayoutParams(0, -2, 1f));
        speechSettings.addView(
                speechSettingsButton,
                new LinearLayout.LayoutParams(0, -2, 1f));
        conversation.addView(speechSettings);

        jettVoiceStatus = text(
                "JETT VOICE SYSTEM  /  READY",
                MUTED, 9);
        jettVoiceStatus.setPadding(dp(4), dp(7), dp(4), dp(7));
        conversation.addView(jettVoiceStatus);
        updateJettAutoSpeakLabel();

        EditText composer = new EditText(this);
        jettComposer = composer;
        composer.setTextColor(WHITE);
        composer.setHintTextColor(MUTED);
        composer.setHint("Talk to JETT...");
        composer.setTextSize(14);
        composer.setSingleLine(false);
        composer.setMinLines(2);
        composer.setMaxLines(4);
        composer.setPadding(dp(12), dp(10), dp(12), dp(10));
        composer.setBackground(round(
                Color.rgb(12, 19, 25), 11,
                Color.rgb(45, 65, 73)));

        LinearLayout.LayoutParams inputParams =
                new LinearLayout.LayoutParams(-1, -2);
        inputParams.topMargin = dp(12);
        conversation.addView(composer, inputParams);

        TextView send = text("SEND MESSAGE  →", CYAN, 11);
        send.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        send.setGravity(Gravity.CENTER);
        send.setPadding(dp(12), dp(15), dp(12), dp(15));
        send.setBackground(round(
                Color.rgb(15, 37, 43), 10,
                Color.rgb(42, 102, 108)));

        LinearLayout.LayoutParams sendParams =
                new LinearLayout.LayoutParams(-1, -2);
        sendParams.topMargin = dp(9);
        conversation.addView(send, sendParams);

        send.setOnClickListener(v -> {
            String question = composer.getText().toString().trim();

            if (question.isEmpty()) return;

            if (!jettBusy.compareAndSet(false, true)) {
                connectionStatus.setText(
                        "JETT IS STILL PROCESSING THE PREVIOUS MESSAGE.");
                connectionStatus.setTextColor(GOLD);
                return;
            }

            JettOpenAiCompatibleProvider provider =
                    configureJettProvider();

            if (!provider.isAvailable()) {
                jettBusy.set(false);
                connectionStatus.setText(
                        "JETT IS NOT CONNECTED. CONFIGURE A VALID MODEL SERVER FIRST.");
                connectionStatus.setTextColor(GOLD);
                return;
            }

            composer.setEnabled(false);
            send.setText("JETT IS THINKING...");
            connectionStatus.setText(
                    "MODEL REQUEST IN PROGRESS...");
            connectionStatus.setTextColor(CYAN);

            JettCore core = getJettCore();

            try {
                io.execute(() -> {
                    String response = null;
                    String failure = null;

                    try {
                        response = core.converse(question);
                    } catch (Exception e) {
                        failure = e.getMessage();
                        if (failure == null || failure.trim().isEmpty()) {
                            failure = e.getClass().getSimpleName();
                        }
                    }

                    final String answer = response;
                    final String error = failure;

                    handler.post(() -> {
                        jettBusy.set(false);

                        if (!alive) return;

                        composer.setEnabled(true);
                        send.setText("SEND MESSAGE  →");

                        if (error != null) {
                            connectionStatus.setText(
                                    "MODEL REQUEST FAILED: " + error);
                            connectionStatus.setTextColor(GOLD);
                            return;
                        }

                        composer.setText("");
                        connectionStatus.setText(
                                "JETT RESPONSE RECEIVED  /  CONVERSATION SAVED");
                        connectionStatus.setTextColor(MINT);

                        if (conversation.getParent() != null) {
                            transcript.addView(text(
                                    "YOU\n" + question, CYAN, 12));

                            View gap = new View(this);
                            gap.setLayoutParams(
                                    new LinearLayout.LayoutParams(
                                            1, dp(12)));
                            transcript.addView(gap);

                            transcript.addView(text(
                                    "JETT\n" + answer, WHITE, 12));

                            transcriptScroll.post(() ->
                                    transcriptScroll.fullScroll(
                                            View.FOCUS_DOWN));
                        }

                        jettLastAnswer = answer == null ? "" : answer.trim();
                        if (!jettLastAnswer.isEmpty()) {
                            speakJett(jettLastAnswer, false);
                        }
                    });
                });
            } catch (RuntimeException e) {
                jettBusy.set(false);
                composer.setEnabled(true);
                send.setText("SEND MESSAGE  →");
                connectionStatus.setText(
                        "REQUEST COULD NOT BE STARTED.");
                connectionStatus.setTextColor(GOLD);
            }
        });

        add(conversation);

        TextView clear = text(
                "CLEAR CONVERSATION HISTORY", MUTED, 9);
        clear.setGravity(Gravity.RIGHT);
        clear.setPadding(0, dp(10), 0, dp(5));

        clear.setOnClickListener(v -> {
            if (jettBusy.get()) {
                connectionStatus.setText(
                        "WAIT FOR THE CURRENT MESSAGE TO FINISH.");
                connectionStatus.setTextColor(GOLD);
                return;
            }

            if (getJettCore().clearConversation()) {
                renderPage();
            } else {
                connectionStatus.setText(
                        "COULD NOT CLEAR CONVERSATION HISTORY.");
                connectionStatus.setTextColor(GOLD);
            }
        });

        add(clear);

        section("MIDNIGHT EVIDENCE CONNECTION");

        LinearLayout evidence = card();

        evidence.addView(text(
                "POOL  /  " + evidenceState(statsFresh, hasStats),
                statsFresh ? MINT : GOLD, 10));

        evidence.addView(text(
                "WORKERS  /  " + evidenceState(minersFresh, hasMiners),
                minersFresh ? MINT : GOLD, 10));

        evidence.addView(text(
                "BLOCKS  /  " + evidenceState(blocksFresh, hasBlocks),
                blocksFresh ? MINT : GOLD, 10));

        add(evidence);

        section("INTELLIGENCE BOUNDARY");

        add(text(
                "JETT uses the configured model for conversation. "
                + "MIDNIGHT evidence displayed above is supplied by "
                + "the application and is not automatically verified "
                + "by the model. Model access does not itself provide "
                + "live web research or authority to control miners, "
                + "sign transactions or move funds.",
                MUTED, 10));

        addRefreshButton();
    }

    private String answerJettLocally(String question) {
        String q = question.toLowerCase(java.util.Locale.US);

        if (q.matches(".*\\b(hello|hi|hey|good morning|good evening)\\b.*")) {
            return "Hello. I'm here. I can examine the MIDNIGHT pool, "
                    + "worker and block evidence available in this app. "
                    + "What would you like to investigate?";
        }

        if (q.contains("help") || q.contains("what can you do")
                || q.contains("capabilities")) {
            return "I can currently explain pool hashrate and miner count, "
                    + "worker-feed availability, block lifecycle totals, "
                    + "and whether those observations are live or stale. "
                    + "My answers are based on the app's received data.";
        }

        if (q.contains("block") || q.contains("candidate")
                || q.contains("matured") || q.contains("immature")) {
            if (!hasBlocks) {
                return "BLOCK EVIDENCE UNAVAILABLE. The app has not yet "
                        + "received a valid block lifecycle response. "
                        + "I cannot confirm candidate, immature or matured totals.";
            }
            return "BLOCK LIFECYCLE / " + evidenceState(blocksFresh, hasBlocks)
                    + "\nCandidates: " + blockCandidateCount
                    + "\nImmature: " + blockImmatureCount
                    + "\nMatured: " + blockMaturedCount
                    + (blocksFresh
                        ? "\nThe latest block endpoint response was accepted."
                        : "\nThese are retained records; the latest request failed.")
                    + "\nThese counts alone do not prove a wallet payout.";
        }

        if (q.contains("worker") || q.contains("miner")
                || q.contains("device") || q.contains("redmi")
                || q.contains("s10")) {
            if (!hasMiners) {
                return "WORKER EVIDENCE UNAVAILABLE. No valid worker "
                        + "snapshot has been received by this app yet.";
            }
            return "WORKER FEED / " + evidenceState(minersFresh, hasMiners)
                    + "\nRegistered miners: " + currentMiners
                    + "\nOnline: " + onlineMiners
                    + "\nOffline: " + offlineMiners
                    + (minersFresh
                        ? "\nThe latest worker response is live."
                        : "\nThe last worker records are retained but stale.")
                    + "\nAn aggregate pool count cannot establish the "
                    + "condition of a particular device.";
        }

        if (q.contains("hashrate") || q.contains("hash rate")
                || q.contains("performance")) {
            if (!hasStats || Double.isNaN(currentHashrate)) {
                return "HASHRATE UNAVAILABLE. I do not have a valid "
                        + "pool hashrate measurement to report.";
            }
            return "POOL HASHRATE / " + evidenceState(statsFresh, hasStats)
                    + "\nReported aggregate hashrate: "
                    + formatHashrate(currentHashrate)
                    + "\nReported miners: " + currentMiners
                    + (statsFresh
                        ? "\nThis is the latest accepted pool snapshot."
                        : "\nThis is the last valid snapshot, not a "
                          + "confirmed current measurement.");
        }

        if (q.contains("status") || q.contains("health")
                || q.contains("overview") || q.contains("midnight")) {
            return buildCommandBriefing()
                    + "\n\nPOOL FEED: " + evidenceState(statsFresh, hasStats)
                    + "\nWORKER FEED: " + evidenceState(minersFresh, hasMiners)
                    + "\nBLOCK FEED: " + evidenceState(blocksFresh, hasBlocks)
                    + "\n\nI can report received evidence, but I will not "
                    + "declare the entire mining system healthy from "
                    + "these feeds alone.";
        }

        return "I received your message: \"" + question + "\"\n\n"
                + "I'm currently operating in local evidence mode. "
                + "I can answer questions about pool status, hashrate, "
                + "miners, workers and block lifecycle. I won't invent "
                + "an answer when the required evidence is missing.";
    }

    private void pageTitle(String title, String subtitle) {
        TextView t = text(title, WHITE, 23);
        t.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        t.setLetterSpacing(0.015f);
        t.setPadding(0, dp(13), 0, dp(6));
        add(t);

        TextView s = text(subtitle, MUTED, 10);
        s.setLetterSpacing(0.035f);
        s.setPadding(0, 0, 0, dp(19));
        add(s);
    }

    private void section(String value) {
        LinearLayout heading = new LinearLayout(this);
        heading.setOrientation(LinearLayout.HORIZONTAL);
        heading.setGravity(Gravity.CENTER_VERTICAL);

        TextView label = text(value, CYAN, 9);
        label.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        label.setLetterSpacing(0.10f);
        heading.addView(label);

        View divider = new View(this);
        divider.setBackgroundColor(Color.rgb(39, 61, 68));
        LinearLayout.LayoutParams line =
                new LinearLayout.LayoutParams(0, dp(1), 1f);
        line.leftMargin = dp(12);
        heading.addView(divider, line);

        heading.setPadding(0, dp(22), 0, dp(10));
        add(heading);
    }

    private LinearLayout card() {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(dp(17), dp(17), dp(17), dp(17));
        box.setBackground(round(
                PANEL, 17, Color.rgb(42, 52, 60)));
        box.setClipToPadding(false);
        box.setClipChildren(false);
        return box;
    }

    private View metricCard(String value, String label, int accent) {
        LinearLayout box = card();
        TextView number = text(value, accent, 21);
        number.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        box.addView(number);
        TextView caption = text(label, MUTED, 8);
        caption.setLetterSpacing(0.07f);
        caption.setPadding(0, dp(5), 0, 0);
        box.addView(caption);
        return box;
    }

    private TextView metricNumber(LinearLayout row, int index) {
        LinearLayout box = (LinearLayout) row.getChildAt(index);
        return (TextView) box.getChildAt(0);
    }

    private LinearLayout horizontal() {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        return row;
    }

    private LinearLayout.LayoutParams weighted() {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(0, -2, 1f);
        p.setMargins(dp(3), 0, dp(3), 0);
        return p;
    }

    private void add(View view) {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, -2);
        p.bottomMargin = dp(8);
        pageBody.addView(view, p);
    }

    private TextView text(String value, int color, float size) {
        TextView v = new TextView(this);
        v.setText(value);
        v.setTextColor(color);
        v.setTextSize(size);
        return v;
    }

    private TextView spacedText(String value, int color) {
        TextView v = text(value, color, 11);
        v.setPadding(0, dp(8), 0, 0);
        return v;
    }

    private void addPair(LinearLayout box, String left, String right) {
        LinearLayout row = horizontal();
        TextView a = text(left, MUTED, 11);
        TextView b = text(right, WHITE, 11);
        b.setGravity(Gravity.RIGHT);
        row.addView(a, new LinearLayout.LayoutParams(0, -2, 1f));
        row.addView(b);
        box.addView(row);
        View divider = new View(this);
        divider.setBackgroundColor(Color.rgb(39, 47, 53));
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, dp(1));
        p.topMargin = dp(10);
        p.bottomMargin = dp(10);
        box.addView(divider, p);
    }

    private GradientDrawable round(int color, int radius, int stroke) {
        GradientDrawable d = new GradientDrawable();
        d.setColor(color);
        d.setCornerRadius(dp(radius));
        d.setStroke(dp(1), stroke);
        return d;
    }

    private GradientDrawable round(int color, int radius) {
        return round(color, radius, Color.rgb(38, 47, 54));
    }

    private int dp(int n) {
        return (int) (n * getResources().getDisplayMetrics().density + 0.5f);
    }

    private void addRefreshButton() {
        Button button = new Button(this);
        button.setText("REFRESH VERIFIED DATA");
        button.setTextColor(BLACK);
        button.setTextSize(11);
        button.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        button.setAllCaps(true);
        button.setBackground(round(CYAN, 12, CYAN));
        button.setOnClickListener(v -> {
            fetchStats();
            fetchMiners();
            fetchBlocks();
        });
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, dp(48));
        p.topMargin = dp(10);
        add(button);
    }

    private void updateHeader() {
        if (feedBadge == null) return;
        feedBadge.setText(statsFresh ? "●  LIVE FEED"
                : hasStats ? "●  STALE FEED" : "●  " + feedMessage);
        feedBadge.setTextColor(statsFresh ? MINT : hasStats ? GOLD : CYAN);
    }

    private void recordCommandActivity(String message) {
        if (message == null || message.trim().isEmpty()) return;
        commandActivityEvents.add(0,
                time(System.currentTimeMillis()) + "  /  " + message);
        while (commandActivityEvents.size() > 8) {
            commandActivityEvents.remove(commandActivityEvents.size() - 1);
        }
        if (commandActivityTimeline != null) {
            commandActivityTimeline.setText(buildCommandActivityTimeline());
        }
    }

    private String buildCommandActivityTimeline() {
        if (commandActivityEvents.isEmpty()) {
            return "AWAITING OBSERVATIONS  /  Verified feed changes will appear here.";
        }
        StringBuilder result = new StringBuilder();
        for (String event : commandActivityEvents) {
            if (result.length() > 0) result.append("\n");
            result.append("•  ").append(event);
        }
        return result.toString();
    }

    private void updateMetrics() {
        updateHeader();
        if (poolHashrate != null) poolHashrate.setText(formatHashrate(currentHashrate));
        if (homeFeedState != null) {
            homeFeedState.setText(statsFresh ? "●  LIVE VERIFIED POOL SNAPSHOT"
                    : hasStats ? "●  LAST SNAPSHOT STALE" : "●  AWAITING VERIFIED SNAPSHOT");
            homeFeedState.setTextColor(statsFresh ? MINT : GOLD);
        }
        if (minersOnline != null) minersOnline.setText(currentMiners >= 0 ? String.valueOf(currentMiners) : "—");
        if (commandOnlineValue != null) commandOnlineValue.setText(onlineMiners >= 0 ? String.valueOf(onlineMiners) : "—");
        if (commandOfflineValue != null) commandOfflineValue.setText(offlineMiners >= 0 ? String.valueOf(offlineMiners) : "—");
        if (commandWorkerState != null) {
            commandWorkerState.setText(minersFresh
                    ? "●  LIVE WORKER SNAPSHOT"
                    : hasMiners
                            ? "●  LAST KNOWN WORKER DATA · STALE"
                            : "●  WAITING FOR WORKER SNAPSHOT");
            commandWorkerState.setTextColor(minersFresh ? MINT : GOLD);
        }
        if (commandFeedOverview != null) {
            commandFeedOverview.setText(buildCommandFeedOverview());
        }
        if (maturedBlocks != null) maturedBlocks.setText(currentMatured >= 0 ? String.valueOf(currentMatured) : "—");
        if (immatureBlocks != null) immatureBlocks.setText(currentImmature >= 0 ? String.valueOf(currentImmature) : "—");
        if (candidates != null) candidates.setText(currentCandidates >= 0 ? String.valueOf(currentCandidates) : "—");
        if (networkHeight != null) networkHeight.setText("HEIGHT  /  " + (currentHeight > 0 ? longNumber(currentHeight) : "UNAVAILABLE"));
        if (networkDifficulty != null) networkDifficulty.setText("DIFFICULTY  /  " + currentDifficulty);
        if (networkSummary != null) networkSummary.setText("Pool node observation. Latest valid snapshot: " + (lastSnapshotTime > 0 ? time(lastSnapshotTime) : "not yet received"));
        if (minerSummary != null) minerSummary.setText(
                minersFresh
                        ? "LIVE WORKER DATA. Online: " + onlineMiners
                                + "  ·  Offline: " + offlineMiners
                        : hasMiners
                                ? "STALE WORKER DATA. Last known online: " + onlineMiners
                                        + "  ·  Offline: " + offlineMiners
                                : "Worker endpoint has not returned verified data.");
        if (blockSummary != null) blockSummary.setText(
                blocksFresh
                        ? "LIVE BLOCK LIFECYCLE DATA. Counts are separate from wallet payouts."
                        : hasBlocks
                                ? "STALE BLOCK DATA. Last known lifecycle records are retained."
                                : "Block lifecycle endpoint has not returned verified data.");
        if (lastUpdated != null) lastUpdated.setText("LAST UPDATE  /  " + (lastSnapshotTime > 0 ? time(lastSnapshotTime) : "WAITING"));
        if (jettSummary != null) jettSummary.setText(buildJettInsight());
        if (commandBriefing != null) {
            commandBriefing.setText(buildCommandBriefing());
        }
        if (commandEnvironmentStatus != null) {
            commandEnvironmentStatus.setText(buildCommandEnvironmentStatus());
        }
        if (networkStatusText != null) networkStatusText.setText(networkStatus);
        if (!"HOME".equals(activePage)) renderPage();
    }

    private String buildCommandBriefing() {
        if (!hasStats) {
            return "AWAITING EVIDENCE  /  No complete verified pool snapshot is available. "
                    + "Pool performance and operational condition cannot yet be assessed.";
        }

        if (!statsFresh) {
            return "STALE OBSERVATION  /  The last valid pool snapshot is retained, "
                    + "but the latest request failed. Current pool performance cannot "
                    + "be confirmed.";
        }

        if (currentMiners == 0) {
            return "ATTENTION  /  The latest live pool snapshot reports zero miners. "
                    + "This is an aggregate pool observation, not proof that an "
                    + "individual device has stopped mining.";
        }

        if (!minersFresh) {
            return "PARTIAL VISIBILITY  /  Pool statistics are live, but the latest "
                    + "worker request failed. Previously received worker records "
                    + "may be stale.";
        }

        if (!blocksFresh) {
            return "PARTIAL VISIBILITY  /  Pool and worker feeds are live. The latest "
                    + "block lifecycle request failed; previously received block "
                    + "records may be stale.";
        }

        if (Double.isNaN(currentHashrate)) {
            return "INCOMPLETE SNAPSHOT  /  The pool has not supplied a usable hashrate. "
                    + "Performance assessment is withheld.";
        }

        return "LIVE POOL OBSERVATION  /  The API reports "
                + formatHashrate(currentHashrate) + " aggregate hashrate and "
                + currentMiners + " miners. Worker and block feeds have also "
                + "responded successfully. This confirms received observations, "
                + "not overall system health or payout completion.";
    }

    private String evidenceState(boolean fresh, boolean received) {
        if (fresh) return "LIVE";
        return received ? "STALE" : "UNAVAILABLE";
    }

    private String buildCommandFeedOverview() {
        return "POOL STATISTICS  /  "
                + evidenceState(statsFresh, hasStats) + "\n"
                + "WORKER TELEMETRY  /  "
                + evidenceState(minersFresh, hasMiners) + "\n"
                + "BLOCK LIFECYCLE  /  "
                + evidenceState(blocksFresh, hasBlocks);
    }

    private String buildCommandEnvironmentStatus() {
        String account = walletAddress != null && !walletAddress.trim().isEmpty()
                ? "POOL ACCOUNT  /  PUBLIC ADDRESS CONNECTED"
                : "POOL ACCOUNT  /  NOT CONNECTED";

        String connectivity = networkStatus == null || networkStatus.trim().isEmpty()
                ? "ANDROID CONNECTIVITY  /  STATUS UNAVAILABLE"
                : "ANDROID CONNECTIVITY  /  " + networkStatus;

        String pool = "POOL API  /  " + evidenceState(statsFresh, hasStats);
        String workers = "WORKER DATA  /  " + evidenceState(minersFresh, hasMiners);
        String blocks = "BLOCK DATA  /  " + evidenceState(blocksFresh, hasBlocks);

        String jett;
        if (statsFresh) {
            jett = "JETT CONTEXT  /  CURRENT POOL SNAPSHOT AVAILABLE";
        } else if (hasStats) {
            jett = "JETT CONTEXT  /  LAST POOL SNAPSHOT IS STALE";
        } else {
            jett = "JETT CONTEXT  /  AWAITING VERIFIED POOL SNAPSHOT";
        }

        return account + "\n"
                + connectivity + "\n"
                + pool + "\n"
                + workers + "\n"
                + blocks + "\n"
                + jett;
    }

    private String buildJettInsight() {
        if (!hasStats) {
            return "No verified pool snapshot is available. JETT will not infer mining health without evidence.";
        }
        if (!statsFresh) {
            return "STALE OBSERVATION: the last valid pool snapshot is retained, "
                    + "but the latest statistics request failed. JETT will not "
                    + "present its hashrate or miner count as current.";
        }
        if (Double.isNaN(currentHashrate)) {
            return "The latest pool response has no usable hashrate. "
                    + "JETT is withholding a performance assessment.";
        }
        if (currentMiners == 0) {
            return "The latest live pool snapshot reports zero miners. "
                    + "This is an aggregate pool count, not proof that a "
                    + "particular device has stopped mining.";
        }

        String workerEvidence = minersFresh
                ? " Worker data is also live."
                : hasMiners
                        ? " Worker records are retained but stale."
                        : " Worker data has not yet been verified.";

        return "LIVE OBSERVATION: the pool reports "
                + formatHashrate(currentHashrate) + " and "
                + currentMiners + " miners." + workerEvidence
                + " These are aggregate measurements, not a complete "
                + "assessment of system health.";
    }

    private void fetchStats() {
        if (!alive || !sessionUnlocked || !statsBusy.compareAndSet(false, true)) return;
        io.execute(() -> {
            HttpURLConnection c = null;
            try {
                c = open("stats");
                JSONObject root = new JSONObject(read(c.getInputStream()));
                JSONObject stats = root.optJSONObject("stats");
                if (stats == null || !root.has("hashrate") || !root.has("minersTotal"))
                    throw new IOException("Pool snapshot not ready");
                double hr = root.optDouble("hashrate", Double.NaN);
                int miners = root.optInt("minersTotal", -1);
                int matured = root.optInt("maturedTotal", -1);
                int immature = root.optInt("immatureTotal", -1);
                int cand = root.optInt("candidatesTotal", -1);
                if (Double.isNaN(hr) || miners < 0 || matured < 0 || immature < 0 || cand < 0)
                    throw new IOException("Incomplete pool snapshot");
                JSONArray nodes = root.optJSONArray("nodes");
                long height = 0L;
                String difficulty = "Unavailable";
                if (nodes != null) {
                    for (int i = 0; i < nodes.length(); i++) {
                        JSONObject node = nodes.optJSONObject(i);
                        if (node == null) continue;
                        long h = parseLong(node.optString("height", "0"));
                        if (h >= height) {
                            height = h;
                            String d = node.optString("difficulty", "");
                            if (!d.isEmpty()) difficulty = compactBigNumber(d);
                        }
                    }
                }
                final long finalHeight = height;
                final String finalDifficulty = difficulty;
                runOnUiThread(() -> {
                    if (!alive || !sessionUnlocked) return;
                    if (!hasStats) {
                        recordCommandActivity("First complete pool statistics snapshot received.");
                    } else if (!statsFresh) {
                        recordCommandActivity("Pool statistics feed recovered.");
                    }
                    currentHashrate = hr;
                    currentMiners = miners;
                    currentMatured = matured;
                    currentImmature = immature;
                    currentCandidates = cand;
                    currentHeight = finalHeight;
                    currentDifficulty = finalDifficulty;
                    lastSnapshotTime = System.currentTimeMillis();
                    hasStats = true;
                    statsFresh = true;
                    feedMessage = "LIVE";
                    updateMetrics();
                });
            } catch (Exception e) {
                runOnUiThread(() -> {
                    if (!alive || !sessionUnlocked) return;
                    if (statsFresh) {
                        recordCommandActivity("Pool statistics feed interrupted; last snapshot retained as stale.");
                    }
                    statsFresh = false;
                    if (!hasStats) feedMessage = "FEED UNAVAILABLE";
                    updateMetrics();
                });
            } finally {
                if (c != null) c.disconnect();
                statsBusy.set(false);
            }
        });
    }

    private void fetchMiners() {
        if (!alive || !sessionUnlocked || !minersBusy.compareAndSet(false, true)) return;
        io.execute(() -> {
            HttpURLConnection c = null;
            try {
                c = open("miners");
                JSONObject root = new JSONObject(read(c.getInputStream()));
                JSONObject miners = root.optJSONObject("miners");
                if (miners == null) throw new IOException("Miner list unavailable");

                int online = 0;
                int offline = 0;
                java.util.Iterator<String> keys = miners.keys();
                while (keys.hasNext()) {
                    JSONObject miner = miners.optJSONObject(keys.next());
                    if (miner == null) continue;
                    if (miner.optBoolean("offline", true)) offline++;
                    else online++;
                }

                final int on = online;
                final int off = offline;
                final JSONObject snapshot = miners;
                runOnUiThread(() -> {
                    if (!alive || !sessionUnlocked) return;
                    String event = "";
                    if (previousMinerSnapshot != null) {
                        java.util.Iterator<String> currentKeys = snapshot.keys();
                        while (currentKeys.hasNext()) {
                            String key = currentKeys.next();
                            JSONObject current = snapshot.optJSONObject(key);
                            JSONObject previous = previousMinerSnapshot.optJSONObject(key);

                            if (previous == null) {
                                event = "A new miner has appeared in the pool feed. JETT can inspect its reported status.";
                                break;
                            }

                            if (current != null && current.has("offline") && previous.has("offline")) {
                                boolean wasOffline = previous.optBoolean("offline", true);
                                boolean isOffline = current.optBoolean("offline", true);
                                if (wasOffline != isOffline) {
                                    event = isOffline
                                        ? "A miner status changed to offline in the latest pool snapshot."
                                        : "A miner has returned online in the latest pool snapshot.";
                                    break;
                                }
                            }
                        }
                    }
                    if (!hasMiners) {
                        recordCommandActivity("First verified worker snapshot received: "
                                + on + " online, " + off + " offline.");
                    } else if (!minersFresh) {
                        recordCommandActivity("Worker telemetry feed recovered.");
                    } else if (onlineMiners != on || offlineMiners != off) {
                        recordCommandActivity("Worker counts changed: "
                                + on + " online, " + off + " offline.");
                    }
                    previousMinerSnapshot = snapshot;
                    if (!event.isEmpty()) {
                        recordCommandActivity(event);
                        jettLatestEvent = event;
                        if (jettEventText != null && jettEventCard != null) {
                            jettEventText.setText(event);
                            jettEventCard.setVisibility(View.VISIBLE);
                        }
                    }

                    onlineMiners = on;
                    offlineMiners = off;
                    minerRecords = snapshot;
                    hasMiners = true;
                    minersFresh = true;
                    updateMetrics();
                });
            } catch (Exception ignored) {
                runOnUiThread(() -> {
                    if (!alive || !sessionUnlocked) return;
                    if (minersFresh) {
                        recordCommandActivity("Worker telemetry feed interrupted; last snapshot retained as stale.");
                    }
                    minersFresh = false;
                    updateMetrics();
                });
            } finally {
                if (c != null) c.disconnect();
                minersBusy.set(false);
            }
        });
    }

    private void fetchBlocks() {
        if (!alive || !sessionUnlocked || !blocksBusy.compareAndSet(false, true)) return;
        io.execute(() -> {
            HttpURLConnection c = null;
            try {
                c = open("blocks");
                JSONObject root = new JSONObject(read(c.getInputStream()));
                if (!root.has("matured") && !root.has("immature")
                        && !root.has("candidates")) {
                    throw new IOException("Block records unavailable");
                }

                final JSONArray candidates = root.optJSONArray("candidates");
                final JSONArray immature = root.optJSONArray("immature");
                final JSONArray matured = root.optJSONArray("matured");
                final int candidateCount = root.optInt("candidatesTotal",
                        candidates == null ? 0 : candidates.length());
                final int immatureCount = root.optInt("immatureTotal",
                        immature == null ? 0 : immature.length());
                final int maturedCount = root.optInt("maturedTotal",
                        matured == null ? 0 : matured.length());

                runOnUiThread(() -> {
                    if (!alive || !sessionUnlocked) return;
                    if (!hasBlocks) {
                        recordCommandActivity("First verified block lifecycle snapshot received.");
                    } else if (!blocksFresh) {
                        recordCommandActivity("Block lifecycle feed recovered.");
                    } else if (blockCandidateCount != candidateCount
                            || blockImmatureCount != immatureCount
                            || blockMaturedCount != maturedCount) {
                        recordCommandActivity("Block lifecycle counts changed: "
                                + candidateCount + " candidates, "
                                + immatureCount + " immature, "
                                + maturedCount + " matured.");
                    }
                    candidateRecords = candidates;
                    immatureRecords = immature;
                    maturedRecords = matured;
                    blockCandidateCount = candidateCount;
                    blockImmatureCount = immatureCount;
                    blockMaturedCount = maturedCount;
                    hasBlocks = true;
                    blocksFresh = true;
                    updateMetrics();
                });
            } catch (Exception ignored) {
                runOnUiThread(() -> {
                    if (!alive || !sessionUnlocked) return;
                    if (blocksFresh) {
                        recordCommandActivity("Block lifecycle feed interrupted; last records retained as stale.");
                    }
                    blocksFresh = false;
                    updateMetrics();
                });
            } finally {
                if (c != null) c.disconnect();
                blocksBusy.set(false);
            }
        });
    }

    private HttpURLConnection open(String endpoint) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(API + endpoint).openConnection();
        c.setRequestMethod("GET");
        c.setConnectTimeout(8000);
        c.setReadTimeout(8000);
        c.setUseCaches(false);
        c.setRequestProperty("Accept", "application/json");
        c.setRequestProperty("Cache-Control", "no-cache");
        int code = c.getResponseCode();
        if (code != HttpURLConnection.HTTP_OK) {
            c.disconnect();
            throw new IOException("HTTP " + code);
        }
        return c;
    }

    private String read(InputStream input) throws IOException {
        StringBuilder body = new StringBuilder();
        try (BufferedReader r = new BufferedReader(new InputStreamReader(input, StandardCharsets.UTF_8))) {
            String line;
            while ((line = r.readLine()) != null) body.append(line);
        }
        return body.toString();
    }

    private void registerNetworkMonitor() {
        if (!alive || !sessionUnlocked || networkCallback != null) return;
        NetworkRequest request = new NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET).build();
        networkCallback = new ConnectivityManager.NetworkCallback() {
            @Override public void onAvailable(Network network) {
                fetchStats(); fetchMiners(); fetchBlocks(); refreshNetworkStatus();
            }
            @Override public void onLost(Network network) {
                refreshNetworkStatus();
            }
            @Override public void onCapabilitiesChanged(Network network, NetworkCapabilities caps) {
                refreshNetworkStatus();
            }
        };
        try {
            connectivity.registerNetworkCallback(request, networkCallback);
        } catch (Exception ignored) {
        }
        refreshNetworkStatus();
    }

    private void unregisterNetworkMonitor() {
        if (networkCallback == null) return;
        try {
            connectivity.unregisterNetworkCallback(networkCallback);
        } catch (Exception ignored) { }
        networkCallback = null;
    }

    private void refreshNetworkStatus() {
        if (!alive || !sessionUnlocked) return;
        Network[] available;
        try {
            available = connectivity.getAllNetworks();
        } catch (Exception e) {
            networkStatus = "Android network status unavailable.";
            runOnUiThread(() -> {
                if (networkStatusText != null) networkStatusText.setText(networkStatus);
            });
            return;
        }
        if (available.length == 0) {
            networkStatus = "No active internet-capable network detected.";
            runOnUiThread(() -> {
                if (networkStatusText != null) networkStatusText.setText(networkStatus);
            });
            return;
        }
        io.execute(() -> {
            StringBuilder report = new StringBuilder();
            for (Network network : available) {
                if (!alive || !sessionUnlocked) return;
                NetworkCapabilities caps;
                try {
                    caps = connectivity.getNetworkCapabilities(network);
                } catch (Exception e) {
                    continue;
                }
                if (caps == null || !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET))
                    continue;
                boolean wifi = caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI);
                boolean cellular = caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR);
                String kind = wifi ? "WI-FI" : (cellular ? "CELLULAR" : "OTHER");
                String validation = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                        ? "ANDROID VALIDATED" : "NOT VALIDATED";
                String probe = probeNetwork(network);
                if (report.length() > 0) report.append("\n");
                report.append(kind).append("  ·  ").append(validation)
                        .append("\nIndependent DNS / TCP 443 probe: ").append(probe);
            }
            final String result = report.length() == 0
                    ? "No internet-capable Wi-Fi or cellular network detected."
                    : report.toString();
            networkStatus = result;
            runOnUiThread(() -> {
                if (alive && networkStatusText != null) networkStatusText.setText(result);
            });
        });
    }

    private String probeNetwork(Network network) {
        Socket socket = null;
        try {
            InetAddress[] addresses = network.getAllByName("connectivitycheck.gstatic.com");
            if (addresses.length == 0) return "DNS failed";
            socket = network.getSocketFactory().createSocket();
            socket.connect(new InetSocketAddress(addresses[0], 443), 4000);
            return "DNS OK · TCP/443 OK";
        } catch (Exception e) {
            return "unavailable (" + e.getClass().getSimpleName() + ")";
        } finally {
            if (socket != null) {
                try { socket.close(); } catch (IOException ignored) { }
            }
        }
    }

    private String formatHashrate(double value) {
        if (Double.isNaN(value) || Double.isInfinite(value) || value < 0) return "—";
        String[] units = {"H/s", "KH/s", "MH/s", "GH/s", "TH/s", "PH/s"};
        int i = 0;
        while (value >= 1000 && i < units.length - 1) { value /= 1000; i++; }
        return String.format(Locale.US, "%.2f %s", value, units[i]);
    }

    private String compactBigNumber(String value) {
        try {
            java.math.BigDecimal n = new java.math.BigDecimal(value);
            if (n.signum() == 0) return "0";
            return n.stripTrailingZeros().toPlainString();
        } catch (Exception e) { return value; }
    }

    private long parseLong(String value) {
        try { return Long.parseLong(value); } catch (Exception e) { return 0L; }
    }

    private String longNumber(long value) {
        return String.format(Locale.US, "%,d", value);
    }

    private String time(long millis) {
        return new java.text.SimpleDateFormat("HH:mm:ss", Locale.getDefault())
                .format(new java.util.Date(millis));
    }


    private TextView jettVoiceButton(String label, Runnable action) {
        TextView control = text(label, CYAN, 9);
        control.setGravity(Gravity.CENTER);
        control.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        control.setPadding(dp(5), dp(13), dp(5), dp(13));
        control.setBackground(round(
                Color.rgb(13, 30, 36), 9,
                Color.rgb(42, 83, 91)));
        control.setOnClickListener(v -> action.run());
        return control;
    }

    private void updateJettAutoSpeakLabel() {
        if (jettAutoSpeakControl == null) return;
        boolean enabled = getSharedPreferences(
                "midnight_jett_voice", Context.MODE_PRIVATE)
                .getBoolean("auto_speak", true);
        jettAutoSpeakControl.setText(
                enabled ? "AUTO SPEAK: ON" : "AUTO SPEAK: OFF");
        jettAutoSpeakControl.setTextColor(enabled ? MINT : GOLD);
    }

    private void setJettVoiceStatus(String message, int color) {
        if (jettVoiceStatus != null) {
            jettVoiceStatus.setText(message);
            jettVoiceStatus.setTextColor(color);
        }
    }

    private void ensureJettTts() {
        if (jettTts != null) return;

        setJettVoiceStatus("INITIALIZING SPEECH ENGINE...", CYAN);

        try {
            jettTts = new TextToSpeech(
                    getApplicationContext(), status -> {
                TextToSpeech engine = jettTts;

                if (status != TextToSpeech.SUCCESS || engine == null) {
                    jettTtsReady = false;
                    if (engine != null) {
                        engine.shutdown();
                        jettTts = null;
                    }
                    setJettVoiceStatus(
                            "SPEECH ENGINE UNAVAILABLE. CHECK ANDROID TTS.",
                            GOLD);
                    return;
                }

                try {
                    android.content.SharedPreferences prefs =
                            getSharedPreferences(
                                    "midnight_jett_voice",
                                    Context.MODE_PRIVATE);

                    String preferredTag = prefs.getString(
                            "language_tag",
                            Locale.getDefault().toLanguageTag());
                    Locale preferredLocale = Locale.forLanguageTag(preferredTag);

                    int languageResult = engine.setLanguage(preferredLocale);

                    if (languageResult == TextToSpeech.LANG_MISSING_DATA
                            || languageResult == TextToSpeech.LANG_NOT_SUPPORTED) {
                        engine.setLanguage(Locale.getDefault());
                    }

                    engine.setSpeechRate(
                            prefs.getFloat("speech_rate", 1.0f));
                    engine.setPitch(
                            prefs.getFloat("speech_pitch", 1.0f));

                    String voiceId = prefs.getString("voice_id", "");
                    if (!voiceId.isEmpty() && engine.getVoices() != null) {
                        for (Voice voice : engine.getVoices()) {
                            if (voiceId.equals(voice.getName())) {
                                engine.setVoice(voice);
                                break;
                            }
                        }
                    }

                    jettTtsReady = true;
                    setJettVoiceStatus(
                            "JETT SPEECH ENGINE  /  ONLINE", MINT);

                    if (!jettPendingSpeech.isEmpty()) {
                        String pending = jettPendingSpeech;
                        jettPendingSpeech = "";
                        speakJett(pending, true);
                    }
                } catch (RuntimeException error) {
                    jettTtsReady = false;
                    engine.shutdown();
                    if (jettTts == engine) jettTts = null;
                    setJettVoiceStatus(
                            "SPEECH INITIALIZATION FAILED. TRY AGAIN.",
                            GOLD);
                }
            });
        } catch (RuntimeException error) {
            jettTts = null;
            jettTtsReady = false;
            setJettVoiceStatus(
                    "ANDROID SPEECH ENGINE COULD NOT START.",
                    GOLD);
        }
    }

    private void speakJett(String message, boolean force) {
        if (message == null || message.trim().isEmpty()) return;

        jettLastAnswer = message.trim();

        boolean autoSpeak = getSharedPreferences(
                "midnight_jett_voice", Context.MODE_PRIVATE)
                .getBoolean("auto_speak", true);

        if (!force && !autoSpeak) return;

        ensureJettTts();

        if (!jettTtsReady || jettTts == null) {
            jettPendingSpeech = message.trim();
            return;
        }

        jettTts.speak(
                message.trim(),
                TextToSpeech.QUEUE_FLUSH,
                null,
                "JETT-" + System.currentTimeMillis());

        setJettVoiceStatus("JETT IS SPEAKING...", MINT);
    }

    private void stopJettAudio() {
        if (jettTts != null) {
            jettTts.stop();
        }
        if (jettRecognizer != null) {
            jettRecognizer.cancel();
        }
        jettPendingSpeech = "";
        setJettVoiceStatus("AUDIO STOPPED.", GOLD);
    }


    private boolean jettIsUsableLocale(Locale locale) {
        if (locale == null) return false;

        String language = locale.getLanguage();
        if (language == null || language.isEmpty()) return false;

        String tag = locale.toLanguageTag().toLowerCase(Locale.ROOT);

        // Reject Android TTS private-use and implementation-specific locales.
        if (!locale.getVariant().isEmpty()) return false;
        if (locale.getExtension(Locale.PRIVATE_USE_EXTENSION) != null) return false;
        if (tag.contains("-x-") || tag.contains("lvariant")) return false;

        return language.matches("[a-z]{2,3}");
    }

    private Locale jettCleanLocale(Locale source) {
        if (source == null) return Locale.getDefault();

        String language = source.getLanguage();

        if (language != null && language.length() == 3) {
            for (Locale known : Locale.getAvailableLocales()) {
                try {
                    if (known.getLanguage().length() == 2
                            && known.getISO3Language()
                                    .equalsIgnoreCase(language)) {
                        language = known.getLanguage();
                        break;
                    }
                } catch (Exception ignored) {}
            }
        }

        try {
            Locale.Builder builder = new Locale.Builder()
                    .setLanguage(language == null || language.isEmpty()
                            ? "en" : language);
            if (!source.getCountry().isEmpty()) {
                builder.setRegion(source.getCountry());
            }
            return builder.build();
        } catch (Exception ignored) {
            return new Locale(language == null ? "en" : language,
                    source.getCountry());
        }
    }

    private String jettLanguageName(Locale locale) {
        Locale clean = jettCleanLocale(locale);
        String nativeName = clean.getDisplayName(clean);
        String englishName = clean.getDisplayName(Locale.ENGLISH);

        if (nativeName == null || nativeName.trim().isEmpty()) {
            return clean.toLanguageTag();
        }
        if (englishName != null
                && !englishName.equalsIgnoreCase(nativeName)) {
            return nativeName + "  (" + englishName + ")";
        }
        return nativeName;
    }


    private ArrayList<Locale> jettBuiltInLanguageCatalogue() {
        String[] tags = {
            "en", "en-US", "en-GB", "en-NG",
            "fr", "fr-FR", "fr-CA",
            "es", "es-ES", "es-MX",
            "pt", "pt-BR", "pt-PT",
            "ar", "ar-SA", "ar-EG",
            "de", "de-DE", "it", "it-IT",
            "nl", "nl-NL", "ru", "ru-RU",
            "zh", "zh-CN", "zh-TW",
            "ja", "ja-JP", "ko", "ko-KR",
            "hi", "hi-IN", "ur", "ur-PK",
            "tr", "tr-TR", "fa", "fa-IR",
            "sw", "sw-KE", "ha", "ha-NG",
            "ig", "ig-NG", "yo", "yo-NG",
            "zu", "am", "bn", "bn-BD",
            "pa", "ta", "te", "th",
            "vi", "id", "ms", "fil",
            "uk", "pl", "sv", "da",
            "no", "fi", "el", "he",
            "ro", "hu", "cs", "sk",
            "bg", "hr", "sr", "ca",
            "eu", "gl", "af", "sq"
        };

        java.util.LinkedHashMap<String, Locale> catalogue =
                new java.util.LinkedHashMap<>();

        for (String tag : tags) {
            Locale locale = Locale.forLanguageTag(tag);
            if (locale.getLanguage().isEmpty()) continue;

            catalogue.putIfAbsent(
                    locale.toLanguageTag().toLowerCase(Locale.ROOT),
                    locale);
        }

        ArrayList<Locale> result =
                new ArrayList<>(catalogue.values());

        result.sort((a, b) ->
                jettLanguageName(a).compareToIgnoreCase(jettLanguageName(b)));

        return result;
    }

    private void showJettVoices() {
        ensureJettTts();

        ArrayList<Locale> languages = jettBuiltInLanguageCatalogue();

        LinearLayout panel = new LinearLayout(this);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setPadding(dp(16), dp(12), dp(16), dp(8));

        TextView intro = text(
                "SELECT JETT'S LANGUAGE. SPEECH VOICE AVAILABILITY IS CHECKED SEPARATELY.",
                MUTED, 10);
        panel.addView(intro);

        EditText search = new EditText(this);
        search.setSingleLine(true);
        search.setTextColor(WHITE);
        search.setHintTextColor(MUTED);
        search.setHint("Search languages...");
        search.setTextSize(13);
        panel.addView(search);

        android.widget.ListView list = new android.widget.ListView(this);
        panel.addView(list, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(350)));

        ArrayList<Locale> visibleLocales = new ArrayList<>();
        ArrayList<String> labels = new ArrayList<>();

        android.widget.ArrayAdapter<String> adapter =
                new android.widget.ArrayAdapter<String>(
                        this,
                        android.R.layout.simple_list_item_1,
                        labels) {
                    @Override
                    public android.view.View getView(
                            int position,
                            android.view.View convertView,
                            android.view.ViewGroup parent) {
                        TextView item = (TextView) super.getView(
                                position, convertView, parent);
                        item.setTextColor(WHITE);
                        item.setTextSize(15);
                        item.setPadding(dp(14), dp(15), dp(12), dp(15));
                        item.setBackgroundColor(Color.TRANSPARENT);
                        return item;
                    }
                };

        list.setDivider(new android.graphics.drawable.ColorDrawable(
                Color.rgb(48, 59, 68)));
        list.setDividerHeight(dp(1));
        list.setAdapter(adapter);

        Runnable filterLanguages = () -> {
            String query = search.getText().toString()
                    .trim().toLowerCase(Locale.ROOT);

            visibleLocales.clear();
            adapter.clear();

            for (Locale locale : languages) {
                String name = jettLanguageName(locale);
                String tag = locale.toLanguageTag();

                String searchable = (name + " "
                        + locale.getDisplayName(Locale.ENGLISH) + " "
                        + tag).toLowerCase(Locale.ROOT);

                if (query.isEmpty() || searchable.contains(query)) {
                    visibleLocales.add(locale);
                    adapter.add(name + "   /   " + tag);
                }
            }

            adapter.notifyDataSetChanged();
        };

        filterLanguages.run();

        search.addTextChangedListener(new android.text.TextWatcher() {
            @Override public void beforeTextChanged(
                    CharSequence value, int start, int count, int after) {}

            @Override public void onTextChanged(
                    CharSequence value, int start, int before, int count) {
                filterLanguages.run();
            }

            @Override public void afterTextChanged(
                    android.text.Editable value) {}
        });

        android.app.AlertDialog dialog =
                new android.app.AlertDialog.Builder(this)
                        .setTitle("JETT  /  LANGUAGE CENTRE")
                        .setView(panel)
                        .setNeutralButton("ADD LANGUAGE DATA", (d, which) -> {
                            try {
                                startActivity(new Intent(
                                        "com.android.settings.TTS_SETTINGS"));
                            } catch (Exception ignored) {
                                startActivity(new Intent(
                                        android.provider.Settings.ACTION_SETTINGS));
                            }
                        })
                        .setNegativeButton("CLOSE", null)
                        .create();

        dialog.setOnShowListener(ignored -> {
            android.view.Window window = dialog.getWindow();
            if (window != null) {
                window.setBackgroundDrawable(
                        new android.graphics.drawable.ColorDrawable(
                                Color.rgb(13, 18, 24)));
            }

            int titleId = getResources().getIdentifier(
                    "alertTitle", "id", "android");
            TextView title = dialog.findViewById(titleId);
            if (title != null) title.setTextColor(WHITE);

            if (dialog.getButton(
                    android.app.AlertDialog.BUTTON_NEUTRAL) != null) {
                dialog.getButton(
                        android.app.AlertDialog.BUTTON_NEUTRAL)
                        .setTextColor(MINT);
            }

            if (dialog.getButton(
                    android.app.AlertDialog.BUTTON_NEGATIVE) != null) {
                dialog.getButton(
                        android.app.AlertDialog.BUTTON_NEGATIVE)
                        .setTextColor(WHITE);
            }
        });

        list.setOnItemClickListener((parent, view, position, id) -> {
            if (position < 0 || position >= visibleLocales.size()) return;

            Locale selected = visibleLocales.get(position);

            getSharedPreferences(
                    "midnight_jett_voice", Context.MODE_PRIVATE)
                    .edit()
                    .putString("language_tag", selected.toLanguageTag())
                    .remove("voice_id")
                    .apply();

            dialog.dismiss();

            if (jettTtsReady && jettTts != null) {
                int result = jettTts.setLanguage(selected);

                if (result == TextToSpeech.LANG_MISSING_DATA
                        || result == TextToSpeech.LANG_NOT_SUPPORTED) {
                    setJettVoiceStatus(
                            "LANGUAGE SAVED  /  NO INSTALLED SPEECH VOICE FOR "
                                    + jettLanguageName(selected),
                            GOLD);
                    return;
                }

                setJettVoiceStatus(
                        "LANGUAGE SELECTED  /  " + jettLanguageName(selected),
                        MINT);
                showJettVoicesForLanguage(selected);
            } else {
                setJettVoiceStatus(
                        "LANGUAGE SAVED  /  SPEECH ENGINE INITIALIZING",
                        MINT);
            }
        });

        dialog.show();
    }

    private void showJettVoicesForLanguage(Locale locale) {
        if (jettTts == null || !jettTtsReady) return;

        ArrayList<Voice> matching = new ArrayList<>();
        java.util.Set<Voice> available = jettTts.getVoices();

        if (available != null) {
            for (Voice voice : available) {
                Locale voiceLocale = jettCleanLocale(voice.getLocale());
                if (voiceLocale.getLanguage()
                        .equalsIgnoreCase(locale.getLanguage())) {
                    matching.add(voice);
                }
            }
        }

        matching.sort((a, b) ->
                a.getName().compareToIgnoreCase(b.getName()));

        if (matching.isEmpty()) {
            setJettVoiceStatus(
                    "NO INSTALLED VOICE FOR " + jettLanguageName(locale)
                            + ". INSTALL MORE ANDROID TTS DATA.",
                    GOLD);
            return;
        }

        String[] labels = new String[matching.size()];
        for (int i = 0; i < matching.size(); i++) {
            labels[i] = "VOICE " + (i + 1) + "  /  "
                    + jettLanguageName(matching.get(i).getLocale());
        }

        new android.app.AlertDialog.Builder(this)
                .setTitle("JETT  /  SELECT VOICE")
                .setItems(labels, (dialog, which) -> {
                    Voice selected = matching.get(which);
                    int result = jettTts.setVoice(selected);

                    if (result == TextToSpeech.SUCCESS) {
                        getSharedPreferences(
                                "midnight_jett_voice", Context.MODE_PRIVATE)
                                .edit()
                                .putString("language_tag", locale.toLanguageTag())
                                .putString("voice_id", selected.getName())
                                .apply();

                        setJettVoiceStatus(
                                "ACTIVE  /  " + jettLanguageName(locale)
                                        + "  /  VOICE " + (which + 1),
                                MINT);

                        jettTts.speak(
                                "Hello. This is your selected JETT voice.",
                                TextToSpeech.QUEUE_FLUSH,
                                null,
                                "JETT-VOICE-PREVIEW");
                    } else {
                        setJettVoiceStatus(
                                "VOICE COULD NOT BE ACTIVATED.", GOLD);
                    }
                })
                .setNegativeButton("BACK", (dialog, which) -> showJettVoices())
                .show();
    }

    private void showJettSpeechSettings() {
        ensureJettTts();

        android.content.SharedPreferences prefs =
                getSharedPreferences(
                        "midnight_jett_voice",
                        Context.MODE_PRIVATE);

        LinearLayout panel = new LinearLayout(this);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setPadding(dp(20), dp(12), dp(20), dp(4));

        TextView speedLabel = text("SPEAKING SPEED", WHITE, 11);
        panel.addView(speedLabel);

        android.widget.SeekBar speed = new android.widget.SeekBar(this);
        speed.setMax(15);
        speed.setProgress(Math.max(0, Math.min(15,
                Math.round((prefs.getFloat("speech_rate", 1.0f) - 0.5f)
                        * 10f))));
        panel.addView(speed);

        TextView pitchLabel = text("VOICE PITCH", WHITE, 11);
        pitchLabel.setPadding(0, dp(12), 0, 0);
        panel.addView(pitchLabel);

        android.widget.SeekBar pitch = new android.widget.SeekBar(this);
        pitch.setMax(15);
        pitch.setProgress(Math.max(0, Math.min(15,
                Math.round((prefs.getFloat("speech_pitch", 1.0f) - 0.5f)
                        * 10f))));
        panel.addView(pitch);

        new android.app.AlertDialog.Builder(this)
                .setTitle("JETT  /  SPEECH PROFILE")
                .setView(panel)
                .setNegativeButton("CANCEL", null)
                .setPositiveButton("SAVE", (dialog, which) -> {
                    float rate = 0.5f + speed.getProgress() / 10f;
                    float tone = 0.5f + pitch.getProgress() / 10f;

                    prefs.edit()
                            .putFloat("speech_rate", rate)
                            .putFloat("speech_pitch", tone)
                            .apply();

                    if (jettTts != null && jettTtsReady) {
                        jettTts.setSpeechRate(rate);
                        jettTts.setPitch(tone);
                    }

                    setJettVoiceStatus(
                            "SPEECH PROFILE SAVED.", MINT);
                })
                .show();
    }

    private void startJettListening() {
        if (ContextCompat.checkSelfPermission(
                this, Manifest.permission.RECORD_AUDIO)
                != PackageManager.PERMISSION_GRANTED) {
            setJettVoiceStatus(
                    "MICROPHONE PERMISSION REQUIRED. ALLOW ACCESS TO START LISTENING.",
                    GOLD);
            requestPermissions(
                    new String[]{Manifest.permission.RECORD_AUDIO},
                    7303);
            return;
        }

        if (!SpeechRecognizer.isRecognitionAvailable(this)) {
            setJettVoiceStatus(
                    "NO ANDROID SPEECH RECOGNITION SERVICE IS AVAILABLE.",
                    GOLD);
            return;
        }

        if (jettRecognizer != null) {
            jettRecognizer.destroy();
            jettRecognizer = null;
        }

        try {
            jettRecognizer = SpeechRecognizer.createSpeechRecognizer(this);
            jettRecognizer.setRecognitionListener(
                new RecognitionListener() {
            @Override public void onReadyForSpeech(Bundle params) {
                setJettVoiceStatus("JETT IS LISTENING...", MINT);
            }

            @Override public void onBeginningOfSpeech() {
                setJettVoiceStatus("VOICE DETECTED  /  LISTENING", MINT);
            }

            @Override public void onRmsChanged(float rmsdB) {}
            @Override public void onBufferReceived(byte[] buffer) {}

            @Override public void onEndOfSpeech() {
                setJettVoiceStatus("PROCESSING YOUR VOICE...", CYAN);
            }

            @Override public void onError(int error) {
                setJettVoiceStatus(
                        "VOICE INPUT INTERRUPTED  /  CODE " + error,
                        GOLD);
            }

            @Override public void onResults(Bundle results) {
                ArrayList<String> matches = results.getStringArrayList(
                        SpeechRecognizer.RESULTS_RECOGNITION);

                if (matches != null && !matches.isEmpty()
                        && jettComposer != null) {
                    jettComposer.setText(matches.get(0));
                    jettComposer.setSelection(
                            jettComposer.getText().length());
                    setJettVoiceStatus(
                            "VOICE CAPTURED  /  REVIEW AND SEND",
                            MINT);
                } else {
                    setJettVoiceStatus(
                            "NO CLEAR SPEECH WAS DETECTED. TRY AGAIN.",
                            GOLD);
                }
            }

            @Override public void onPartialResults(Bundle partialResults) {}
            @Override public void onEvent(int eventType, Bundle params) {}
        });

        Intent intent = new Intent(
                RecognizerIntent.ACTION_RECOGNIZE_SPEECH);
        intent.putExtra(
                RecognizerIntent.EXTRA_LANGUAGE_MODEL,
                RecognizerIntent.LANGUAGE_MODEL_FREE_FORM);
        intent.putExtra(
                RecognizerIntent.EXTRA_LANGUAGE,
                getSharedPreferences(
                        "midnight_jett_voice", Context.MODE_PRIVATE)
                        .getString("language_tag",
                                Locale.getDefault().toLanguageTag()));
        intent.putExtra(
                RecognizerIntent.EXTRA_PARTIAL_RESULTS, true);
        intent.putExtra(
                RecognizerIntent.EXTRA_MAX_RESULTS, 1);

            setJettVoiceStatus("OPENING MICROPHONE...", CYAN);
            jettRecognizer.startListening(intent);
        } catch (RuntimeException error) {
            if (jettRecognizer != null) {
                try {
                    jettRecognizer.destroy();
                } catch (RuntimeException ignored) {}
                jettRecognizer = null;
            }
            setJettVoiceStatus(
                    "MICROPHONE SERVICE FAILED TO START. TRY AGAIN.",
                    GOLD);
        }
    }

    @Override protected void onDestroy() {
        alive = false;
        sessionUnlocked = false;

        if (jettRecognizer != null) {
            jettRecognizer.cancel();
            jettRecognizer.destroy();
            jettRecognizer = null;
        }
        if (jettTts != null) {
            jettTts.stop();
            jettTts.shutdown();
            jettTts = null;
        }
        handler.removeCallbacks(poll);
        unregisterNetworkMonitor();
        io.shutdownNow();
        super.onDestroy();
    }
}
