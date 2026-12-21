package main

import "testing"

func int64Pointer(v int64) *int64 {
	return &v
}

func TestStateTrackerDetectsChanges(t *testing.T) {
	tracker := &StateTracker{}

	initial := BatterySnapshot{
		Status:         "Discharging",
		Health:         "Good",
		TemperatureRaw: int64Pointer(325),
	}

	if changes := tracker.Changes(initial); len(changes) != 0 {
		t.Fatalf("first sample should establish baseline: %v", changes)
	}

	tracker.Commit(initial)

	current := BatterySnapshot{
		Status:         "Charging",
		Health:         "Overheat",
		TemperatureRaw: int64Pointer(336),
	}

	changes := tracker.Changes(current)

	if len(changes) != 3 {
		t.Fatalf("expected 3 changes, got %d: %v", len(changes), changes)
	}

	tracker.Commit(current)

	if changes := tracker.Changes(current); len(changes) != 0 {
		t.Fatalf("unchanged sample produced duplicate events: %v", changes)
	}
}

func TestStateTrackerIgnoresSubDegreeTemperatureChanges(t *testing.T) {
	tracker := &StateTracker{}

	initial := BatterySnapshot{
		Status:         "Discharging",
		Health:         "Good",
		TemperatureRaw: int64Pointer(325),
	}

	tracker.Commit(initial)

	current := BatterySnapshot{
		Status:         "Discharging",
		Health:         "Good",
		TemperatureRaw: int64Pointer(329),
	}

	if changes := tracker.Changes(current); len(changes) != 0 {
		t.Fatalf("sub-degree change should be ignored: %v", changes)
	}
}
