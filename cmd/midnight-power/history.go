package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"
)

type HistoryMetric struct {
	Available bool
	Samples   int
	Minimum   float64
	Maximum   float64
	Average   float64
	First     float64
	Last      float64
	Change    float64
	FirstAt   string
	LastAt    string
}

type HistorySummary struct {
	Events            int
	ValidTimestamps   int
	InvalidTimestamps int
	Capacity          HistoryMetric
	Temperature       HistoryMetric
}

type historyPoint struct {
	at    time.Time
	value float64
}

func AnalyzeHistory(events []PowerEvent) HistorySummary {
	summary := HistorySummary{Events: len(events)}

	var capacities []historyPoint
	var temperatures []historyPoint

	for _, event := range events {
		at, err := time.Parse(time.RFC3339Nano, event.Timestamp)
		if err != nil {
			summary.InvalidTimestamps++
			continue
		}

		summary.ValidTimestamps++

		if event.Battery.CapacityPercent != nil {
			value := float64(*event.Battery.CapacityPercent)
			if value >= 0 && value <= 100 {
				capacities = append(capacities, historyPoint{at, value})
			}
		}

		var temperature *float64

		if event.Battery.TemperatureRaw != nil {
			value := float64(*event.Battery.TemperatureRaw) / 10
			temperature = &value
		} else if event.Battery.TemperatureC != nil {
			temperature = event.Battery.TemperatureC
		}

		if temperature != nil && *temperature >= 0 && *temperature <= 100 {
			temperatures = append(temperatures, historyPoint{at, *temperature})
		}
	}

	summary.Capacity = summarizeHistoryMetric(capacities)
	summary.Temperature = summarizeHistoryMetric(temperatures)

	return summary
}

func summarizeHistoryMetric(points []historyPoint) HistoryMetric {
	if len(points) == 0 {
		return HistoryMetric{}
	}

	sort.Slice(points, func(i, j int) bool {
		return points[i].at.Before(points[j].at)
	})

	metric := HistoryMetric{
		Available: true,
		Samples:   len(points),
		Minimum:   points[0].value,
		Maximum:   points[0].value,
		First:     points[0].value,
		Last:      points[len(points)-1].value,
		FirstAt:   points[0].at.Format(time.RFC3339Nano),
		LastAt:    points[len(points)-1].at.Format(time.RFC3339Nano),
	}

	var total float64

	for _, point := range points {
		total += point.value

		if point.value < metric.Minimum {
			metric.Minimum = point.value
		}

		if point.value > metric.Maximum {
			metric.Maximum = point.value
		}
	}

	metric.Average = total / float64(len(points))
	metric.Change = metric.Last - metric.First

	return metric
}

func LoadHistoryEvents(path string) ([]PowerEvent, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("open history journal: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1024*1024)

	var events []PowerEvent
	line := 0

	for scanner.Scan() {
		line++
		data := scanner.Bytes()

		if len(data) == 0 {
			continue
		}

		var event PowerEvent
		if err := json.Unmarshal(data, &event); err != nil {
			return nil, fmt.Errorf("invalid journal JSON at line %d: %w", line, err)
		}

		events = append(events, event)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan history journal: %w", err)
	}

	return events, nil
}

type SafetyHistorySummary struct {
	Observations       int
	MissingAssessments int
	InvalidTimestamps  int
	Transitions        int
	Intervals          int
	Durations          map[string]time.Duration
	LatestStatus       string
	LatestAt           string
	Ongoing            bool
}

type safetyHistoryPoint struct {
	at     time.Time
	safety *SafetyAssessment
}

func AnalyzeSafetyHistory(events []PowerEvent) SafetyHistorySummary {
	summary := SafetyHistorySummary{
		Durations: make(map[string]time.Duration),
	}

	var points []safetyHistoryPoint
	invalidSafetyTimestamp := false

	for _, event := range events {
		at, err := time.Parse(time.RFC3339Nano, event.Timestamp)
		if err != nil {
			if event.Safety != nil {
				summary.InvalidTimestamps++
				invalidSafetyTimestamp = true
			}
			continue
		}

		if event.Safety == nil {
			summary.MissingAssessments++
		} else {
			summary.Observations++
		}

		points = append(points, safetyHistoryPoint{
			at:     at,
			safety: event.Safety,
		})
	}

	sort.Slice(points, func(i, j int) bool {
		return points[i].at.Before(points[j].at)
	})

	var previous *safetyHistoryPoint

	for i := range points {
		current := &points[i]

		if current.safety == nil {
			previous = nil
			continue
		}

		summary.LatestStatus = current.safety.Status
		summary.LatestAt = current.at.Format(time.RFC3339Nano)

		if previous != nil {
			if !invalidSafetyTimestamp &&
				previous.safety.Status != current.safety.Status {
				summary.Transitions++
			}

			elapsed := current.at.Sub(previous.at)
			if elapsed > 0 && !invalidSafetyTimestamp {
				summary.Durations[previous.safety.Status] += elapsed
				summary.Intervals++
			}
		}

		previous = current
	}

	summary.Ongoing = summary.Observations > 0
	return summary
}
