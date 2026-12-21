package proxy

import (
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/etclabscore/open-etc-pool/util"
)

const standardStratumMinerNonceBytes = 5

var (
	standardStratumJobSequence     atomic.Uint64
	standardStratumSessionSequence atomic.Uint64
)

type standardStratumJob struct {
	header     string
	seed       string
	height     uint64
	template   *BlockTemplate
	difficulty int64
}

// handleStandardStratum implements the common Ethereum Stratum methods on the
// existing standard listener. It deliberately shares processShare with the
// legacy and NiceHash ingress paths so PoW validation, journaling and Redis
// accounting remain centralized.
func (s *ProxyServer) handleStandardStratum(cs *Session, req *StratumReq) error {
	switch req.Method {
	case "mining.subscribe":
		extra := make([]byte, 3)
		if _, err := cryptorand.Read(extra); err != nil {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(20, "Unable to allocate extranonce"))
		}

		cs.Lock()
		cs.standardStratum = true
		cs.subscribed = true
		cs.extranonce = hex.EncodeToString(extra)
		cs.jobs = make(map[string]standardStratumJob)
		cs.subscriptionID = strconv.FormatUint(standardStratumSessionSequence.Add(1), 10)
		extraNonce := cs.extranonce
		subscriptionID := cs.subscriptionID
		authorized := cs.authorized
		cs.Unlock()

		result := []interface{}{
			[]interface{}{
				[]interface{}{"mining.notify", subscriptionID, "EthereumStratum/1.0.0"},
			},
			extraNonce,
		}
		if err := cs.sendStandardResponse(req.Id, result, nil); err != nil {
			return err
		}
		if authorized {
			return s.sendStandardStratumJob(cs, s.currentBlockTemplate())
		}
		return nil

	case "mining.authorize":
		params, err := standardStratumParams(req.Params)
		if err != nil || len(params) < 1 {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(-1, "Invalid authorization parameters"))
		}

		parts := strings.SplitN(strings.ToLower(params[0]), ".", 2)
		login := parts[0]
		worker := "0"
		if len(parts) == 2 {
			worker = parts[1]
		}
		if !validStandardStratumIdentity(login, worker) {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(-1, "Invalid wallet or worker"))
		}
		if !s.policy.ApplyLoginPolicy(login, cs.ip) {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(24, "Wallet is not authorized"))
		}

		cs.Lock()
		cs.standardStratum = true
		cs.login = login
		cs.worker = worker
		cs.authorized = true
		cs.varDiff = newSessionVarDiff(s.config.Proxy.VarDiff, s.config.Proxy.Difficulty)
		subscribed := cs.subscribed
		cs.Unlock()

		s.registerSession(cs)
		if err := cs.sendStandardResponse(req.Id, true, nil); err != nil {
			return err
		}
		if subscribed {
			return s.sendStandardStratumJob(cs, s.currentBlockTemplate())
		}
		return nil

	case "mining.extranonce.subscribe":
		return cs.sendStandardResponse(req.Id, true, nil)

	case "mining.submit":
		params, err := standardStratumParams(req.Params)
		if err != nil || len(params) != 3 {
			s.policy.ApplyMalformedPolicy(cs.ip)
			return cs.sendStandardResponse(req.Id, false, standardStratumError(-1, "Invalid submission parameters"))
		}

		cs.Lock()
		authorized := cs.authorized
		login, worker := cs.login, cs.worker
		extra := cs.extranonce
		job, exists := cs.jobs[params[1]]
		cs.Unlock()

		if !authorized {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(24, "Not authorized"))
		}
		identity := strings.ToLower(params[0])
		if identity != login+"."+worker && identity != login {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(24, "Worker identity mismatch"))
		}
		if !exists || job.template == nil {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(21, "Stale or unknown job"))
		}

		minerNonce := strings.TrimPrefix(strings.ToLower(params[2]), "0x")
		if len(minerNonce) != standardStratumMinerNonceBytes*2 {
			s.policy.ApplyMalformedPolicy(cs.ip)
			return cs.sendStandardResponse(req.Id, false, standardStratumError(-1, "Invalid nonce length"))
		}
		if _, err := hex.DecodeString(minerNonce); err != nil {
			s.policy.ApplyMalformedPolicy(cs.ip)
			return cs.sendStandardResponse(req.Id, false, standardStratumError(-1, "Invalid nonce"))
		}

		nonceHex := "0x" + extra + minerNonce
		nonce, err := strconv.ParseUint(strings.TrimPrefix(nonceHex, "0x"), 16, 64)
		if err != nil {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(-1, "Invalid reconstructed nonce"))
		}
		verifier := getHasher(s.config.Network)
		if verifier == nil {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(20, "Proof verifier unavailable"))
		}
		mixDigest, _ := verifier.Compute(job.height, common.HexToHash(job.header), nonce)
		shareParams := []string{nonceHex, job.header, mixDigest.Hex()}

		shareDifficulty := job.difficulty
		if shareDifficulty < 1 {
			shareDifficulty = effectiveShareDifficulty(login, worker, s.config.Proxy.Difficulty)
		}
		exist, valid := s.processShareWithDifficulty(login, worker, cs.ip, job.template, shareParams, shareDifficulty)
		policyOK := s.policy.ApplySharePolicy(cs.ip, !exist && valid)
		if exist {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(22, "Duplicate share"))
		}
		if !valid {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(23, "Invalid or stale share"))
		}
		if !policyOK {
			return cs.sendStandardResponse(req.Id, false, standardStratumError(23, "Share policy limit reached"))
		}
		if err := cs.sendStandardResponse(req.Id, true, nil); err != nil {
			return err
		}
		cs.Lock()
		controller := cs.varDiff
		cs.Unlock()
		if controller != nil {
			before := effectiveShareDifficulty(login, worker, controller.Difficulty())
			after := controller.RecordAcceptedShare(time.Now())
			if effectiveShareDifficulty(login, worker, after) != before {
				return s.sendStandardStratumJob(cs, job.template)
			}
		}
		return nil
	}

	return cs.sendStandardResponse(req.Id, nil, standardStratumError(-1, "Unsupported Stratum method"))
}

func newSessionVarDiff(cfg VarDiffConfig, poolDifficulty int64) *VarDiffController {
	if !cfg.Enabled {
		return nil
	}
	if poolDifficulty < 1 {
		poolDifficulty = 1
	}
	initial := cfg.InitialDifficulty
	if initial < 1 {
		initial = poolDifficulty
	}
	minimum := cfg.MinDifficulty
	if minimum < 1 {
		minimum = 1
	}
	maximum := cfg.MaxDifficulty
	if maximum < 1 {
		maximum = poolDifficulty
	}
	target := 30 * time.Second
	if cfg.TargetShareTime != "" {
		if parsed, err := time.ParseDuration(cfg.TargetShareTime); err == nil && parsed > 0 {
			target = parsed
		}
	}
	return NewVarDiffController(initial, minimum, maximum, target, cfg.RetargetWindow)
}

func standardStratumParams(raw json.RawMessage) ([]string, error) {
	var params []string
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, err
	}
	return params, nil
}

func validStandardStratumIdentity(login, worker string) bool {
	return util.IsValidHexAddress(login) && workerPattern.MatchString(worker)
}

func standardStratumError(code int, message string) interface{} {
	return []interface{}{code, message, nil}
}

func (cs *Session) sendStandardResponse(id json.RawMessage, result, rpcError interface{}) error {
	cs.Lock()
	defer cs.Unlock()
	return cs.enc.Encode(JSONRpcResp{
		Id:      id,
		Version: "2.0",
		Result:  result,
		Error:   rpcError,
	})
}

func (cs *Session) sendStandardNotification(method string, params interface{}) error {
	cs.Lock()
	defer cs.Unlock()
	return cs.enc.Encode(map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
}

func (s *ProxyServer) sendStandardStratumJob(cs *Session, template *BlockTemplate) error {
	if template == nil || template.Header == "" || template.Seed == "" || s.isSick() {
		return nil
	}
	cs.Lock()
	ready := cs.standardStratum && cs.subscribed && cs.authorized
	login, worker := cs.login, cs.worker
	controller := cs.varDiff
	cs.Unlock()
	if !ready {
		return nil
	}

	difficulty := s.config.Proxy.Difficulty
	if controller != nil {
		difficulty = controller.Difficulty()
	}
	difficulty = effectiveShareDifficulty(login, worker, difficulty)
	fmt.Printf("MIDNIGHT_DIFFICULTY_TRACE login=%q worker=%q effective=%d\\n", login, worker, difficulty)

	jobID := fmt.Sprintf("%x", standardStratumJobSequence.Add(1))
	cs.Lock()
	if cs.jobs == nil {
		cs.jobs = make(map[string]standardStratumJob)
	}
	cs.jobs[jobID] = standardStratumJob{
		header:     template.Header,
		seed:       template.Seed,
		height:     template.Height,
		template:   template,
		difficulty: difficulty,
	}
	for len(cs.jobs) > 64 {
		jobIDs := make([]string, 0, len(cs.jobs))
		for id := range cs.jobs {
			jobIDs = append(jobIDs, id)
		}
		delete(cs.jobs, oldestHexJobID(jobIDs))
	}
	cs.Unlock()
	if err := cs.sendStandardNotification("mining.set_difficulty", []interface{}{float64(difficulty)}); err != nil {
		return err
	}
	return cs.sendStandardNotification("mining.notify", []interface{}{
		jobID, template.Seed, template.Header, true, template.Height,
	})
}
