package com.midnight.connectivity.jett;

import android.content.Context;
import android.content.SharedPreferences;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

public final class JettConversationStore {
    private static final String PREFS = "midnight_jett_conversation";
    private static final String HISTORY = "history";
    private static final int MAX_MESSAGES = 100;

    private final SharedPreferences preferences;

    public static final class Message {
        public final boolean user;
        public final String text;
        public final long timestamp;

        public Message(boolean user, String text, long timestamp) {
            this.user = user;
            this.text = text;
            this.timestamp = timestamp;
        }
    }

    public JettConversationStore(Context context) {
        preferences = context.getApplicationContext()
                .getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public synchronized List<Message> read() {
        List<Message> result = new ArrayList<>();

        try {
            JSONArray data = new JSONArray(
                    preferences.getString(HISTORY, "[]"));

            int start = Math.max(0, data.length() - MAX_MESSAGES);

            for (int i = start; i < data.length(); i++) {
                JSONObject item = data.optJSONObject(i);
                if (item == null) continue;

                result.add(new Message(
                        item.optBoolean("user", false),
                        item.optString("message", ""),
                        item.optLong("timestamp", 0L)
                ));
            }
        } catch (Exception ignored) {
            // Preserve the application and return readable empty history.
        }

        return Collections.unmodifiableList(result);
    }

    public synchronized boolean append(boolean user, String text) {
        if (text == null || text.trim().isEmpty()) return false;

        try {
            JSONArray data = new JSONArray(
                    preferences.getString(HISTORY, "[]"));

            data.put(new JSONObject()
                    .put("user", user)
                    .put("message", text.trim())
                    .put("timestamp", System.currentTimeMillis()));

            JSONArray trimmed = new JSONArray();
            int start = Math.max(0, data.length() - MAX_MESSAGES);

            for (int i = start; i < data.length(); i++) {
                trimmed.put(data.get(i));
            }

            return preferences.edit()
                    .putString(HISTORY, trimmed.toString())
                    .commit();
        } catch (Exception e) {
            return false;
        }
    }

    public synchronized boolean appendExchange(
            String userText, String assistantText) {
        if (userText == null || userText.trim().isEmpty()
                || assistantText == null || assistantText.trim().isEmpty()) {
            return false;
        }

        try {
            JSONArray data = new JSONArray(
                    preferences.getString(HISTORY, "[]"));

            long timestamp = System.currentTimeMillis();

            data.put(new JSONObject()
                    .put("user", true)
                    .put("message", userText.trim())
                    .put("timestamp", timestamp));

            data.put(new JSONObject()
                    .put("user", false)
                    .put("message", assistantText.trim())
                    .put("timestamp", timestamp));

            JSONArray trimmed = new JSONArray();
            int start = Math.max(0, data.length() - MAX_MESSAGES);

            for (int i = start; i < data.length(); i++) {
                trimmed.put(data.get(i));
            }

            return preferences.edit()
                    .putString(HISTORY, trimmed.toString())
                    .commit();

        } catch (Exception e) {
            return false;
        }
    }

    public synchronized boolean clear() {
        return preferences.edit().remove(HISTORY).commit();
    }
}
