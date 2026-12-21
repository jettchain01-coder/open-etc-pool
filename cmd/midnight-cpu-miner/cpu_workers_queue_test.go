package main

import "testing"

func TestCPUShareQueueDrainsAfterWorkersStop(t *testing.T) {
	queue := make(chan cpuFoundShare, 3)
	expected := []cpuFoundShare{
		{nonce: "0000000001", jobID: "job-a"},
		{nonce: "0000000002", jobID: "job-a"},
		{nonce: "0000000003", jobID: "job-a"},
	}
	for _, share := range expected {
		queue <- share
	}
	close(queue)

	var submitted []cpuFoundShare
	drainCPUShareQueue(queue, func(share cpuFoundShare) {
		submitted = append(submitted, share)
	})

	if len(submitted) != len(expected) {
		t.Fatalf("got %d shares; want %d", len(submitted), len(expected))
	}
	for i := range expected {
		if submitted[i] != expected[i] {
			t.Fatalf("share %d = %+v; want %+v", i, submitted[i], expected[i])
		}
	}
}
