package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/etclabscore/open-etc-pool/util"
	"github.com/redis/go-redis/v9"
)

type PublicWorker struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	HR       int64  `json:"hr"`
	HR2      int64  `json:"hr2"`
	LastBeat int64  `json:"lastBeat"`
	Offline  bool   `json:"offline"`
}

type PublicWorkersStats struct {
	Now             int64          `json:"now"`
	Workers         []PublicWorker `json:"workers"`
	WorkersTotal    int            `json:"workersTotal"`
	WorkersOnline   int            `json:"workersOnline"`
	WorkersOffline  int            `json:"workersOffline"`
	Hashrate        int64          `json:"hashrate"`
	CurrentHashrate int64          `json:"currentHashrate"`
}

const (
	publicWorkerMaxIndexes = 10000
	publicWorkerMaxRecords = 250000
	publicWorkerMaxWorkers = 25000
)

type publicWorkerAccumulator struct {
	shortDiff int64
	longDiff  int64
	firstSeen int64
	lastBeat  int64
}

// CollectPublicWorkersStats reads the long-lived per-account worker indexes.
// Wallets and raw worker names are never included in the returned records.
func (r *RedisClient) CollectPublicWorkersStats(smallWindow, largeWindow time.Duration, secret []byte) (*PublicWorkersStats, error) {
	if len(secret) != 32 {
		return nil, fmt.Errorf("public worker HMAC secret must be 32 bytes")
	}
	now := util.MakeTimestamp() / 1000
	smallSeconds := int64(smallWindow.Seconds())
	largeSeconds := int64(largeWindow.Seconds())
	if smallSeconds <= 0 || largeSeconds <= 0 {
		return nil, fmt.Errorf("invalid worker hashrate windows")
	}

	prefix := r.formatKey("hashrate") + ":"
	cursor := uint64(0)
	keysSeen := 0
	recordsSeen := int64(0)
	aggregates := make(map[string]*publicWorkerAccumulator)

	for {
		keys, next, err := r.client.Scan(ctx, cursor, prefix+"*", 256).Result()
		if err != nil {
			return nil, fmt.Errorf("scan worker indexes: %w", err)
		}
		keysSeen += len(keys)
		if keysSeen > publicWorkerMaxIndexes {
			return nil, fmt.Errorf("public worker index limit exceeded")
		}

		for start := 0; start < len(keys); start += 1 {
			end := start + 1
			if end > len(keys) {
				end = len(keys)
			}
			batch := keys[start:end]
			pipe := r.client.Pipeline()
			cmds := make([]*redis.ZSliceCmd, len(batch))
			for i, key := range batch {
				remaining := int64(publicWorkerMaxRecords) - recordsSeen
				cmds[i] = pipe.ZRangeByScoreWithScores(ctx, key, &redis.ZRangeBy{
					Min:    strconv.FormatInt(now-largeSeconds, 10),
					Max:    "+inf",
					Offset: 0,
					Count:  remaining + 1,
				})
			}
			_, execErr := pipe.Exec(ctx)
			if execErr != nil && execErr != redis.Nil {
				return nil, fmt.Errorf("read worker indexes: %w", execErr)
			}

			for i, key := range batch {
				if err := cmds[i].Err(); err != nil && err != redis.Nil {
					return nil, fmt.Errorf("read worker index: %w", err)
				}
				items := cmds[i].Val()
				remaining := int64(publicWorkerMaxRecords) - recordsSeen
				if int64(len(items)) > remaining {
					return nil, fmt.Errorf("public worker record limit exceeded")
				}
				recordsSeen += int64(len(items))
				login := strings.TrimPrefix(key, prefix)
				if login == "" || login == key || strings.Contains(login, ":") {
					continue
				}
				for _, item := range items {
					member, ok := item.Member.(string)
					if !ok {
						continue
					}
					parts := strings.SplitN(member, ":", 3)
					if len(parts) < 2 || parts[1] == "" {
						continue
					}
					diff, err := strconv.ParseInt(parts[0], 10, 64)
					if err != nil || diff < 0 {
						continue
					}
					score := int64(item.Score)
					if score <= 0 || score < now-largeSeconds {
						continue
					}

					identity := login + "\x00" + parts[1]
					entry := aggregates[identity]
					if entry == nil {
						if len(aggregates) >= publicWorkerMaxWorkers {
							return nil, fmt.Errorf("public worker limit exceeded: maximum %d", publicWorkerMaxWorkers)
						}
						entry = &publicWorkerAccumulator{firstSeen: score}
						aggregates[identity] = entry
					}
					entry.longDiff += diff
					if score >= now-smallSeconds {
						entry.shortDiff += diff
					}
					if score > entry.lastBeat {
						entry.lastBeat = score
					}
					if score < entry.firstSeen {
						entry.firstSeen = score
					}
				}
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}

	result := &PublicWorkersStats{
		Now:     now,
		Workers: make([]PublicWorker, 0, len(aggregates)),
	}
	for identity, entry := range aggregates {
		longBoundary := now - entry.firstSeen
		if longBoundary < 600 {
			longBoundary = 600
		}
		if longBoundary > largeSeconds {
			longBoundary = largeSeconds
		}

		shortStart := entry.firstSeen
		if shortStart < now-smallSeconds {
			shortStart = now - smallSeconds
		}
		shortBoundary := now - shortStart
		if shortBoundary < 600 {
			shortBoundary = 600
		}
		if shortBoundary > smallSeconds {
			shortBoundary = smallSeconds
		}

		longHR := util.DifficultyToHashrate(entry.longDiff, longBoundary)
		shortHR := util.DifficultyToHashrate(entry.shortDiff, shortBoundary)
		offline := entry.lastBeat < now-smallSeconds/2

		fingerprint, err := publicWorkerFingerprint(identity, secret)
		if err != nil {
			return nil, err
		}
		result.Workers = append(result.Workers, PublicWorker{
			ID: fingerprint, Label: "Worker-" + fingerprint[:6],
			HR: shortHR, HR2: longHR, LastBeat: entry.lastBeat, Offline: offline,
		})
		result.Hashrate += longHR
		result.CurrentHashrate += shortHR
		if offline {
			result.WorkersOffline++
		} else {
			result.WorkersOnline++
		}
	}
	result.WorkersTotal = len(result.Workers)
	return result, nil
}

func publicWorkerFingerprint(identity string, secret []byte) (string, error) {
	if len(secret) != 32 {
		return "", fmt.Errorf("public worker HMAC secret must be 32 bytes")
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(identity))
	return hex.EncodeToString(mac.Sum(nil))[:16], nil
}
