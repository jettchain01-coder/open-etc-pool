package proxy

import (
	"log"
	"math/big"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/etclabscore/go-etchash"
	"github.com/ethereum/go-ethereum/common"

	"github.com/etclabscore/open-etc-pool/metrics"
)

var ecip1099FBlockClassic uint64 = 11700000 // classic mainnet
var ecip1099FBlockMordor uint64 = 2520000   // mordor

var (
	hasher     *etchash.Etchash
	hasherOnce sync.Once
)

// getHasher builds the Etchash verifier once, safely under concurrent share
// submissions (this was previously an unsynchronized nil-check + assignment on
// a package global — a data race).
func getHasher(network string) *etchash.Etchash {
	hasherOnce.Do(func() {
		switch network {
		case "classic":
			hasher = etchash.New(&ecip1099FBlockClassic, nil)
		case "mordor":
			hasher = etchash.New(&ecip1099FBlockMordor, nil)
		default:
			log.Printf("Unknown network configuration %s", network)
		}
	})
	return hasher
}

func effectiveShareDifficulty(login, worker string, fallback int64) int64 {
	target := strings.TrimSpace(os.Getenv("MIDNIGHT_POOL_SHARE_OVERRIDE_WORKER"))
	if target == "" || !strings.EqualFold(target, login+"."+worker) {
		return fallback
	}
	raw := strings.TrimSpace(os.Getenv("MIDNIGHT_POOL_SHARE_OVERRIDE_DIFFICULTY"))
	difficulty, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || difficulty < 1 {
		return fallback
	}
	return difficulty
}

func (s *ProxyServer) processShare(login, id, ip string, t *BlockTemplate, params []string) (bool, bool) {
	return s.processShareWithDifficulty(login, id, ip, t, params, effectiveShareDifficulty(login, id, s.config.Proxy.Difficulty))
}

func (s *ProxyServer) processShareWithDifficulty(login, id, ip string, t *BlockTemplate, params []string, shareDiff int64) (bool, bool) {
	if s.blockRecoveryBlocked.Load() {
		log.Printf("Mining share rejected while accepted/ambiguous block accounting is being recovered")
		metrics.ShareOutcome(metrics.ShareBackendError)
		return false, false
	}
	if t == nil {
		metrics.ShareOutcome(metrics.ShareStale)
		return false, false
	}
	if len(params) != 3 ||
		!noncePattern.MatchString(params[0]) ||
		!hashPattern.MatchString(params[1]) ||
		!hashPattern.MatchString(params[2]) {
		metrics.ShareOutcome(metrics.ShareMalformed)
		return false, false
	}
	verifier := getHasher(s.config.Network)
	if verifier == nil {
		return false, false
	}
	nonceHex := params[0]
	hashNoNonce := params[1]
	mixDigest := params[2]
	nonce, err := strconv.ParseUint(strings.TrimPrefix(nonceHex, "0x"), 16, 64)
	if err != nil {
		metrics.ShareOutcome(metrics.ShareMalformed)
		return false, false
	}

	h, ok := t.headers[hashNoNonce]
	if !ok {
		log.Printf("Stale share from %v@%v", login, ip)
		metrics.ShareOutcome(metrics.ShareStale)
		return false, false
	}

	share := Block{
		number:      h.height,
		hashNoNonce: common.HexToHash(hashNoNonce),
		difficulty:  big.NewInt(shareDiff),
		nonce:       nonce,
		mixDigest:   common.HexToHash(mixDigest),
	}

	block := Block{
		number:      h.height,
		hashNoNonce: common.HexToHash(hashNoNonce),
		difficulty:  h.diff,
		nonce:       nonce,
		mixDigest:   common.HexToHash(mixDigest),
	}

	if !verifier.Verify(share) {
		metrics.ShareOutcome(metrics.ShareInvalid)
		return false, false
	}

	if verifier.Verify(block) {
		if s.blockJournal == nil || t.upstream == nil {
			log.Printf("CRITICAL: valid block share at height %d not submitted because durable journal or upstream is unavailable", h.height)
		} else {
			record := blockJournalRecord{
				ID: blockJournalID(login, params), State: blockStatePrepared,
				Login: login, Worker: id, IP: ip, Params: append([]string(nil), params...),
				ShareDiff: shareDiff, RoundDiff: new(big.Int).Set(h.diff).String(),
				Height: h.height, Upstream: t.upstream.Name,
			}
			if err := s.blockJournal.append(record); err != nil {
				log.Printf("CRITICAL: valid block share at height %d not submitted; could not durably journal candidate: %v", h.height, err)
			} else {
				ok, submitErr := t.upstream.SubmitBlock(params)
				if submitErr != nil {
					record.State = blockStateUnknown
					if journalErr := s.blockJournal.append(record); journalErr != nil {
						log.Printf("CRITICAL: submission outcome unknown and journal update failed for %s: %v", record.ID, journalErr)
					}
					metrics.BlockSubmissions.WithLabelValues(metrics.SubmitError).Inc()
					log.Printf("Block submission outcome unknown at height %v for %v: %v", h.height, t.Header, submitErr)
					s.blockRecoveryBlocked.Store(true)
					go s.recoverBlockJournal()
					// Do not record this proof as an ordinary share: the node may
					// have accepted it, and replaying it into roundCurrent could
					// double-count the solver when the journal is reconciled.
					metrics.ShareOutcome(metrics.ShareBackendError)
					return false, false
				} else if !ok {
					record.State = blockStateRejected
					journalErr := s.blockJournal.append(record)
					metrics.BlockSubmissions.WithLabelValues(metrics.SubmitRejected).Inc()
					if journalErr != nil {
						log.Printf("CRITICAL: rejected block state could not be journaled for %s: %v", record.ID, journalErr)
						s.blockRecoveryBlocked.Store(true)
						go s.recoverBlockJournal()
						metrics.ShareOutcome(metrics.ShareBackendError)
						return false, false
					}
					log.Printf("Block rejected at height %v for %v", h.height, t.Header)
				} else {
					record.State = blockStateAccepted
					metrics.BlockSubmissions.WithLabelValues(metrics.SubmitAccepted).Inc()
					if journalErr := s.blockJournal.append(record); journalErr != nil {
						log.Printf("CRITICAL: ETC accepted block %s but accepted state could not be journaled: %v", record.ID, journalErr)
						s.blockRecoveryBlocked.Store(true)
						go s.recoverBlockJournal()
						metrics.ShareOutcome(metrics.ShareBackendError)
						return false, false
					}
					exist, writeErr := s.backend.WriteBlock(login, id, params, shareDiff, new(big.Int).Set(h.diff), h.height, s.hashrateExpiration)
					if writeErr != nil {
						log.Printf("CRITICAL: ETC accepted block at height %d but Redis accounting is pending in durable journal: %v", h.height, writeErr)
						s.blockRecoveryBlocked.Store(true)
						go s.recoverBlockJournal()
						metrics.ShareOutcome(metrics.ShareBackendError)
						return false, false
					}
					if exist {
						record.State = blockStateAccounted
						if journalErr := s.blockJournal.append(record); journalErr != nil {
							log.Printf("CRITICAL: duplicate ETC block %s journal finalization failed: %v", record.ID, journalErr)
							s.blockRecoveryBlocked.Store(true)
							go s.recoverBlockJournal()
							metrics.ShareOutcome(metrics.ShareBackendError)
							return false, false
						}
						metrics.ShareOutcome(metrics.ShareDuplicate)
						return true, false
					}
					record.State = blockStateAccounted
					if journalErr := s.blockJournal.append(record); journalErr != nil {
						log.Printf("CRITICAL: Redis accounting completed but journal finalization failed for %s: %v", record.ID, journalErr)
						s.blockRecoveryBlocked.Store(true)
						go s.recoverBlockJournal()
						metrics.ShareOutcome(metrics.ShareBackendError)
						return false, false
					}
					s.fetchBlockTemplate()
					log.Printf("Inserted block %v to backend", h.height)
					metrics.BlocksFound.Inc()
					log.Printf("Block found by miner %v@%v at height %d", login, ip, h.height)
					metrics.ShareOutcome(metrics.ShareValid)
					return false, true
				}
			}
		}
	}
	exist, err := s.backend.WriteShare(login, id, params, shareDiff, h.height, s.hashrateExpiration)
	if exist {
		metrics.ShareOutcome(metrics.ShareDuplicate)
		return true, false
	}
	if err != nil {
		log.Printf("Share accounting failure for %v@%v: %v", login, ip, err)
		metrics.ShareOutcome(metrics.ShareBackendError)
		return false, false
	}
	metrics.ShareOutcome(metrics.ShareValid)
	return false, true

}
