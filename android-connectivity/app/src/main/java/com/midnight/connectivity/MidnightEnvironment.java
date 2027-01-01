package com.midnight.connectivity;

/**
 * First-class MIDNIGHT environments.
 * Legacy pages remain available during the gradual migration.
 */
public enum MidnightEnvironment {
    COMMAND("COMMAND", "HOME"),
    OPERATIONS("OPERATIONS", "MINING"),
    ECOSYSTEM("ECOSYSTEM", "WALLET"),
    JETT("JETT", "JETT"),
    SETTINGS("SETTINGS", "SETTINGS");

    private final String title;
    private final String defaultPage;

    MidnightEnvironment(String title, String defaultPage) {
        this.title = title;
        this.defaultPage = defaultPage;
    }

    public String title() {
        return title;
    }

    public String defaultPage() {
        return defaultPage;
    }

    public static MidnightEnvironment fromLegacyPage(String page) {
        if (page == null) return COMMAND;

        switch (page) {
            case "MINING":
            case "BLOCKS":
            case "NETWORK":
                return OPERATIONS;
            case "WALLET":
                return ECOSYSTEM;
            case "JETT":
                return JETT;
            case "SETTINGS":
                return SETTINGS;
            case "HOME":
            default:
                return COMMAND;
        }
    }
}
