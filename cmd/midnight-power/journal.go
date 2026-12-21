package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type PowerEvent struct {
	Timestamp string            `json:"timestamp"`
	Device    string            `json:"device"`
	Mode      string            `json:"mode"`
	Battery   BatterySnapshot   `json:"battery"`
	Changes   []string          `json:"changes,omitempty"`
	Safety    *SafetyAssessment `json:"safety,omitempty"`
}

func NewPowerEvent(snapshot BatterySnapshot) PowerEvent {
	return PowerEvent{
		Timestamp: time.Now().Format(time.RFC3339Nano),
		Device:    "samsung-s10",
		Mode:      "monitor-only",
		Battery:   snapshot,
	}
}

func AppendEvent(path string, event PowerEvent) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create journal directory: %w", err)
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("open journal: %w", err)
	}
	defer file.Close()

	if err := json.NewEncoder(file).Encode(event); err != nil {
		return fmt.Errorf("encode journal event: %w", err)
	}

	return file.Sync()
}

func LoadLastSnapshot(path string) (BatterySnapshot, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return BatterySnapshot{}, false, nil
		}
		return BatterySnapshot{}, false, fmt.Errorf("open recovery journal: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1024*1024)

	var last BatterySnapshot
	found := false
	records := 0
	malformed := 0

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		records++

		var event PowerEvent
		if err := json.Unmarshal(line, &event); err != nil {
			malformed++
			continue
		}

		if !hasBatteryData(event.Battery) {
			malformed++
			continue
		}

		last = event.Battery
		found = true
	}

	if err := scanner.Err(); err != nil {
		return last, found, fmt.Errorf("scan recovery journal: %w", err)
	}

	if !found && malformed > 0 {
		return BatterySnapshot{}, false,
			fmt.Errorf("journal has %d records but no valid battery snapshot", records)
	}

	return last, found, nil
}

func hasBatteryData(snapshot BatterySnapshot) bool {
	return snapshot.Status != "" ||
		snapshot.Health != "" ||
		snapshot.Technology != "" ||
		snapshot.CapacityPercent != nil ||
		snapshot.VoltageNowRaw != nil ||
		snapshot.CurrentNowRaw != nil ||
		snapshot.CurrentAvgRaw != nil ||
		snapshot.PowerNowRaw != nil ||
		snapshot.PowerAvgRaw != nil ||
		snapshot.TemperatureRaw != nil ||
		snapshot.TemperatureC != nil
}

func RestoreTracker(path string, tracker *StateTracker) error {
	snapshot, found, err := LoadLastSnapshot(path)

	if found {
		tracker.Commit(snapshot)
	}

	return err
}
