package main

import (
	"testing"
	"time"
)

func safetyEvent(at, status string) PowerEvent {
	return PowerEvent{
		Timestamp: at,
		Safety: &SafetyAssessment{
			Status: status,
			Reason: "test",
		},
	}
}

func TestAnalyzeSafetyHistoryDurations(t *testing.T) {
	events := []PowerEvent{
		safetyEvent("2026-12-21T01:00:00Z", "NORMAL"),
		safetyEvent("2026-12-21T01:10:00Z", "LOW_BATTERY"),
		safetyEvent("2026-12-21T01:25:00Z", "LOW_BATTERY"),
	}

	got := AnalyzeSafetyHistory(events)

	if got.Observations != 3 || got.Transitions != 1 ||
		got.Intervals != 2 {
		t.Fatalf("unexpected safety summary: %+v", got)
	}

	if got.Durations["NORMAL"] != 10*time.Minute ||
		got.Durations["LOW_BATTERY"] != 15*time.Minute {
		t.Fatalf("incorrect safety durations: %+v", got.Durations)
	}

	if !got.Ongoing || got.LatestStatus != "LOW_BATTERY" {
		t.Fatalf("latest safety state incorrect: %+v", got)
	}
}

func TestAnalyzeSafetyHistoryMissingAssessmentBreaksInterval(t *testing.T) {
	events := []PowerEvent{
		safetyEvent("2026-12-21T01:00:00Z", "NORMAL"),
		{
			Timestamp: "2026-12-21T01:10:00Z",
		},
		safetyEvent("2026-12-21T01:20:00Z", "LOW_BATTERY"),
	}

	got := AnalyzeSafetyHistory(events)

	if got.MissingAssessments != 1 || got.Intervals != 0 {
		t.Fatalf("missing assessment did not break interval: %+v", got)
	}

	if len(got.Durations) != 0 {
		t.Fatalf("invented duration across missing assessment: %+v", got.Durations)
	}
}

func TestAnalyzeSafetyHistoryInvalidTimestampSuppressesDurations(t *testing.T) {
	events := []PowerEvent{
		safetyEvent("2026-12-21T01:00:00Z", "NORMAL"),
		safetyEvent("invalid-time", "LOW_BATTERY"),
		safetyEvent("2026-12-21T01:20:00Z", "THERMAL_WARNING"),
	}

	got := AnalyzeSafetyHistory(events)

	if got.InvalidTimestamps != 1 || got.Intervals != 0 ||
		got.Transitions != 0 {
		t.Fatalf("invalid timestamp handling failed: %+v", got)
	}

	if len(got.Durations) != 0 {
		t.Fatalf("durations should be suppressed: %+v", got.Durations)
	}
}

func TestAnalyzeSafetyHistoryEmpty(t *testing.T) {
	got := AnalyzeSafetyHistory(nil)

	if got.Observations != 0 || got.Ongoing {
		t.Fatalf("unexpected empty safety history: %+v", got)
	}
}
