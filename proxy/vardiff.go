package proxy

import (
	"math/big"
	"sync"
	"time"
)

type VarDiffController struct {
	mu             sync.Mutex
	difficulty     int64
	minDifficulty  int64
	maxDifficulty  int64
	targetInterval time.Duration
	window         int
	lastShare      time.Time
	intervals      []time.Duration
}

func NewVarDiffController(initial, minimum, maximum int64, target time.Duration, window int) *VarDiffController {
	if minimum < 1 {
		minimum = 1
	}
	if maximum < minimum {
		maximum = minimum
	}
	if initial < minimum {
		initial = minimum
	}
	if initial > maximum {
		initial = maximum
	}
	if target <= 0 {
		target = 30 * time.Second
	}
	if window < 2 {
		window = 6
	}
	if window > 128 {
		window = 128
	}
	return &VarDiffController{
		difficulty:     initial,
		minDifficulty:  minimum,
		maxDifficulty:  maximum,
		targetInterval: target,
		window:         window,
	}
}

func (v *VarDiffController) Difficulty() int64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.difficulty
}

func (v *VarDiffController) RecordAcceptedShare(now time.Time) int64 {
	v.mu.Lock()
	defer v.mu.Unlock()

	if !v.lastShare.IsZero() {
		interval := now.Sub(v.lastShare)
		if interval > 0 {
			v.intervals = append(v.intervals, interval)
		}
	}
	v.lastShare = now

	if len(v.intervals) < v.window {
		return v.difficulty
	}

	average := v.intervals[0]
	for i, interval := range v.intervals[1:] {
		average += (interval - average) / time.Duration(i+2)
	}
	if average <= 0 {
		return v.difficulty
	}

	numerator := int64(v.targetInterval)
	denominator := int64(average)
	if numerator > denominator && numerator-denominator > denominator {
		numerator = denominator * 2
	}
	if denominator > numerator && denominator-numerator > numerator {
		denominator = numerator * 2
	}

	nextBig := new(big.Int).Mul(big.NewInt(v.difficulty), big.NewInt(numerator))
	nextBig.Quo(nextBig, big.NewInt(denominator))
	next := v.maxDifficulty
	if nextBig.IsInt64() {
		next = nextBig.Int64()
	}
	if next < v.minDifficulty {
		next = v.minDifficulty
	}
	if next > v.maxDifficulty {
		next = v.maxDifficulty
	}

	v.difficulty = next
	v.intervals = nil
	return next
}
