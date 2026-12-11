package proxy

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/etclabscore/open-etc-pool/rpc"
)

const (
	blockStatePrepared  = "prepared"
	blockStateUnknown   = "unknown"
	blockStateAccepted  = "accepted"
	blockStateRejected  = "rejected"
	blockStateAccounted = "accounted"
)

type blockJournalRecord struct {
	ID        string   `json:"id"`
	State     string   `json:"state"`
	Login     string   `json:"login"`
	Worker    string   `json:"worker"`
	IP        string   `json:"ip"`
	Params    []string `json:"params"`
	ShareDiff int64    `json:"shareDiff"`
	RoundDiff string   `json:"roundDiff"`
	Height    uint64   `json:"height"`
	Upstream  string   `json:"upstream"`
}

type blockJournal struct {
	mu         sync.Mutex
	file       *os.File
	path       string
	appendHook func(blockJournalRecord) error
}

func openBlockJournal(path string) (*blockJournal, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("block journal path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create block journal directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("open block journal: %w", err)
	}
	if err := f.Chmod(0600); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("secure block journal permissions: %w", err)
	}
	return &blockJournal{file: f, path: path}, nil
}

func blockJournalID(login string, params []string) string {
	sum := sha256.Sum256([]byte(login + "\x00" + strings.Join(params, "\x00")))
	return hex.EncodeToString(sum[:])
}

func (j *blockJournal) append(record blockJournalRecord) error {
	if j == nil || j.file == nil {
		return fmt.Errorf("block journal is unavailable")
	}
	if record.ID == "" || record.State == "" {
		return fmt.Errorf("block journal record requires ID and state")
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.appendHook != nil {
		if err := j.appendHook(record); err != nil {
			return fmt.Errorf("injected journal append failure: %w", err)
		}
	}
	if _, err := j.file.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("append block journal: %w", err)
	}
	if err := j.file.Sync(); err != nil {
		return fmt.Errorf("sync block journal: %w", err)
	}
	return nil
}

// pending returns the latest durable state for each block proof. A truncated
// final line is ignored: the previous complete state remains authoritative.
func (j *blockJournal) pending() ([]blockJournalRecord, error) {
	if j == nil {
		return nil, fmt.Errorf("block journal is unavailable")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	f, err := os.Open(j.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	latest := make(map[string]blockJournalRecord)
	r := bufio.NewReader(f)
	for {
		line, readErr := r.ReadString('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			var record blockJournalRecord
			if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &record); err != nil {
				return nil, fmt.Errorf("corrupt block journal %s: %w", j.path, err)
			}
			if record.ID == "" || record.State == "" {
				return nil, fmt.Errorf("invalid block journal record in %s", j.path)
			}
			latest[record.ID] = record
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	out := make([]blockJournalRecord, 0, len(latest))
	for _, record := range latest {
		if record.State == blockStatePrepared || record.State == blockStateUnknown || record.State == blockStateAccepted {
			out = append(out, record)
		}
	}
	return out, nil
}

func sameSubmittedProof(block *rpc.GetBlockReply, record blockJournalRecord) bool {
	if block == nil || len(record.Params) != 3 || block.Nonce == "" || block.MixHash == "" {
		return false
	}
	return strings.EqualFold(block.Nonce, record.Params[0]) &&
		strings.EqualFold(block.MixHash, record.Params[2])
}
