package com.midnight.connectivity.jett;

import java.util.List;

public interface JettProvider {
    String id();

    String respond(
            String message,
            List<JettConversationStore.Message> history
    ) throws Exception;

    default boolean isAvailable() {
        return true;
    }
}
