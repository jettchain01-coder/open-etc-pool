package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

const cpuMiningWorkers = 2

type cpuFoundShare struct {
	nonce  string
	result string
	jobID  string
}

func drainCPUShareQueue(shares <-chan cpuFoundShare, submit func(cpuFoundShare)) {
	for share := range shares {
		submit(share)
	}
}

func mineWithWorkers(
	parent context.Context,
	verifier interface {
		Compute(uint64, common.Hash, uint64) (common.Hash, common.Hash)
	},
	job Job,
	extra string,
	client *Client,
	identity string,
) {
	ctx, thermalCancel := startCPUThermalGuard(parent)
	defer thermalCancel()

	if len(extra) != 6 {
		log.Printf("Invalid extranonce prefix length: %d", len(extra))
		return
	}

	prefixBytes, err := hex.DecodeString(extra)
	if err != nil || len(prefixBytes) != 3 {
		log.Printf("Invalid extranonce prefix: %q", extra)
		return
	}

	prefix := new(big.Int).SetBytes(prefixBytes).Uint64() << 40
	target := maxTarget(job.diff)
	allocator := newCPUNonceAllocator(randomNonce())

	log.Printf(
		"Mining job %s at height %d with %d CPU workers, difficulty %s",
		job.id, job.height, cpuMiningWorkers, job.diff.String(),
	)

	shares := make(chan cpuFoundShare, 32)
	submitDone := make(chan struct{})

	go func() {
		defer close(submitDone)
		drainCPUShareQueue(shares, func(share cpuFoundShare) {
			submitted, err := client.request(
				"mining.submit",
				[]string{identity, share.jobID, share.nonce},
			)
			if err != nil {
				log.Printf("Share submission failed: %v", err)
				return
			}

			var accepted bool
			if err := json.Unmarshal(submitted, &accepted); err != nil {
				log.Printf("Invalid share submission response: %s", string(submitted))
			} else if accepted {
				log.Printf("SHARE ACCEPTED by MIDNIGHT POOL: nonce=%s job=%s", share.nonce, share.jobID)
			} else {
				log.Printf("SHARE REJECTED by MIDNIGHT POOL: nonce=%s job=%s", share.nonce, share.jobID)
			}
		})
	}()

	var workers sync.WaitGroup
	for workerID := 0; workerID < cpuMiningWorkers; workerID++ {
		workers.Add(1)
		go func(id int) {
			defer workers.Done()

			var hashes uint64
			started := time.Now()

			for {
				select {
				case <-ctx.Done():
					return
				default:
				}

				if !waitForCPUThermal(ctx) {
					return
				}
				if int32(id) >= cpuMinerWorkerLimit.Load() {
					select {
					case <-ctx.Done():
						return
					case <-time.After(250 * time.Millisecond):
						continue
					}
				}

				suffix := allocator.nextNonce()
				fullNonce := prefix | suffix
				_, result := verifier.Compute(job.height, job.header, fullNonce)
				hashes++

				if result.Big().Cmp(target) <= 0 {
					minerNonce := fmt.Sprintf("%010x", suffix)
					log.Printf(
						"SHARE FOUND: worker=%d nonce=%s result=%s",
						id, minerNonce, result.Hex(),
					)

					shares <- cpuFoundShare{
						nonce:  minerNonce,
						result: result.Hex(),
						jobID:  job.id,
					}
				}

				if hashes%1000 == 0 {
					pause := time.Duration(cpuMinerThermalPause.Load())
					if pause > 0 {
						select {
						case <-ctx.Done():
							return
						case <-time.After(pause):
						}
					}

					elapsed := time.Since(started).Seconds()
					if elapsed > 0 {
						log.Printf(
							"CPU worker %d search rate: %.2f H/s",
							id, float64(hashes)/elapsed,
						)
					}
				}
			}
		}(workerID)
	}

	workers.Wait()
	close(shares)
	<-submitDone
}
