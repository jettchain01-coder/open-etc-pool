package main

import (
	"path/filepath"
	"testing"
)

func TestSafetyTransitionTracking(_ *testing.T) {
	tracker := &StateTracker{}
	normal := BatterySnapshot{Health: "Good", CapacityPercent: intPointer(70), TemperatureRaw: intPointer(325)}
	low := BatterySnapshot{Health: "Good", CapacityPercent: intPointer(15), TemperatureRaw: intPointer(325)}

	tracker.Commit(normal)

	if got := tracker.SafetyChanges(normal); len(got) != 0 {
		panic("unexpected initial safety change")
	}

	got := tracker.SafetyChanges(low)
	if len(got) != 1 || got[0] != "safety: NORMAL -> LOW_BATTERY" {
		panic("incorrect NORMAL to LOW_BATTERY transition")
	}

	tracker.Commit(low)

	if got := tracker.SafetyChanges(low); len(got) != 0 {
		panic("duplicate safety transition")
	}
}

func TestSafetyRecoveryFromJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	low := BatterySnapshot{Health: "Good", CapacityPercent: intPointer(15), TemperatureRaw: intPointer(325)}

	if err := AppendEvent(path, NewPowerEvent(low)); err != nil {
		panic(err)
	}

	tracker := &StateTracker{}
	if err := RestoreTracker(path, tracker); err != nil {
		panic(err)
	}

	normal := BatterySnapshot{Health: "Good", CapacityPercent: intPointer(70), TemperatureRaw: intPointer(325)}
	got := tracker.SafetyChanges(normal)

	if len(got) != 1 || got[0] != "safety: LOW_BATTERY -> NORMAL" {
		panic("incorrect recovered LOW_BATTERY to NORMAL transition")
	}
}
