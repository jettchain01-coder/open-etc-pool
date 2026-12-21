package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadHistoryEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")

	content := "{\"timestamp\":\"2026-12-21T01:00:00Z\",\"battery\":{\"capacity_percent\":70}}\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	events, err := LoadHistoryEvents(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(events) != 1 || events[0].Battery.CapacityPercent == nil ||
		*events[0].Battery.CapacityPercent != 70 {
		t.Fatalf("unexpected loaded events: %+v", events)
	}
}

func TestLoadHistoryEventsMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.jsonl")

	events, err := LoadHistoryEvents(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(events) != 0 {
		t.Fatalf("expected empty history, got %d events", len(events))
	}
}

func TestLoadHistoryEventsRejectsMalformedJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")

	if err := os.WriteFile(path, []byte("{broken}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	_, err := LoadHistoryEvents(path)
	if err == nil {
		t.Fatal("expected malformed JSON error")
	}
}
