package main

import "testing"

func intPointer(v int64) *int64 {
	return &v
}

func floatPointer(v float64) *float64 {
	return &v
}

func validBattery() BatterySnapshot {
	return BatterySnapshot{
		Health:          "Good",
		CapacityPercent: intPointer(70),
		TemperatureRaw:  intPointer(325),
	}
}

func TestClassifyBattery(t *testing.T) {
	tests := []struct {
		name string
		edit func(*BatterySnapshot)
		want string
	}{
		{
			name: "normal",
			edit: func(s *BatterySnapshot) {},
			want: SafetyNormal,
		},
		{
			name: "low battery",
			edit: func(s *BatterySnapshot) {
				s.CapacityPercent = intPointer(19)
			},
			want: SafetyLowBattery,
		},
		{
			name: "thermal warning",
			edit: func(s *BatterySnapshot) {
				s.TemperatureRaw = intPointer(400)
			},
			want: SafetyThermalWarning,
		},
		{
			name: "missing health",
			edit: func(s *BatterySnapshot) {
				s.Health = ""
			},
			want: SafetySensorUnavailable,
		},
		{
			name: "missing capacity",
			edit: func(s *BatterySnapshot) {
				s.CapacityPercent = nil
			},
			want: SafetySensorUnavailable,
		},
		{
			name: "missing temperature",
			edit: func(s *BatterySnapshot) {
				s.TemperatureRaw = nil
			},
			want: SafetySensorUnavailable,
		},
		{
			name: "invalid capacity",
			edit: func(s *BatterySnapshot) {
				s.CapacityPercent = intPointer(110)
			},
			want: SafetySensorUnavailable,
		},
		{
			name: "invalid temperature",
			edit: func(s *BatterySnapshot) {
				s.TemperatureRaw = intPointer(1200)
			},
			want: SafetySensorUnavailable,
		},
		{
			name: "battery health warning",
			edit: func(s *BatterySnapshot) {
				s.Health = "Overheat"
			},
			want: SafetyRecoveryRequired,
		},
		{
			name: "temperature fallback",
			edit: func(s *BatterySnapshot) {
				s.TemperatureRaw = nil
				s.TemperatureC = floatPointer(32.5)
			},
			want: SafetyNormal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snapshot := validBattery()
			tt.edit(&snapshot)

			got := ClassifyBattery(snapshot)
			if got.Status != tt.want {
				t.Fatalf("got %q, want %q; reason: %s",
					got.Status, tt.want, got.Reason)
			}

			if got.Reason == "" {
				t.Fatal("classification reason must not be empty")
			}
		})
	}
}
