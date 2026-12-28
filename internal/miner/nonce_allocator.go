package miner

import "sync/atomic"

const cpuNonceMask uint64 = (1 << 40) - 1

type cpuNonceAllocator struct {
	next uint64
}

func newCPUNonceAllocator(seed uint64) *cpuNonceAllocator {
	return &cpuNonceAllocator{next: seed & cpuNonceMask}
}

func (a *cpuNonceAllocator) nextNonce() uint64 {
	return (atomic.AddUint64(&a.next, 1) - 1) & cpuNonceMask
}
