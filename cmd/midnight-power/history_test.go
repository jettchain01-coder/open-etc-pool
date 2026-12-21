package main

import "testing"

func TestAnalyzeHistoryStatistics(t *testing.T) {
	events := []PowerEvent{
		{
			Timestamp: "2026-12-21T02:00:00Z",
			Battery: BatterySnapshot{
				CapacityPercent: int64Pointer(60),
				TemperatureRaw:  int64Pointer(340),
			},
		},
		{
			Timestamp: "2026-12-21T01:00:00Z",
			Battery: BatterySnapshot{
				CapacityPercent: int64Pointer(80),
				TemperatureRaw:  int64Pointer(320),
			},
		},
	}

	got := AnalyzeHistory(events)

	if got.Events != 2 || got.ValidTimestamps != 2 || got.InvalidTimestamps != 0 {
		t.Fatalf("unexpected event counts: %+v", got)
	}

	if !got.Capacity.Available || got.Capacity.Samples != 2 {
		t.Fatalf("capacity metric unavailable: %+v", got.Capacity)
	}

	if got.Capacity.Minimum != 60 || got.Capacity.Maximum != 80 ||
		got.Capacity.Average != 70 || got.Capacity.Change != -20 {
		t.Fatalf("incorrect capacity statistics: %+v", got.Capacity)
	}

	if got.Capacity.First != 80 || got.Capacity.Last != 60 {
		t.Fatalf("capacity points not ordered by timestamp: %+v", got.Capacity)
	}

	if got.Temperature.Minimum != 32 || got.Temperature.Maximum != 34 ||
		got.Temperature.Average != 33 || got.Temperature.Change != 2 {
		t.Fatalf("incorrect temperature statistics: %+v", got.Temperature)
	}
}

func TestAnalyzeHistoryExcludesMissingAndInvalidReadings(t *testing.T) {
	events := []PowerEvent{
		{
			Timestamp: "2026-12-21T01:00:00Z",
			Battery: BatterySnapshot{
				CapacityPercent: int64Pointer(50),
				TemperatureC:    floatPointer(35),
			},
		},
		{
			Timestamp: "2026-12-21T02:00:00Z",
			Battery: BatterySnapshot{
				CapacityPercent: int64Pointer(120),
				TemperatureC:    floatPointer(110),
			},
		},
		{
			Timestamp: "2026-12-21T03:00:00Z",
			Battery:   BatterySnapshot{},
		},
	}

	got := AnalyzeHistory(events)

	if got.ValidTimestamps != 3 || got.InvalidTimestamps != 0 {
		t.Fatalf("unexpected timestamp counts: %+v", got)
	}

	if got.Capacity.Samples != 1 || got.Capacity.Average != 50 {
		t.Fatalf("missing or invalid capacity handling failed: %+v", got.Capacity)
	}

	if got.Temperature.Samples != 1 || got.Temperature.Average != 35 {
		t.Fatalf("missing or invalid temperature handling failed: %+v", got.Temperature)
	}
}

func TestAnalyzeHistorySkipsInvalidTimestamps(t *testing.T) {
	events := []PowerEvent{
		{
			Timestamp: "not-a-timestamp",
			Battery: BatterySnapshot{
				CapacityPercent: int64Pointer(90),
				TemperatureRaw:  int64Pointer(350),
			},
		},
		{
			Timestamp: "2026-12-21T01:00:00Z",
			Battery: BatterySnapshot{
				CapacityPercent: int64Pointer(70),
				TemperatureRaw:  int64Pointer(330),
			},
		},
	}

	got := AnalyzeHistory(events)

	if got.Events != 2 || got.ValidTimestamps != 1 || got.InvalidTimestamps != 1 {
		t.Fatalf("incorrect timestamp accounting: %+v", got)
	}

	if got.Capacity.Samples != 1 || got.Capacity.Average != 70 {
		t.Fatalf("invalid timestamp affected capacity: %+v", got.Capacity)
	}

	if got.Temperature.Samples != 1 || got.Temperature.Average != 33 {
		t.Fatalf("invalid timestamp affected temperature: %+v", got.Temperature)
	}
}

func TestAnalyzeHistoryEmpty(t *testing.T) {
	got := AnalyzeHistory(nil)

	if got.Events != 0 || got.ValidTimestamps != 0 || got.InvalidTimestamps != 0 {
		t.Fatalf("unexpected empty history counts: %+v", got)
	}

	if got.Capacity.Available || got.Temperature.Available {
		t.Fatalf("empty history should not produce available metrics: %+v", got)
	}
}
