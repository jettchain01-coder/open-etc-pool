package main

import (
	"testing"
	"time"
)

func TestThermalSupervisorStopsOnHardLimit(t *testing.T) {
	s := newCPUThermalSupervisor()
	now := time.Now()

	if event := s.observe(72, 50, 35, true, now); event != "hot" {
		t.Fatalf("expected hot event, got %q", event)
	}

	if !s.isBlocked() {
		t.Fatal("mining gate should be blocked")
	}
}

func TestThermalSupervisorFailsClosedOnInvalidSensors(t *testing.T) {
	s := newCPUThermalSupervisor()

	if event := s.observe(0, 0, 0, false, time.Now()); event != "invalid" {
		t.Fatalf("expected invalid event, got %q", event)
	}

	if !s.isBlocked() {
		t.Fatal("invalid sensors must block mining")
	}
}

func TestThermalSupervisorRequiresSustainedCooling(t *testing.T) {
	s := newCPUThermalSupervisor()
	start := time.Now()

	s.observe(73, 55, 40, true, start)

	if !s.isBlocked() {
		t.Fatal("expected thermal stop")
	}

	s.observe(60, 50, 34, true, start.Add(2*time.Second))

	if !s.isBlocked() {
		t.Fatal("must remain blocked during recovery interval")
	}

	// A temperature rise resets the cooling interval.
	s.observe(66, 50, 34, true, start.Add(30*time.Second))
	s.observe(60, 50, 34, true, start.Add(31*time.Second))
	s.observe(60, 50, 34, true, start.Add(90*time.Second))

	if !s.isBlocked() {
		t.Fatal("must remain blocked until 60 continuous safe seconds")
	}

	if event := s.observe(60, 50, 34, true, start.Add(92*time.Second)); event != "recovered" {
		t.Fatalf("expected recovery event, got %q", event)
	}

	if s.isBlocked() {
		t.Fatal("mining gate should reopen after sustained cooling")
	}
}
