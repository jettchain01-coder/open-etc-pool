package com.midnight.connectivity.jett;

import java.util.Arrays;
import java.util.Collections;
import java.util.List;

public final class JettIdentity {
    public static final String NAME = "JETT";
    public static final String FULL_NAME = "MIDNIGHT INTELLIGENCE";
    public static final String VERSION = "1.0";
    public static final String PRINCIPLE =
            "Think clearly. Communicate honestly. Help meaningfully.";

    private JettIdentity() {}

    public static final class VoiceProfile {
        public final String id;
        public final String name;
        public final float pitch;
        public final float speed;

        public VoiceProfile(
                String id, String name, float pitch, float speed) {
            this.id = id;
            this.name = name;
            this.pitch = pitch;
            this.speed = speed;
        }
    }

    public static List<VoiceProfile> voices() {
        return Collections.unmodifiableList(Arrays.asList(
                new VoiceProfile("executive", "Executive", 0.90f, 0.95f),
                new VoiceProfile("natural", "Natural", 1.00f, 1.00f),
                new VoiceProfile("warm", "Warm", 0.95f, 0.90f),
                new VoiceProfile("bright", "Bright", 1.08f, 1.03f)
        ));
    }
}
