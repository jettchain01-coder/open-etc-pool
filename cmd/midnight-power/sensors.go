package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type BatterySnapshot struct {
	Status          string   `json:"status,omitempty"`
	Health          string   `json:"health,omitempty"`
	Technology      string   `json:"technology,omitempty"`
	CapacityPercent *int64   `json:"capacity_percent,omitempty"`
	VoltageNowRaw   *int64   `json:"voltage_now_raw,omitempty"`
	CurrentNowRaw   *int64   `json:"current_now_raw,omitempty"`
	CurrentAvgRaw   *int64   `json:"current_avg_raw,omitempty"`
	PowerNowRaw     *int64   `json:"power_now_raw,omitempty"`
	PowerAvgRaw     *int64   `json:"power_avg_raw,omitempty"`
	TemperatureRaw  *int64   `json:"temperature_raw,omitempty"`
	TemperatureC    *float64 `json:"temperature_c,omitempty"`
}

func ParseBatteryUEvent(r io.Reader) (BatterySnapshot, error) {
	var result BatterySnapshot
	values := make(map[string]string)
	scanner := bufio.NewScanner(r)

	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if ok {
			values[key] = value
		}
	}
	if err := scanner.Err(); err != nil {
		return result, err
	}

	result.Status = values["POWER_SUPPLY_STATUS"]
	result.Health = values["POWER_SUPPLY_HEALTH"]
	result.Technology = values["POWER_SUPPLY_TECHNOLOGY"]

	fields := []struct {
		key string
		dst **int64
	}{
		{"POWER_SUPPLY_CAPACITY", &result.CapacityPercent},
		{"POWER_SUPPLY_VOLTAGE_NOW", &result.VoltageNowRaw},
		{"POWER_SUPPLY_CURRENT_NOW", &result.CurrentNowRaw},
		{"POWER_SUPPLY_CURRENT_AVG", &result.CurrentAvgRaw},
		{"POWER_SUPPLY_POWER_NOW", &result.PowerNowRaw},
		{"POWER_SUPPLY_POWER_AVG", &result.PowerAvgRaw},
		{"POWER_SUPPLY_TEMP", &result.TemperatureRaw},
	}

	for _, field := range fields {
		value, exists := values[field.key]
		if !exists || value == "" {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return result, fmt.Errorf("%s: %w", field.key, err)
		}
		*field.dst = &n
	}

	if result.TemperatureRaw != nil {
		c := float64(*result.TemperatureRaw) / 10
		result.TemperatureC = &c
	}

	return result, nil
}

func ReadBattery(path string) (BatterySnapshot, error) {
	file, err := os.Open(path)
	if err != nil {
		return BatterySnapshot{}, fmt.Errorf("open battery telemetry: %w", err)
	}
	defer file.Close()
	return ParseBatteryUEvent(file)
}
