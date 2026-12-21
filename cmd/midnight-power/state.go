package main

import "fmt"

type StateTracker struct {
	previous       *BatterySnapshot
	previousSafety *SafetyAssessment
}

func (t *StateTracker) Changes(current BatterySnapshot) []string {
	if t.previous == nil {
		return nil
	}

	previous := t.previous
	changes := make([]string, 0, 3)

	if previous.Status != "" && current.Status != "" &&
		previous.Status != current.Status {
		changes = append(changes,
			fmt.Sprintf("status: %s -> %s", previous.Status, current.Status))
	}

	if previous.Health != "" && current.Health != "" &&
		previous.Health != current.Health {
		changes = append(changes,
			fmt.Sprintf("health: %s -> %s", previous.Health, current.Health))
	}

	oldTemp, oldOK := temperatureBucket(previous)
	newTemp, newOK := temperatureBucket(&current)

	if oldOK && newOK && oldTemp != newTemp {
		changes = append(changes,
			fmt.Sprintf("temperature: %dC -> %dC", oldTemp, newTemp))
	}

	return changes
}

func (t *StateTracker) SafetyChanges(current BatterySnapshot) []string {
	if t.previousSafety == nil {
		return nil
	}

	next := ClassifyBattery(current)

	if t.previousSafety.Status == next.Status {
		return nil
	}

	return []string{
		fmt.Sprintf("safety: %s -> %s",
			t.previousSafety.Status, next.Status),
	}
}

func (t *StateTracker) Commit(current BatterySnapshot) {
	snapshot := current
	assessment := ClassifyBattery(current)

	t.previous = &snapshot
	t.previousSafety = &assessment
}

func temperatureBucket(snapshot *BatterySnapshot) (int64, bool) {
	if snapshot.TemperatureRaw != nil {
		return *snapshot.TemperatureRaw / 10, true
	}

	if snapshot.TemperatureC != nil {
		return int64(*snapshot.TemperatureC), true
	}

	return 0, false
}
