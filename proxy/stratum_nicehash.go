package proxy

import (
	"bufio"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/etclabscore/open-etc-pool/util"
	"github.com/ethereum/go-ethereum/common"
)

const niceHashNonceBytes = 5

var niceHashJobSequence atomic.Uint64
var niceHashSessionSequence atomic.Uint64

type niceHashSession struct {
	conn net.Conn
	enc  *json.Encoder
	ip   string

	mu             sync.Mutex
	subscribed     bool
	authorized     bool
	login          string
	worker         string
	extranonce     string
	subscriptionID string
	jobs           map[string]niceHashJob
	closed         bool
}

type niceHashJob struct {
	header   string
	seed     string
	height   uint64
	template *BlockTemplate
}

type niceHashRequest struct {
	ID     json.RawMessage   `json:"id"`
	Method string            `json:"method"`
	Params []json.RawMessage `json:"params"`
}

type niceHashResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result"`
	Error   interface{}     `json:"error"`
}

func (cs *niceHashSession) send(id json.RawMessage, result, rpcError interface{}) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if cs.closed {
		return net.ErrClosed
	}
	_ = cs.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return cs.enc.Encode(niceHashResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
		Error:   rpcError,
	})
}

func (cs *niceHashSession) sendNotification(method string, params interface{}) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if cs.closed {
		return net.ErrClosed
	}
	_ = cs.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return cs.enc.Encode(map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
}

func (cs *niceHashSession) close() {
	cs.mu.Lock()
	if !cs.closed {
		cs.closed = true
		_ = cs.conn.Close()
	}
	cs.mu.Unlock()
}

func niceHashDeadline(timeout time.Duration) time.Time {
	return time.Now().Add(timeout)
}

func niceHashError(code int, message string) interface{} {
	return []interface{}{code, message}
}

func (s *ProxyServer) ListenNiceHash() {
	cfg := s.config.Proxy.StratumNiceHash
	timeout, err := time.ParseDuration(cfg.Timeout)
	if err != nil || timeout <= 0 {
		log.Printf("NiceHash Stratum not started: invalid timeout %q", cfg.Timeout)
		return
	}
	s.niceHashTimeout = timeout

	maxConn := cfg.MaxConn
	if maxConn <= 0 {
		maxConn = 1024
	}
	limit := make(chan struct{}, maxConn)

	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Printf("NiceHash Stratum listener failed: %v", err)
		return
	}
	defer listener.Close()

	log.Printf("MIDNIGHT POOL NiceHash-compatible Stratum listening on %s", cfg.Listen)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("NiceHash Stratum accept error: %v", err)
			continue
		}

		select {
		case limit <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}

		ip, _, err := net.SplitHostPort(conn.RemoteAddr().String())
		if err != nil || s.policy.IsBanned(ip) || !s.policy.ApplyLimitPolicy(ip) {
			_ = conn.Close()
			<-limit
			continue
		}

		extra := make([]byte, 3)
		if _, err := cryptorand.Read(extra); err != nil {
			_ = conn.Close()
			<-limit
			log.Printf("Unable to allocate miner extranonce: %v", err)
			continue
		}

		cs := &niceHashSession{
			conn:           conn,
			enc:            json.NewEncoder(conn),
			ip:             ip,
			extranonce:     hex.EncodeToString(extra),
			subscriptionID: strconv.FormatUint(niceHashSessionSequence.Add(1), 10),
			jobs:           make(map[string]niceHashJob),
		}

		s.niceHashSessionsMu.Lock()
		s.niceHashSessions[cs] = struct{}{}
		s.niceHashSessionsMu.Unlock()

		go func(session *niceHashSession) {
			defer func() {
				session.close()
				s.niceHashSessionsMu.Lock()
				delete(s.niceHashSessions, session)
				s.niceHashSessionsMu.Unlock()
				<-limit
			}()
			if err := s.handleNiceHashClient(session, timeout); err != nil &&
				!errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
				log.Printf("NiceHash miner %s disconnected: %v", session.ip, err)
			}
		}(cs)
	}
}

func (s *ProxyServer) handleNiceHashClient(cs *niceHashSession, timeout time.Duration) error {
	reader := bufio.NewReaderSize(cs.conn, 4096)

	for {
		_ = cs.conn.SetReadDeadline(niceHashDeadline(timeout))
		line, err := reader.ReadSlice('\n')
		if err != nil {
			if errors.Is(err, bufio.ErrBufferFull) {
				s.policy.BanClient(cs.ip)
			}
			return err
		}
		if len(line) > 4096 {
			s.policy.BanClient(cs.ip)
			return errors.New("oversized Stratum request")
		}

		line = []byte(strings.TrimSpace(string(line)))
		if len(line) == 0 {
			continue
		}

		var req niceHashRequest
		if err := json.Unmarshal(line, &req); err != nil {
			s.policy.ApplyMalformedPolicy(cs.ip)
			return err
		}

		if err := s.handleNiceHashRequest(cs, &req); err != nil {
			return err
		}
	}
}

func niceHashParams(req *niceHashRequest) ([]string, error) {
	params := make([]string, len(req.Params))
	for i, raw := range req.Params {
		if err := json.Unmarshal(raw, &params[i]); err != nil {
			return nil, err
		}
	}
	return params, nil
}

func (s *ProxyServer) handleNiceHashRequest(cs *niceHashSession, req *niceHashRequest) error {
	switch req.Method {
	case "mining.subscribe":
		cs.mu.Lock()
		cs.subscribed = true
		extra := cs.extranonce
		subID := cs.subscriptionID
		cs.mu.Unlock()

		result := []interface{}{
			[]interface{}{
				[]interface{}{"mining.notify", subID, "EthereumStratum/1.0.0"},
			},
			extra,
		}
		if err := cs.send(req.ID, result, nil); err != nil {
			return err
		}
		cs.mu.Lock()
		authorized := cs.authorized
		cs.mu.Unlock()
		if authorized {
			return s.sendNiceHashJob(cs, s.currentBlockTemplate())
		}
		return nil

	case "mining.authorize":
		params, err := niceHashParams(req)
		if err != nil || len(params) < 1 {
			return cs.send(req.ID, false, niceHashError(-1, "Invalid authorization parameters"))
		}

		parts := strings.SplitN(strings.ToLower(params[0]), ".", 2)
		login := parts[0]
		worker := "0"
		if len(parts) == 2 {
			worker = parts[1]
		}
		if !util.IsValidHexAddress(login) || !workerPattern.MatchString(worker) {
			return cs.send(req.ID, false, niceHashError(-1, "Invalid wallet or worker"))
		}
		if !s.policy.ApplyLoginPolicy(login, cs.ip) {
			return cs.send(req.ID, false, niceHashError(-1, "Wallet is not authorized"))
		}

		cs.mu.Lock()
		cs.login = login
		cs.worker = worker
		cs.authorized = true
		cs.mu.Unlock()

		if err := cs.send(req.ID, true, nil); err != nil {
			return err
		}
		return s.sendNiceHashJob(cs, s.currentBlockTemplate())

	case "mining.extranonce.subscribe":
		return cs.send(req.ID, true, nil)

	case "mining.submit":
		params, err := niceHashParams(req)
		if err != nil || len(params) != 3 {
			s.policy.ApplyMalformedPolicy(cs.ip)
			return cs.send(req.ID, false, niceHashError(-1, "Invalid submission parameters"))
		}

		cs.mu.Lock()
		authorized := cs.authorized
		login, worker := cs.login, cs.worker
		job, exists := cs.jobs[params[1]]
		extra := cs.extranonce
		cs.mu.Unlock()

		if !authorized {
			return cs.send(req.ID, false, niceHashError(24, "Not authorized"))
		}
		if strings.ToLower(params[0]) != login+"."+worker && strings.ToLower(params[0]) != login {
			return cs.send(req.ID, false, niceHashError(24, "Worker identity mismatch"))
		}
		if !exists {
			return cs.send(req.ID, false, niceHashError(21, "Stale or unknown job"))
		}

		minerNonce := strings.TrimPrefix(strings.ToLower(params[2]), "0x")
		if len(minerNonce) != niceHashNonceBytes*2 {
			s.policy.ApplyMalformedPolicy(cs.ip)
			return cs.send(req.ID, false, niceHashError(-1, "Invalid nonce length"))
		}
		if _, err := hex.DecodeString(minerNonce); err != nil {
			s.policy.ApplyMalformedPolicy(cs.ip)
			return cs.send(req.ID, false, niceHashError(-1, "Invalid nonce"))
		}

		nonceHex := "0x" + extra + minerNonce
		nonce, err := strconv.ParseUint(strings.TrimPrefix(nonceHex, "0x"), 16, 64)
		if err != nil {
			return cs.send(req.ID, false, niceHashError(-1, "Invalid reconstructed nonce"))
		}

		verifier := getHasher(s.config.Network)
		if verifier == nil {
			return cs.send(req.ID, false, niceHashError(20, "Proof verifier unavailable"))
		}
		mixDigest, _ := verifier.Compute(job.height, common.HexToHash(job.header), nonce)

		shareParams := []string{nonceHex, job.header, mixDigest.Hex()}
		template := job.template
		if template == nil {
			return cs.send(req.ID, false, niceHashError(21, "Job template unavailable"))
		}
		exist, valid := s.processShare(login, worker, cs.ip, template, shareParams)
		s.policy.ApplySharePolicy(cs.ip, !exist && valid)

		if exist {
			return cs.send(req.ID, false, niceHashError(22, "Duplicate share"))
		}
		if !valid {
			return cs.send(req.ID, false, niceHashError(23, "Invalid or stale share"))
		}
		return cs.send(req.ID, true, nil)

	default:
		return cs.send(req.ID, nil, niceHashError(-1, "Unsupported Stratum method"))
	}
}

func (s *ProxyServer) sendNiceHashJob(cs *niceHashSession, template *BlockTemplate) error {
	if template == nil || template.Header == "" || template.Seed == "" || s.isSick() {
		return nil
	}

	cs.mu.Lock()
	ready := !cs.closed && cs.subscribed && cs.authorized
	cs.mu.Unlock()
	if !ready {
		return nil
	}

	jobID := strconv.FormatUint(niceHashJobSequence.Add(1), 16)
	cs.mu.Lock()
	if cs.jobs == nil {
		cs.jobs = make(map[string]niceHashJob)
	}
	cs.jobs[jobID] = niceHashJob{
		header:   template.Header,
		seed:     template.Seed,
		height:   template.Height,
		template: template,
	}
	for len(cs.jobs) > 64 {
		jobIDs := make([]string, 0, len(cs.jobs))
		for id := range cs.jobs {
			jobIDs = append(jobIDs, id)
		}
		delete(cs.jobs, oldestHexJobID(jobIDs))
	}
	cs.mu.Unlock()

	if err := cs.sendNotification("mining.set_difficulty", []interface{}{float64(s.config.Proxy.Difficulty)}); err != nil {
		return err
	}
	return cs.sendNotification("mining.notify", []interface{}{
		jobID, template.Seed, template.Header, true,
	})
}

func (s *ProxyServer) broadcastNiceHashJobs() {
	template := s.currentBlockTemplate()
	if template == nil || template.Header == "" || s.isSick() {
		return
	}

	s.niceHashSessionsMu.RLock()
	sessions := make([]*niceHashSession, 0, len(s.niceHashSessions))
	for cs := range s.niceHashSessions {
		sessions = append(sessions, cs)
	}
	s.niceHashSessionsMu.RUnlock()

	for _, cs := range sessions {
		if err := s.sendNiceHashJob(cs, template); err != nil {
			log.Printf("NiceHash job transmission failed to %s: %v", cs.ip, err)
			cs.close()
		}
	}
}
