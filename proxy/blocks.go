package proxy

import (
	"errors"
	"log"
	"math/big"
	"strconv"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/common"

	"github.com/etclabscore/open-etc-pool/rpc"
	"github.com/etclabscore/open-etc-pool/util"
)

const maxBacklog = 3

type heightDiffPair struct {
	diff   *big.Int
	height uint64
}

type BlockTemplate struct {
	sync.RWMutex
	Header               string
	Seed                 string
	Target               string
	Difficulty           *big.Int
	Height               uint64
	GetPendingBlockCache *rpc.GetBlockReplyPart
	upstream             *rpc.RPCClient
	nonces               map[string]bool
	headers              map[string]heightDiffPair
}

type Block struct {
	difficulty  *big.Int
	hashNoNonce common.Hash
	nonce       uint64
	mixDigest   common.Hash
	number      uint64
}

func (b Block) Difficulty() *big.Int     { return b.difficulty }
func (b Block) HashNoNonce() common.Hash { return b.hashNoNonce }
func (b Block) Nonce() uint64            { return b.nonce }
func (b Block) MixDigest() common.Hash   { return b.mixDigest }
func (b Block) NumberU64() uint64        { return b.number }

func (s *ProxyServer) fetchBlockTemplate() {
	upstream := s.rpc()
	if upstream == nil {
		s.blockTemplate.Store((*BlockTemplate)(nil))
		log.Printf("Mining work unavailable: no healthy upstream")
		return
	}

	t := s.currentBlockTemplate()
	pendingReply, height, diff, err := s.fetchPendingBlockFrom(upstream)
	if err != nil {
		s.blockTemplate.Store((*BlockTemplate)(nil))
		log.Printf("Error refreshing pending block on %s: %s", upstream.Name, err)
		return
	}

	reply, err := upstream.GetWork()
	if err != nil {
		s.blockTemplate.Store((*BlockTemplate)(nil))
		log.Printf("Error refreshing mining work on %s: %s", upstream.Name, err)
		return
	}

	if len(reply) != 3 && len(reply) != 4 {
		s.blockTemplate.Store((*BlockTemplate)(nil))
		log.Printf("Invalid work response from %s: expected 3 or 4 values, got %d", upstream.Name, len(reply))
		return
	}

	if reply[0] == "" || reply[1] == "" || reply[2] == "" || len(reply[0]) < 10 {
		s.blockTemplate.Store((*BlockTemplate)(nil))
		log.Printf("Incomplete mining work response from %s", upstream.Name)
		return
	}

	if len(reply) == 4 {
		workHeight, parseErr := strconv.ParseUint(strings.TrimPrefix(reply[3], "0x"), 16, 64)
		if parseErr != nil || workHeight != height {
			s.blockTemplate.Store((*BlockTemplate)(nil))
			log.Printf("Mismatched mining work height from %s: work=%s pending=%d", upstream.Name, reply[3], height)
			return
		}
	}

	if t != nil && t.upstream == upstream && t.Header == reply[0] {
		return
	}

	targetDiff, err := util.TargetHexToDiffChecked(reply[2])
	if err != nil {
		s.blockTemplate.Store((*BlockTemplate)(nil))
		log.Printf("Invalid work target on %s: %s", upstream.Name, err)
		return
	}

	pendingReply.Difficulty = util.ToHex(s.config.Proxy.Difficulty)
	newTemplate := BlockTemplate{
		Header:               reply[0],
		Seed:                 reply[1],
		Target:               reply[2],
		Difficulty:           new(big.Int).Set(diff),
		Height:               height,
		GetPendingBlockCache: pendingReply,
		upstream:             upstream,
		headers:              make(map[string]heightDiffPair),
	}

	newTemplate.headers[reply[0]] = heightDiffPair{
		diff:   targetDiff,
		height: height,
	}

	if t != nil && t.upstream == upstream {
		for k, v := range t.headers {
			if v.height <= height && height-v.height < maxBacklog {
				newTemplate.headers[k] = v
			}
		}
	}

	s.blockTemplate.Store(&newTemplate)
	log.Printf("New block to mine on %s at height %d / %s", upstream.Name, height, reply[0][0:10])

	if s.config.Proxy.Stratum.Enabled {
		go s.broadcastNewJobs()
	}
	if s.config.Proxy.StratumNiceHash.Enabled {
		go s.broadcastNiceHashJobs()
	}
}

func (s *ProxyServer) fetchPendingBlock() (*rpc.GetBlockReplyPart, uint64, *big.Int, error) {
	return s.fetchPendingBlockFrom(s.rpc())
}

func (s *ProxyServer) fetchPendingBlockFrom(upstream *rpc.RPCClient) (*rpc.GetBlockReplyPart, uint64, *big.Int, error) {
	if upstream == nil {
		return nil, 0, nil, errors.New("no healthy mining upstream")
	}

	reply, err := upstream.GetPendingBlock()
	if err != nil {
		return nil, 0, nil, err
	}
	if reply == nil {
		return nil, 0, nil, errors.New("pending block response is empty")
	}

	blockNumber, err := strconv.ParseUint(strings.TrimPrefix(reply.Number, "0x"), 16, 64)
	if err != nil {
		return nil, 0, nil, err
	}

	blockDiff, ok := new(big.Int).SetString(strings.TrimPrefix(reply.Difficulty, "0x"), 16)
	if !ok || blockDiff.Sign() <= 0 {
		return nil, 0, nil, errors.New("invalid pending block difficulty")
	}

	return reply, blockNumber, blockDiff, nil
}
