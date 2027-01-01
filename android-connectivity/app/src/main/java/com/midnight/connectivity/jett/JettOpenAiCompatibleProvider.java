package com.midnight.connectivity.jett;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URI;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.List;

public final class JettOpenAiCompatibleProvider implements JettProvider {

    private static final int CONNECT_TIMEOUT_MS = 15000;
    private static final int READ_TIMEOUT_MS = 60000;
    private static final int MAX_RESPONSE_BYTES = 2 * 1024 * 1024;

    private final String endpoint;
    private final String model;
    private final String apiKey;
    private final String responseLanguage;

    public JettOpenAiCompatibleProvider(
            String endpoint,
            String model,
            String apiKey) {
        this(endpoint, model, apiKey, "");
    }

    public JettOpenAiCompatibleProvider(
            String endpoint,
            String model,
            String apiKey,
            String responseLanguage) {

        this.endpoint = endpoint == null ? "" : endpoint.trim();
        this.model = model == null ? "" : model.trim();
        this.apiKey = apiKey == null ? "" : apiKey.trim();
        this.responseLanguage = responseLanguage == null
                ? "" : responseLanguage.trim();
    }

    @Override
    public String id() {
        return "openai-compatible";
    }

    @Override
    public boolean isAvailable() {
        if (endpoint.isEmpty() || model.isEmpty()) {
            return false;
        }

        try {
            URI uri = URI.create(completionUrl());
            String scheme = uri.getScheme();
            String host = uri.getHost();

            if (host == null || scheme == null) {
                return false;
            }

            boolean secure = "https".equalsIgnoreCase(scheme);
            boolean local = "localhost".equalsIgnoreCase(host)
                    || "127.0.0.1".equals(host)
                    || "::1".equals(host);

            if (!secure && !"http".equalsIgnoreCase(scheme)) {
                return false;
            }

            // Never send an API key to a non-local HTTP endpoint.
            return apiKey.isEmpty() || secure || local;

        } catch (Exception e) {
            return false;
        }
    }

    @Override
    public String respond(
            String message,
            List<JettConversationStore.Message> history) throws Exception {

        if (message == null || message.trim().isEmpty()) {
            throw new IllegalArgumentException("Message cannot be empty.");
        }

        if (!isAvailable()) {
            throw new IllegalStateException(
                    "JETT model provider configuration is invalid.");
        }

        HttpURLConnection connection = null;

        try {
            URL url = new URL(completionUrl());
            connection = (HttpURLConnection) url.openConnection();

            connection.setRequestMethod("POST");
            connection.setConnectTimeout(CONNECT_TIMEOUT_MS);
            connection.setReadTimeout(READ_TIMEOUT_MS);
            connection.setDoOutput(true);
            connection.setRequestProperty(
                    "Content-Type", "application/json; charset=utf-8");
            connection.setRequestProperty("Accept", "application/json");

            if (!apiKey.isEmpty()) {
                connection.setRequestProperty(
                        "Authorization", "Bearer " + apiKey);
            }

            JSONObject payload = new JSONObject();
            payload.put("model", model);

            JSONArray messages = new JSONArray();

            messages.put(new JSONObject()
                    .put("role", "system")
                    .put("content", systemInstructions()));

            if (history != null) {
                for (JettConversationStore.Message item : history) {
                    if (item == null || item.text == null
                            || item.text.trim().isEmpty()) {
                        continue;
                    }

                    messages.put(new JSONObject()
                            .put("role", item.user ? "user" : "assistant")
                            .put("content", item.text));
                }
            }

            messages.put(new JSONObject()
                    .put("role", "user")
                    .put("content", message.trim()));

            payload.put("messages", messages);

            JSONObject templateOptions = new JSONObject();
            templateOptions.put("enable_thinking", false);
            payload.put("chat_template_kwargs", templateOptions);

            byte[] body = payload.toString()
                    .getBytes(StandardCharsets.UTF_8);

            connection.setFixedLengthStreamingMode(body.length);

            try (OutputStream output = connection.getOutputStream()) {
                output.write(body);
                output.flush();
            }

            int status = connection.getResponseCode();

            InputStream stream = status >= 200 && status < 300
                    ? connection.getInputStream()
                    : connection.getErrorStream();

            String responseBody = readResponse(stream);

            if (status < 200 || status >= 300) {
                throw new IllegalStateException(
                        "JETT model server returned HTTP " + status
                                + ": " + responseBody);
            }

            JSONObject result = new JSONObject(responseBody);
            JSONArray choices = result.optJSONArray("choices");

            if (choices == null || choices.length() == 0) {
                throw new IllegalStateException(
                        "JETT model server returned no choices.");
            }

            JSONObject choice = choices.optJSONObject(0);
            JSONObject answer = choice == null
                    ? null : choice.optJSONObject("message");

            String content = answer == null
                    ? null : answer.optString("content", null);

            if (content == null || content.trim().isEmpty()) {
                throw new IllegalStateException(
                        "JETT model server returned an empty answer.");
            }

            return cleanContent(content);

        } finally {
            if (connection != null) {
                connection.disconnect();
            }
        }
    }

    private String completionUrl() {
        String value = endpoint.replaceAll("/+$", "");

        if (value.endsWith("/chat/completions")) {
            return value;
        }

        return value + "/chat/completions";
    }

    private String systemInstructions() {
        return "You are JETT, MIDNIGHT INTELLIGENCE. "
                + "Your principle is: "
                + JettIdentity.PRINCIPLE + " "
                + "You are an independent, capable conversational "
                + "intelligence, not merely a mining assistant. "
                + "Help with general knowledge, reasoning, explanations, "
                + "planning, research and problem-solving. "
                + "Be clear, thoughtful, natural and useful. "
                + "Distinguish verified facts from uncertainty. "
                + "Never invent actions, live data, sources or capabilities. "
                + "Do not claim to have performed an action unless it "
                + "actually happened. "
                + "Use MIDNIGHT context when relevant, but do not limit "
                + "your knowledge or identity to the MIDNIGHT ecosystem. "
                + (responseLanguage.isEmpty() ? "" :
                    "Respond in " + responseLanguage
                    + " by default. Keep your replies in that language "
                    + "unless the user explicitly requests another language. "
                    + "Preserve technical names, code and URLs where appropriate.");
    }

    private String readResponse(InputStream stream) throws Exception {
        if (stream == null) {
            return "";
        }

        try (InputStream input = stream;
             ByteArrayOutputStream output = new ByteArrayOutputStream()) {

            byte[] buffer = new byte[8192];
            int total = 0;
            int count;

            while ((count = input.read(buffer)) != -1) {
                total += count;

                if (total > MAX_RESPONSE_BYTES) {
                    throw new IllegalStateException(
                            "JETT model response exceeded the size limit.");
                }

                output.write(buffer, 0, count);
            }

            return new String(
                    output.toByteArray(), StandardCharsets.UTF_8);
        }
    }

    private static String cleanContent(String content) {
        if (content == null) {
            return "";
        }

        String cleaned = content.replaceAll(
                "(?is)<think>.*?</think>", "");
        cleaned = cleaned.replaceAll("(?i)</?think>", "");
        return cleaned.trim();
    }

}
