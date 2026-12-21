package main

import (
	"fmt"
	"strings"
)

type SafetyAssessment struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

const (
	SafetyNormal            = "NORMAL"
	SafetyLowBattery        = "LOW_BATTERY"
	SafetyThermalWarning    = "THERMAL_WARNING"
	SafetySensorUnavailable = "SENSOR_UNAVAILABLE"
	SafetyRecoveryRequired  = "RECOVERY_REQUIRED"
)

const (
	lowBatteryThreshold = int64(20)
	thermalThresholdC   = 40.0
)

func ClassifyBattery(snapshot BatterySnapshot) SafetyAssessment {
	health := strings.TrimSpace(snapshot.Health)

	if health != "" && !strings.EqualFold(health, "Good") {
		return SafetyAssessment{
			Status: SafetyRecoveryRequired,
			Reason: fmt.Sprintf("battery health reports %q", health),
		}
	}

	if health == "" || snapshot.CapacityPercent == nil {
		return SafetyAssessment{
			Status: SafetySensorUnavailable,
			Reason: "battery health or capacity reading is missing",
		}
	}

	capacity := *snapshot.CapacityPercent
	if capacity < 0 || capacity > 100 {
		return SafetyAssessment{
			Status: SafetySensorUnavailable,
			Reason: "battery capacity is outside the valid 0-100 range",
		}
	}

	var temperature float64

	if snapshot.TemperatureRaw != nil {
		temperature = float64(*snapshot.TemperatureRaw) / 10
	} else if snapshot.TemperatureC != nil {
		temperature = *snapshot.TemperatureC
	} else {
		return SafetyAssessment{
			Status: SafetySensorUnavailable,
			Reason: "battery temperature reading is missing",
		}
	}

	if temperature < 0 || temperature > 100 {
		return SafetyAssessment{
			Status: SafetySensorUnavailable,
			Reason: "battery temperature reading is invalid",
		}
	}

	if temperature >= thermalThresholdC {
		return SafetyAssessment{
			Status: SafetyThermalWarning,
			Reason: fmt.Sprintf("battery temperature is %.1f C", temperature),
		}
	}

	if capacity < lowBatteryThreshold {
		return SafetyAssessment{
			Status: SafetyLowBattery,
			Reason: fmt.Sprintf("battery capacity is %d%%", capacity),
		}
	}

	return SafetyAssessment{
		Status: SafetyNormal,
		Reason: "battery readings are within configured monitoring thresholds",
	}
}
