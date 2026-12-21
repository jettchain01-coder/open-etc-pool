package main

import (
	"sync"
	"testing"

	"github.com/etclabscore/go-etchash"
	"github.com/ethereum/go-ethereum/common"
)

func TestConcurrentEtchashComputeMatchesSerial(t *testing.T) {
	activation := uint64(11700000)
	verifier := etchash.New(&activation, nil)
	const height uint64 = 25926346

	header := common.HexToHash("0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	nonces := []uint64{
		0x0123456789abcdef,
		0x1123456789abcdef,
		0x2123456789abcdef,
		0x3123456789abcdef,
	}

	type result struct {
		index int
		mix   common.Hash
		hash  common.Hash
	}

	expected := make([]result, len(nonces))
	for i, nonce := range nonces {
		mix, hash := verifier.Compute(height, header, nonce)
		expected[i] = result{i, mix, hash}
	}

	results := make(chan result, len(nonces))
	var wg sync.WaitGroup

	for i, nonce := range nonces {
		wg.Add(1)
		go func(index int, n uint64) {
			defer wg.Done()
			mix, hash := verifier.Compute(height, header, n)
			results <- result{index, mix, hash}
		}(i, nonce)
	}

	wg.Wait()
	close(results)

	for got := range results {
		want := expected[got.index]
		if got.mix != want.mix || got.hash != want.hash {
			t.Errorf("nonce %d: concurrent result differs from serial result", nonces[got.index])
		}
	}
}
