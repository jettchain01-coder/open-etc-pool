package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/mux"

	"github.com/etclabscore/open-etc-pool/metrics"
	"github.com/etclabscore/open-etc-pool/policy"
	"github.com/etclabscore/open-etc-pool/rpc"
	"github.com/etclabscore/open-etc-pool/storage"
	"github.com/etclabscore/open-etc-pool/util"
)

type ProxyServer struct {
	config               *Config
	blockTemplate        atomic.Value
	upstream             int32
	upstreams            []*rpc.RPCClient
	backend              *storage.RedisClient
	blockJournal         *blockJournal
	blockRecoveryMu      sync.Mutex
	blockRecoveryBlocked atomic.Bool
	diff                 string
	policy               *policy.PolicyServer
	hashrateExpiration   time.Duration
	failsCount           int64

	// Stratum
	sessionsMu sync.RWMutex
	sessions   map[*Session]struct{}
	timeout    time.Duration
	Extranonce string

	// NiceHash Stratum
	niceHashSessionsMu sync.RWMutex
	niceHashSessions   map[*niceHashSession]struct{}
	niceHashTimeout    time.Duration
}

type jobDetails struct {
	JobID      string
	SeedHash   string
	HeaderHash string
}

type Session struct {
	ip  string
	enc *json.Encoder

	// Stratum
	sync.Mutex
	conn           *net.TCPConn
	login          string
	subscriptionID string
	JobDeatils     jobDetails

	// Standard Ethereum Stratum session state.
	standardStratum bool
	subscribed      bool
	authorized      bool
	worker          string
	varDiff         *VarDiffController
	extranonce      string
	jobs            map[string]standardStratumJob
}

func NewProxy(cfg *Config, backend *storage.RedisClient) *ProxyServer {
	if len(cfg.Name) == 0 {
		log.Fatal("You must set instance name")
	}
	policy := policy.Start(&cfg.Proxy.Policy, backend)

	proxy := &ProxyServer{config: cfg, backend: backend, policy: policy, upstream: -1}
	proxy.diff = util.GetTargetHex(cfg.Proxy.Difficulty)

	proxy.upstreams = make([]*rpc.RPCClient, len(cfg.Upstream))
	for i, v := range cfg.Upstream {
		proxy.upstreams[i] = rpc.NewRPCClient(v.Name, v.Url, v.Timeout)
		log.Printf("Upstream: %s => %s", v.Name, v.Url)
	}
	proxy.checkUpstreams()
	if selected := proxy.rpc(); selected != nil {
		log.Printf("Selected mining upstream: %s => %s", selected.Name, selected.Url)
	} else {
		log.Printf("No healthy mining upstream available; mining work disabled")
	}

	proxy.hashrateExpiration = util.MustParseDuration(cfg.Proxy.HashrateExpiration)
	journalPath := cfg.BlockJournalPath
	if journalPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Printf("CRITICAL: cannot determine home directory for block journal: %v; mining accounting disabled", err)
			proxy.blockRecoveryBlocked.Store(true)
		} else {
			journalPath = filepath.Join(home, ".midnight-pool", "block-submissions.jsonl")
		}
	}
	if journalPath != "" {
		journal, err := openBlockJournal(journalPath)
		if err != nil {
			log.Printf("CRITICAL: block journal unavailable: %v; mining accounting disabled", err)
			proxy.blockRecoveryBlocked.Store(true)
		} else {
			proxy.blockJournal = journal
			proxy.recoverBlockJournal()
			go proxy.watchBlockJournal()
		}
	}

	if cfg.Proxy.Stratum.Enabled {
		proxy.sessions = make(map[*Session]struct{})
		go proxy.ListenTCP()
	}
	if cfg.Proxy.StratumNiceHash.Enabled {
		proxy.niceHashSessions = make(map[*niceHashSession]struct{})
		go proxy.ListenNiceHash()
	}

	proxy.fetchBlockTemplate()

	refreshIntv := util.MustParseDuration(cfg.Proxy.BlockRefreshInterval)
	refreshTimer := time.NewTimer(refreshIntv)
	log.Printf("Set block refresh every %v", refreshIntv)

	checkIntv := util.MustParseDuration(cfg.UpstreamCheckInterval)
	checkTimer := time.NewTimer(checkIntv)

	stateUpdateIntv := util.MustParseDuration(cfg.Proxy.StateUpdateInterval)
	stateUpdateTimer := time.NewTimer(stateUpdateIntv)

	go func() {
		for {
			select {
			case <-refreshTimer.C:
				proxy.fetchBlockTemplate()
				refreshTimer.Reset(refreshIntv)
			}
		}
	}()

	go func() {
		for {
			select {
			case <-checkTimer.C:
				proxy.checkUpstreams()
				checkTimer.Reset(checkIntv)
			}
		}
	}()

	go func() {
		for {
			select {
			case <-stateUpdateTimer.C:
				t := proxy.currentBlockTemplate()
				if t != nil {
					err := backend.WriteNodeState(cfg.Name, t.Height, t.Difficulty)
					if err != nil {
						log.Printf("Failed to write node state to backend: %v", err)
						proxy.markSick()
					} else {
						proxy.markOk()
					}
				}
				stateUpdateTimer.Reset(stateUpdateIntv)
			}
		}
	}()

	return proxy
}

func (s *ProxyServer) Start() {
	log.Printf("Starting proxy on %v", s.config.Proxy.Listen)
	r := mux.NewRouter()
	r.Handle("/{login:0x[0-9a-fA-F]{40}}/{id:[0-9a-zA-Z-_]{1,8}}", s)
	r.Handle("/{login:0x[0-9a-fA-F]{40}}", s)
	srv := &http.Server{
		Addr:           s.config.Proxy.Listen,
		Handler:        r,
		MaxHeaderBytes: s.config.Proxy.LimitHeadersSize,
	}
	err := srv.ListenAndServe()
	if err != nil {
		log.Fatalf("Failed to start proxy: %v", err)
	}
}

func (s *ProxyServer) rpc() *rpc.RPCClient {
	i := atomic.LoadInt32(&s.upstream)
	if i < 0 || int(i) >= len(s.upstreams) {
		return nil
	}
	return s.upstreams[i]
}

func (s *ProxyServer) checkUpstreams() {
	candidate := int32(-1)

	for i, v := range s.upstreams {
		ok := v.Check()
		metrics.SetUpstreamHealthy(v.Url, ok)
		if ok && candidate == -1 {
			candidate = int32(i)
		}
	}

	current := atomic.LoadInt32(&s.upstream)
	if current != candidate {
		if candidate == -1 {
			log.Printf("No healthy mining upstream available; mining work disabled")
		} else {
			selected := s.upstreams[candidate]
			log.Printf("Switching to mining upstream %s => %s", selected.Name, selected.Url)
		}
		atomic.StoreInt32(&s.upstream, candidate)
	}
}

func (s *ProxyServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		s.writeError(w, 405, "rpc: POST method required, received "+r.Method)
		return
	}
	ip := s.remoteAddr(r)
	if !s.policy.IsBanned(ip) {
		s.handleClient(w, r, ip)
	}
}

func (s *ProxyServer) remoteAddr(r *http.Request) string {
	if s.config.Proxy.BehindReverseProxy {
		// Trust only the rightmost X-Forwarded-For entry: it is the address our
		// own reverse proxy appended for the peer that connected to it. Entries
		// to the left are supplied by the client and therefore spoofable — using
		// them lets a miner evade bans and, worse, drive the ipset ban of an
		// arbitrary victim IP. This assumes a single trusted proxy that appends
		// XFF (nginx's $proxy_add_x_forwarded_for).
		if xff := r.Header.Get("X-Forwarded-For"); len(xff) > 0 {
			parts := strings.Split(xff, ",")
			ip := strings.TrimSpace(parts[len(parts)-1])
			if net.ParseIP(ip) != nil {
				return ip
			}
		}
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

func (s *ProxyServer) handleClient(w http.ResponseWriter, r *http.Request, ip string) {
	if r.ContentLength > s.config.Proxy.LimitBodySize {
		log.Printf("Socket flood from %s", ip)
		s.policy.ApplyMalformedPolicy(ip)
		http.Error(w, "Request too large", http.StatusExpectationFailed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.config.Proxy.LimitBodySize)
	defer r.Body.Close()

	cs := &Session{ip: ip, enc: json.NewEncoder(w)}
	dec := json.NewDecoder(r.Body)
	for {
		var req JSONRpcReq
		if err := dec.Decode(&req); err == io.EOF {
			break
		} else if err != nil {
			log.Printf("Malformed request from %v: %v", ip, err)
			s.policy.ApplyMalformedPolicy(ip)
			return
		}
		cs.handleMessage(s, r, &req)
	}
}

func (cs *Session) handleMessage(s *ProxyServer, r *http.Request, req *JSONRpcReq) {
	if req.Id == nil {
		log.Printf("Missing RPC id from %s", cs.ip)
		s.policy.ApplyMalformedPolicy(cs.ip)
		return
	}

	vars := mux.Vars(r)
	login := strings.ToLower(vars["login"])

	if !util.IsValidHexAddress(login) {
		errReply := &ErrorReply{Code: -1, Message: "Invalid login"}
		cs.sendError(req.Id, errReply)
		return
	}
	if !s.policy.ApplyLoginPolicy(login, cs.ip) {
		errReply := &ErrorReply{Code: -1, Message: "You are blacklisted"}
		cs.sendError(req.Id, errReply)
		return
	}

	// Handle RPC methods
	switch req.Method {
	case "eth_getWork":
		reply, errReply := s.handleGetWorkRPC(cs)
		if errReply != nil {
			cs.sendError(req.Id, errReply)
			break
		}
		cs.sendResult(req.Id, &reply)
	case "eth_submitWork":
		if req.Params != nil {
			var params []string
			err := json.Unmarshal(req.Params, &params)
			if err != nil {
				log.Printf("Unable to parse params from %v", cs.ip)
				s.policy.ApplyMalformedPolicy(cs.ip)
				break
			}
			reply, errReply := s.handleSubmitRPC(cs, login, vars["id"], params)
			if errReply != nil {
				cs.sendError(req.Id, errReply)
				break
			}
			cs.sendResult(req.Id, &reply)
		} else {
			s.policy.ApplyMalformedPolicy(cs.ip)
			errReply := &ErrorReply{Code: -1, Message: "Malformed request"}
			cs.sendError(req.Id, errReply)
		}
	case "eth_getBlockByNumber":
		reply := s.handleGetBlockByNumberRPC()
		cs.sendResult(req.Id, reply)
	case "eth_submitHashrate":
		cs.sendResult(req.Id, true)
	default:
		errReply := s.handleUnknownRPC(cs, req.Method)
		cs.sendError(req.Id, errReply)
	}
}

func (cs *Session) sendResult(id json.RawMessage, result interface{}) error {
	message := JSONRpcResp{Id: id, Version: "2.0", Error: nil, Result: result}
	return cs.enc.Encode(&message)
}

func (cs *Session) sendError(id json.RawMessage, reply *ErrorReply) error {
	message := JSONRpcResp{Id: id, Version: "2.0", Error: reply}
	return cs.enc.Encode(&message)
}

func (s *ProxyServer) writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	io.WriteString(w, msg)
}

func (s *ProxyServer) currentBlockTemplate() *BlockTemplate {
	t := s.blockTemplate.Load()
	if t != nil {
		return t.(*BlockTemplate)
	} else {
		return nil
	}
}

func (s *ProxyServer) markSick() {
	atomic.AddInt64(&s.failsCount, 1)
}

func (s *ProxyServer) isSick() bool {
	x := atomic.LoadInt64(&s.failsCount)
	if s.config.Proxy.HealthCheck && x >= s.config.Proxy.MaxFails {
		return true
	}
	return false
}

func (s *ProxyServer) markOk() {
	atomic.StoreInt64(&s.failsCount, 0)
}

// watchBlockJournal retries unresolved/accepted records periodically. This
// covers a node that only places an ambiguously submitted block into the
// canonical chain after the original RPC timeout.
func (s *ProxyServer) watchBlockJournal() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		s.recoverBlockJournal()
	}
}

// recoverBlockJournal runs before miner listeners start. Accepted records are
// replayed idempotently into Redis. Prepared/unknown records are reconciled
// against canonical ETC blocks using both nonce and mix digest; absent matches
// remain unresolved rather than being falsely rejected or credited.
func journalRecordNeedsManualReconciliation(record blockJournalRecord, canonicalBlockFound bool) bool {
	return record.State == blockStatePrepared && !canonicalBlockFound
}

func (s *ProxyServer) recoverBlockJournal() {
	s.blockRecoveryMu.Lock()
	defer s.blockRecoveryMu.Unlock()
	if s.blockJournal == nil {
		s.blockRecoveryBlocked.Store(true)
		return
	}
	records, err := s.blockJournal.pending()
	if err != nil {
		log.Printf("CRITICAL: cannot read block journal: %v; mining accounting disabled", err)
		s.blockJournal = nil
		s.blockRecoveryBlocked.Store(true)
		return
	}
	if len(records) == 0 {
		s.blockRecoveryBlocked.Store(false)
		return
	}
	upstream := s.rpc()
	if upstream == nil {
		log.Printf("CRITICAL: %d block journal record(s) pending but no healthy upstream is available", len(records))
		s.blockRecoveryBlocked.Store(true)
		return
	}

	blocked := false
	for _, record := range records {
		// First detect a Redis transaction that committed before the previous
		// process crashed, including candidates whose short PoW key expired.
		alreadyRecorded, checkErr := s.backend.HasBlockProofOrHash(record.Params, "", record.Height)
		if checkErr != nil {
			log.Printf("Block journal Redis reconciliation deferred for %s: %v", record.ID, checkErr)
			blocked = true
			continue
		}
		if alreadyRecorded {
			if err := s.finalizeJournalRecord(record); err != nil {
				log.Printf("CRITICAL: existing Redis candidate found but journal finalization failed for %s: %v", record.ID, err)
				blocked = true
			}
			continue
		}

		canonicalBlock, tip, lookupErr := s.findJournalBlock(upstream, record)
		if lookupErr != nil {
			log.Printf("Block journal reconciliation deferred for %s: %v", record.ID, lookupErr)
			blocked = true
			continue
		}
		if journalRecordNeedsManualReconciliation(record, canonicalBlock != nil) {
			log.Printf("CRITICAL: prepared block candidate %s has no canonical match; submission outcome is unknown; manual reconciliation required", record.ID)
			blocked = true
			continue
		}
		if canonicalBlock == nil && tip < record.Height+16 {
			log.Printf("Block candidate %s remains unresolved until the canonical search window closes", record.ID)
			blocked = true
			continue
		}

		canonicalHash := ""
		if canonicalBlock != nil {
			canonicalHash = canonicalBlock.Hash
			record.State = blockStateAccepted
			if err := s.blockJournal.append(record); err != nil {
				log.Printf("CRITICAL: canonical block found but accepted state could not be journaled for %s: %v", record.ID, err)
				blocked = true
				continue
			}
		} else {
			// The full +/-16 block and uncle search window has elapsed. Record
			// the valid proof as a pool candidate so the unlocker can classify it
			// as an orphan rather than losing the solver's round contribution.
			log.Printf("No canonical block/uncle found for %s after search window; recording orphan candidate", record.ID)
		}

		if err := s.accountJournalBlock(record, canonicalHash); err != nil {
			log.Printf("CRITICAL: accepted/ambiguous ETC block %s still needs Redis accounting: %v", record.ID, err)
			blocked = true
			continue
		}
		if err := s.finalizeJournalRecord(record); err != nil {
			log.Printf("CRITICAL: Redis accounting completed but journal finalization failed for %s: %v", record.ID, err)
			blocked = true
		}
	}
	s.blockRecoveryBlocked.Store(blocked)
}

// finalizeJournalRecord durably marks a recovered block as accounted.
// If the journal cannot record that state, recovery must remain fail-closed.
func (s *ProxyServer) finalizeJournalRecord(record blockJournalRecord) error {
	if s.blockJournal == nil {
		s.blockRecoveryBlocked.Store(true)
		return fmt.Errorf("block journal is unavailable while finalizing %s", record.ID)
	}
	record.State = blockStateAccounted
	if err := s.blockJournal.append(record); err != nil {
		s.blockRecoveryBlocked.Store(true)
		return err
	}
	return nil
}

func (s *ProxyServer) findJournalBlock(upstream interface {
	GetBlockNumber() (uint64, error)
	GetBlockByHeight(int64) (*rpc.GetBlockReply, error)
	GetUncleByBlockNumberAndIndex(int64, int) (*rpc.GetBlockReply, error)
}, record blockJournalRecord) (*rpc.GetBlockReply, uint64, error) {
	tip, err := upstream.GetBlockNumber()
	if err != nil {
		return nil, 0, err
	}
	start := uint64(0)
	if record.Height > 16 {
		start = record.Height - 16
	}
	end := record.Height + 16
	if end > tip {
		end = tip
	}
	for height := start; height <= end; height++ {
		block, err := upstream.GetBlockByHeight(int64(height))
		if err != nil {
			return nil, tip, err
		}
		if sameSubmittedProof(block, record) {
			return block, tip, nil
		}
		if block != nil {
			for uncleIndex := range block.Uncles {
				uncle, err := upstream.GetUncleByBlockNumberAndIndex(int64(height), uncleIndex)
				if err != nil {
					return nil, tip, err
				}
				if sameSubmittedProof(uncle, record) {
					return uncle, tip, nil
				}
			}
		}
		if height == ^uint64(0) {
			break
		}
	}
	return nil, tip, nil
}

func (s *ProxyServer) accountJournalBlock(record blockJournalRecord, canonicalHash string) error {
	if len(record.Params) != 3 || record.Login == "" || record.ShareDiff <= 0 {
		return fmt.Errorf("invalid accepted block journal record %s", record.ID)
	}
	roundDiff, ok := new(big.Int).SetString(record.RoundDiff, 10)
	if !ok || roundDiff.Sign() <= 0 {
		return fmt.Errorf("invalid network difficulty in block journal record %s", record.ID)
	}
	alreadyRecorded, err := s.backend.HasBlockProofOrHash(record.Params, canonicalHash, record.Height)
	if err != nil {
		return err
	}
	if alreadyRecorded {
		log.Printf("Block journal replay found proof/hash already recorded for %s", record.ID)
		return nil
	}
	exist, err := s.backend.WriteBlock(record.Login, record.Worker, record.Params,
		record.ShareDiff, roundDiff, record.Height, s.hashrateExpiration)
	if err != nil {
		return err
	}
	if exist {
		log.Printf("Block journal replay found existing proof for %s; accounting is already present", record.ID)
	}
	return nil
}
