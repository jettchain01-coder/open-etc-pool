package main

import (
	"sync"
	"testing"
)

func TestCPUNonceAllocatorConcurrentUniqueness(t *testing.T) {
	const workers = 8
	const perWorker = 2000

	allocator := newCPUNonceAllocator(12345)
	seen := make(map[uint64]bool, workers*perWorker)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				nonce := allocator.nextNonce()
				mu.Lock()
				if seen[nonce] {
					t.Errorf("duplicate nonce allocated: %010x", nonce)
				}
				seen[nonce] = true
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	if len(seen) != workers*perWorker {
		t.Fatalf("got %d unique nonces, want %d", len(seen), workers*perWorker)
	}
}

func TestCPUNonceAllocatorWrapsWithoutImmediateCollision(t *testing.T) {
	allocator := newCPUNonceAllocator(cpuNonceMask - 2)
	want := []uint64{cpuNonceMask - 2, cpuNonceMask - 1, cpuNonceMask, 0, 1}
	for i, expected := range want {
		if got := allocator.nextNonce(); got != expected {
			t.Fatalf("nonce %d: got %010x, want %010x", i, got, expected)
		}
	}
}
