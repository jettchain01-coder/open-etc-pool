package main

import (
	"fmt"
)

func printHistoryReport(path string) error {
	events, err := LoadHistoryEvents(path)
	if err != nil {
		return err
	}

	summary := AnalyzeHistory(events)

	fmt.Println("MIDNIGHT POWER v0.6 — read-only history")
	fmt.Printf("Events: %d\n", summary.Events)
	fmt.Printf("Valid timestamps: %d\n", summary.ValidTimestamps)
	fmt.Printf("Invalid timestamps: %d\n", summary.InvalidTimestamps)

	printHistoryMetric("Capacity", summary.Capacity, "%")
	printHistoryMetric("Temperature", summary.Temperature, " C")

	safety := AnalyzeSafetyHistory(events)
	fmt.Println()
	fmt.Println("Safety history:")
	fmt.Printf("  Observations: %d\n", safety.Observations)
	fmt.Printf("  Missing assessments: %d\n", safety.MissingAssessments)
	fmt.Printf("  Invalid safety timestamps: %d\n", safety.InvalidTimestamps)
	fmt.Printf("  State transitions: %d\n", safety.Transitions)
	fmt.Printf("  Confirmed intervals: %d\n", safety.Intervals)

	if safety.Ongoing {
		fmt.Printf("  Latest state: %s (observed at %s; ongoing duration unknown)\n",
			safety.LatestStatus, safety.LatestAt)
	} else {
		fmt.Println("  Latest state: unavailable")
	}

	if len(safety.Durations) == 0 {
		fmt.Println("  Observed durations: unavailable")
	} else {
		fmt.Println("  Observed durations:")
		for status, duration := range safety.Durations {
			fmt.Printf("    %s: %s\n", status, duration)
		}
	}

	return nil
}

func printHistoryMetric(name string, metric HistoryMetric, unit string) {
	if !metric.Available {
		fmt.Printf("%s: unavailable (no valid readings)\n", name)
		return
	}

	fmt.Printf(
		"%s: samples=%d min=%.1f%s max=%.1f%s average=%.1f%s change=%.1f%s\n",
		name,
		metric.Samples,
		metric.Minimum, unit,
		metric.Maximum, unit,
		metric.Average, unit,
		metric.Change, unit,
	)
	fmt.Printf("  First: %s (%.1f%s)\n", metric.FirstAt, metric.First, unit)
	fmt.Printf("  Last:  %s (%.1f%s)\n", metric.LastAt, metric.Last, unit)
}
