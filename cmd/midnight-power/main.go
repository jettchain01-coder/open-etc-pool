package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	once := flag.Bool("once", false, "take one reading")
	interval := flag.Duration("interval", 15*time.Second, "sampling interval")
	source := flag.String("uevent", "/sys/class/power_supply/battery/uevent", "battery source")
	journal := flag.String("log", filepath.Join(home, ".midnight-power", "events.jsonl"), "event journal")
	history := flag.Bool("history", false, "print read-only journal history and exit")
	flag.Parse()
	if *history {
		if err := printHistoryReport(*journal); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		return
	}

	if *interval < time.Second {
		fmt.Fprintln(os.Stderr, "interval must be at least one second")
		return
	}

	fmt.Println("MIDNIGHT POWER v0.5 — monitor-only")
	fmt.Println("Mining process control: DISABLED")

	tracker := &StateTracker{}

	if err := RestoreTracker(*journal, tracker); err != nil {
		fmt.Fprintf(os.Stderr,
			"State recovery warning: %v; using fresh baseline\n", err)
	} else {
		fmt.Println("Previous battery state recovery: checked")
	}

	if *once {
		if err := sample(*source, *journal, tracker); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		return
	}

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)

	for {
		if err := sample(*source, *journal, tracker); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}

		select {
		case <-signals:
			fmt.Println("MIDNIGHT POWER stopped.")
			return
		case <-ticker.C:
		}
	}
}

func sample(source, journal string, tracker *StateTracker) error {
	snapshot, err := ReadBattery(source)
	if err != nil {
		return err
	}

	event := NewPowerEvent(snapshot)
	assessment := ClassifyBattery(snapshot)
	event.Safety = &assessment
	event.Changes = tracker.Changes(snapshot)
	event.Changes = append(event.Changes, tracker.SafetyChanges(snapshot)...)

	encoded, err := json.Marshal(event)
	if err != nil {
		return err
	}

	if err := AppendEvent(journal, event); err != nil {
		return err
	}

	tracker.Commit(snapshot)

	fmt.Println(string(encoded))
	fmt.Printf("Safety classification: %s — %s\n", assessment.Status, assessment.Reason)
	return nil
}
