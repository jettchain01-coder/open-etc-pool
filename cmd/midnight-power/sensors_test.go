package main

import (
	"strings"
	"testing"
)

func TestParseBatteryUEvent(t *testing.T) {
	input := strings.Join([]string{
		"POWER_SUPPLY_STATUS=Discharging",
		"POWER_SUPPLY_HEALTH=Good",
		"POWER_SUPPLY_VOLTAGE_NOW=3905000",
		"POWER_SUPPLY_CURRENT_NOW=-443",
		"POWER_SUPPLY_POWER_NOW=303",
		"POWER_SUPPLY_CAPACITY=75",
		"POWER_SUPPLY_TEMP=364",
	}, string(rune(10)))

	got, err := ParseBatteryUEvent(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "Discharging" {
		t.Fatalf("unexpected status: %s", got.Status)
	}
	if got.CapacityPercent == nil || *got.CapacityPercent != 75 {
		t.Fatal("capacity parsing failed")
	}
	if got.VoltageNowRaw == nil || *got.VoltageNowRaw != 3905000 {
		t.Fatal("voltage parsing failed")
	}
	if got.CurrentNowRaw == nil || *got.CurrentNowRaw != -443 {
		t.Fatal("current parsing failed")
	}
	if got.TemperatureC == nil || *got.TemperatureC != 36.4 {
		t.Fatal("temperature conversion failed")
	}
}

func TestParseRejectsInvalidNumber(t *testing.T) {
	input := strings.NewReader("POWER_SUPPLY_CURRENT_NOW=unknown")
	_, err := ParseBatteryUEvent(input)
	if err == nil {
		t.Fatal("expected invalid number error")
	}
}

func TestParseAllowsMissingFields(t *testing.T) {
	input := strings.NewReader("POWER_SUPPLY_STATUS=Charging")
	got, err := ParseBatteryUEvent(input)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "Charging" {
		t.Fatal("status parsing failed")
	}
	if got.CurrentNowRaw != nil {
		t.Fatal("missing current should remain nil")
	}
}
