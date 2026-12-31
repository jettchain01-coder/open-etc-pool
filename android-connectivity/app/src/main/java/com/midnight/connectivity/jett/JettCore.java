package com.midnight.connectivity.jett;

import android.content.Context;

import java.util.List;

public final class JettCore {
    private final JettConversationStore memory;
    private volatile JettProvider provider;

    public JettCore(Context context) {
        memory = new JettConversationStore(context);
    }

    public void setProvider(JettProvider provider) {
        this.provider = provider;
    }

    public JettProvider getProvider() {
        return provider;
    }

    public List<JettConversationStore.Message> history() {
        return memory.read();
    }

    public String converse(String message) throws Exception {
        if (message == null || message.trim().isEmpty()) {
            throw new IllegalArgumentException("Message cannot be empty.");
        }

        JettProvider active = provider;

        if (active == null || !active.isAvailable()) {
            throw new IllegalStateException(
                    "JETT intelligence provider is not connected.");
        }

        List<JettConversationStore.Message> context = memory.read();
        String response = active.respond(message.trim(), context);

        if (response == null || response.trim().isEmpty()) {
            throw new IllegalStateException(
                    "The intelligence provider returned no response.");
        }

        if (!memory.appendExchange(message, response)) {
            throw new IllegalStateException(
                    "JETT could not persist the conversation.");
        }

        return response.trim();
    }

    public boolean clearConversation() {
        return memory.clear();
    }
}
