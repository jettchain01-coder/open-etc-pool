package miner

import "testing"

func TestMinerTelemetryRecordsHashrateAndShares(t *testing.T) {
	before := MinerTelemetrySnapshot()
	updateMinerState("connecting")
	updateMinerJob(25976118)
	updateMinerHashrate(125.5, 100)
	recordMinerShare(true)
	recordMinerShare(false)

	got := MinerTelemetrySnapshot()
	if got.State != "connecting" || got.JobHeight != 25976118 ||
		got.Hashrate != 125.5 ||
		got.TotalHashes != before.TotalHashes+100 ||
		got.AcceptedShares != before.AcceptedShares+1 ||
		got.RejectedShares != before.RejectedShares+1 ||
		got.LastUpdatedUnix == 0 {
		t.Fatalf("unexpected telemetry snapshot: %+v", got)
	}
}

func TestMinerTelemetryStoppedClearsHashrate(t *testing.T) {
	updateMinerHashrate(50, 10)
	updateMinerState("stopped")
	got := MinerTelemetrySnapshot()
	if got.State != "stopped" || got.Hashrate != 0 {
		t.Fatalf("unexpected stopped telemetry: %+v", got)
	}
}
