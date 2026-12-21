package rpc

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/etclabscore/open-etc-pool/util"
)

type RPCClient struct {
	sync.RWMutex
	Url         string
	Name        string
	sick        bool
	sickRate    int
	successRate int
	client      *http.Client
}

type GetBlockReply struct {
	Number       string   `json:"number"`
	Hash         string   `json:"hash"`
	ParentHash   string   `json:"parentHash"`
	MixHash      string   `json:"mixHash"`
	Nonce        string   `json:"nonce"`
	Miner        string   `json:"miner"`
	Difficulty   string   `json:"difficulty"`
	GasLimit     string   `json:"gasLimit"`
	GasUsed      string   `json:"gasUsed"`
	Transactions []Tx     `json:"transactions"`
	Uncles       []string `json:"uncles"`
	// https://github.com/ethereum/EIPs/issues/95
	SealFields []string `json:"sealFields"`
}

type GetBlockReplyPart struct {
	Number     string `json:"number"`
	Difficulty string `json:"difficulty"`
}

const receiptStatusSuccessful = "0x1"

type TxReceipt struct {
	TxHash      string `json:"transactionHash"`
	GasUsed     string `json:"gasUsed"`
	BlockHash   string `json:"blockHash"`
	BlockNumber string `json:"blockNumber"`
	Status      string `json:"status"`
}

func (r *TxReceipt) Confirmed() bool {
	return len(r.BlockHash) > 0
}

// Use with previous method
func (r *TxReceipt) Successful() bool {
	if len(r.Status) > 0 {
		return r.Status == receiptStatusSuccessful
	}
	return true
}

type Tx struct {
	Gas      string `json:"gas"`
	GasPrice string `json:"gasPrice"`
	Hash     string `json:"hash"`
}

type JSONRpcResp struct {
	Id     *json.RawMessage       `json:"id"`
	Result *json.RawMessage       `json:"result"`
	Error  map[string]interface{} `json:"error"`
}

func NewRPCClient(name, url, timeout string) *RPCClient {
	rpcClient := &RPCClient{Name: name, Url: url}
	timeoutIntv := util.MustParseDuration(timeout)
	rpcClient.client = &http.Client{
		Timeout: timeoutIntv,
	}
	return rpcClient
}

func (r *RPCClient) GetWork() ([]string, error) {
	rpcResp, err := r.doPost(r.Url, "eth_getWork", []string{})
	if err != nil {
		return nil, err
	}
	if rpcResp.Result == nil {
		return nil, errors.New("eth_getWork returned no result")
	}
	var reply []string
	if err := json.Unmarshal(*rpcResp.Result, &reply); err != nil {
		r.markSick()
		return nil, fmt.Errorf("invalid eth_getWork response: %w", err)
	}
	if len(reply) < 3 {
		r.markSick()
		return nil, errors.New("eth_getWork returned fewer than three work fields")
	}
	for i, field := range reply[:3] {
		if len(field) != 66 || !strings.HasPrefix(field, "0x") {
			r.markSick()
			return nil, fmt.Errorf("eth_getWork field %d must be a 32-byte 0x-prefixed hash", i)
		}
		decoded, err := hexutil.Decode(field)
		if err != nil || len(decoded) != 32 {
			r.markSick()
			return nil, fmt.Errorf("eth_getWork field %d is not a valid 32-byte hexadecimal value", i)
		}
	}
	return reply, nil
}

func (r *RPCClient) GetBlockNumber() (uint64, error) {
	rpcResp, err := r.doPost(r.Url, "eth_blockNumber", []interface{}{})
	if err != nil {
		return 0, err
	}
	if rpcResp.Result == nil {
		return 0, errors.New("eth_blockNumber returned no result")
	}

	var reply string
	if err := json.Unmarshal(*rpcResp.Result, &reply); err != nil {
		return 0, fmt.Errorf("invalid eth_blockNumber response: %w", err)
	}
	if !strings.HasPrefix(reply, "0x") || len(reply) <= 2 {
		return 0, fmt.Errorf("invalid eth_blockNumber quantity: %q", reply)
	}

	height, err := strconv.ParseUint(strings.TrimPrefix(reply, "0x"), 16, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid eth_blockNumber quantity %q: %w", reply, err)
	}
	return height, nil
}

func (r *RPCClient) GetPendingBlock() (*GetBlockReplyPart, error) {
	rpcResp, err := r.doPost(r.Url, "eth_getBlockByNumber", []interface{}{"pending", false})
	if err != nil {
		return nil, err
	}
	if rpcResp.Result != nil {
		var reply *GetBlockReplyPart
		err = json.Unmarshal(*rpcResp.Result, &reply)
		return reply, err
	}
	return nil, errors.New("eth_getBlockByNumber returned no pending block")
}

func (r *RPCClient) GetBlockByHeight(height int64) (*GetBlockReply, error) {
	params := []interface{}{fmt.Sprintf("0x%x", height), true}
	return r.getBlockBy("eth_getBlockByNumber", params)
}

func (r *RPCClient) GetBlockByHash(hash string) (*GetBlockReply, error) {
	params := []interface{}{hash, true}
	return r.getBlockBy("eth_getBlockByHash", params)
}

func (r *RPCClient) GetUncleByBlockNumberAndIndex(height int64, index int) (*GetBlockReply, error) {
	params := []interface{}{fmt.Sprintf("0x%x", height), fmt.Sprintf("0x%x", index)}
	return r.getBlockBy("eth_getUncleByBlockNumberAndIndex", params)
}

func (r *RPCClient) getBlockBy(method string, params []interface{}) (*GetBlockReply, error) {
	rpcResp, err := r.doPost(r.Url, method, params)
	if err != nil {
		return nil, err
	}
	if rpcResp.Result != nil {
		var reply *GetBlockReply
		err = json.Unmarshal(*rpcResp.Result, &reply)
		return reply, err
	}
	return nil, nil
}

func (r *RPCClient) GetTxReceipt(hash string) (*TxReceipt, error) {
	rpcResp, err := r.doPost(r.Url, "eth_getTransactionReceipt", []string{hash})
	if err != nil {
		return nil, err
	}
	if rpcResp.Result != nil {
		var reply *TxReceipt
		err = json.Unmarshal(*rpcResp.Result, &reply)
		return reply, err
	}
	return nil, nil
}

func (r *RPCClient) SubmitBlock(params []string) (bool, error) {
	rpcResp, err := r.doPost(r.Url, "eth_submitWork", params)
	if err != nil {
		return false, err
	}
	if rpcResp.Result == nil {
		return false, errors.New("eth_submitWork returned no result")
	}
	var reply bool
	err = json.Unmarshal(*rpcResp.Result, &reply)
	return reply, err
}

func (r *RPCClient) GetBalance(address string) (*big.Int, error) {
	rpcResp, err := r.doPost(r.Url, "eth_getBalance", []string{address, "latest"})
	if err != nil {
		return nil, err
	}
	if rpcResp.Result == nil {
		return nil, errors.New("eth_getBalance returned no result")
	}
	var reply string
	err = json.Unmarshal(*rpcResp.Result, &reply)
	if err != nil {
		return nil, err
	}
	return util.String2Big(reply), err
}

func (r *RPCClient) Sign(from string, s string) (string, error) {
	hash := sha256.Sum256([]byte(s))
	rpcResp, err := r.doPost(r.Url, "eth_sign", []string{from, hexutil.Encode(hash[:])})
	var reply string
	if err != nil {
		return reply, err
	}
	if rpcResp.Result == nil {
		return reply, errors.New("eth_sign returned no result")
	}
	err = json.Unmarshal(*rpcResp.Result, &reply)
	if err != nil {
		return reply, err
	}
	if util.IsZeroHash(reply) {
		err = errors.New("Can't sign message, perhaps account is locked")
	}
	return reply, err
}

// GetTxCount returns the transaction count (next nonce) of an address at the
// given block tag ("latest" or "pending"). The payer uses it to reconcile a
// crashed payout against the chain.
func (r *RPCClient) GetTxCount(address, tag string) (uint64, error) {
	rpcResp, err := r.doPost(r.Url, "eth_getTransactionCount", []string{address, tag})
	if err != nil {
		return 0, err
	}
	if rpcResp.Result == nil {
		return 0, errors.New("eth_getTransactionCount returned no result")
	}
	var reply string
	if err := json.Unmarshal(*rpcResp.Result, &reply); err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimPrefix(reply, "0x"), 16, 64)
}

func (r *RPCClient) GetPeerCount() (int64, error) {
	rpcResp, err := r.doPost(r.Url, "net_peerCount", nil)
	if err != nil {
		return 0, err
	}
	if rpcResp.Result == nil {
		return 0, errors.New("net_peerCount returned no result")
	}
	var reply string
	err = json.Unmarshal(*rpcResp.Result, &reply)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.Replace(reply, "0x", "", -1), 16, 64)
}

func (r *RPCClient) SendTransaction(from, to, gas, gasPrice, value string, autoGas bool) (string, error) {
	params := map[string]string{
		"from":  from,
		"to":    to,
		"value": value,
	}
	if !autoGas {
		params["gas"] = gas
		params["gasPrice"] = gasPrice
	}
	rpcResp, err := r.doPost(r.Url, "eth_sendTransaction", []interface{}{params})
	var reply string
	if err != nil {
		return reply, err
	}
	if rpcResp.Result == nil {
		return reply, errors.New("eth_sendTransaction returned no result")
	}
	err = json.Unmarshal(*rpcResp.Result, &reply)
	if err != nil {
		return reply, err
	}
	/* There is an inconsistence in a "standard". Geth returns error if it can't unlock signer account,
	 * but Parity returns zero hash 0x000... if it can't send tx, so we must handle this case.
	 * https://github.com/ethereum/wiki/wiki/JSON-RPC#returns-22
	 */
	if util.IsZeroHash(reply) {
		err = errors.New("transaction is not yet available")
	}
	return reply, err
}

func (r *RPCClient) doPost(url string, method string, params interface{}) (*JSONRpcResp, error) {
	jsonReq := map[string]interface{}{"jsonrpc": "2.0", "method": method, "params": params, "id": 0}
	data, _ := json.Marshal(jsonReq)

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(data))
	if err != nil {
		r.markSick()
		return nil, err
	}
	req.Header.Set("Content-Length", strconv.Itoa(len(data)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := r.client.Do(req)
	if err != nil {
		r.markSick()
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		r.markSick()
		return nil, fmt.Errorf("RPC HTTP status: %s", resp.Status)
	}

	var rpcResp *JSONRpcResp
	err = json.NewDecoder(resp.Body).Decode(&rpcResp)
	if err != nil {
		r.markSick()
		return nil, err
	}
	// A whole-body JSON null decodes without error but leaves rpcResp nil, so
	// guard before dereferencing it (a bad/hostile node must not panic the pool).
	if rpcResp == nil {
		r.markSick()
		return nil, errors.New("empty rpc response")
	}
	if rpcResp.Id == nil || string(bytes.TrimSpace(*rpcResp.Id)) != "0" {
		r.markSick()
		return nil, fmt.Errorf("invalid JSON-RPC response ID: expected 0")
	}
	if rpcResp.Error != nil {
		r.markSick()
		if msg, ok := rpcResp.Error["message"].(string); ok {
			return nil, errors.New(msg)
		}
		return nil, fmt.Errorf("rpc error: %v", rpcResp.Error)
	}
	return rpcResp, err
}

func (r *RPCClient) Check() bool {
	work, err := r.GetWork()
	if err != nil || len(work) < 3 {
		r.markSick()
		return false
	}

	pending, err := r.GetPendingBlock()
	if err != nil || pending == nil || pending.Number == "" || pending.Difficulty == "" {
		r.markSick()
		return false
	}

	height, err := strconv.ParseUint(strings.TrimPrefix(pending.Number, "0x"), 16, 64)
	if err != nil || height == 0 {
		r.markSick()
		return false
	}

	difficulty, ok := new(big.Int).SetString(strings.TrimPrefix(pending.Difficulty, "0x"), 16)
	if !ok || difficulty.Sign() <= 0 {
		r.markSick()
		return false
	}

	r.markAlive()
	return !r.Sick()
}

func (r *RPCClient) Sick() bool {
	r.RLock()
	defer r.RUnlock()
	return r.sick
}

func (r *RPCClient) markSick() {
	r.Lock()
	r.sickRate++
	r.successRate = 0
	if r.sickRate >= 5 {
		r.sick = true
	}
	r.Unlock()
}

func (r *RPCClient) markAlive() {
	r.Lock()
	r.successRate++
	if r.successRate >= 5 {
		r.sick = false
		r.sickRate = 0
		r.successRate = 0
	}
	r.Unlock()
}

// GetChainID returns the numeric chain ID reported by the upstream node.
func (r *RPCClient) GetChainID() (uint64, error) {
	resp, err := r.doPost(r.Url, "eth_chainId", []string{})
	if err != nil {
		return 0, fmt.Errorf("eth_chainId request failed: %w", err)
	}
	if resp.Result == nil {
		return 0, errors.New("eth_chainId returned no result")
	}

	var value string
	if err := json.Unmarshal(*resp.Result, &value); err != nil {
		return 0, fmt.Errorf("invalid eth_chainId result: %w", err)
	}
	if !strings.HasPrefix(value, "0x") {
		return 0, fmt.Errorf("invalid chain ID format: %q", value)
	}

	id, err := strconv.ParseUint(strings.TrimPrefix(value, "0x"), 16, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid chain ID %q: %w", value, err)
	}
	return id, nil
}

// VerifyNetwork rejects an RPC endpoint that belongs to a different network.
func (r *RPCClient) VerifyNetwork(network string) error {
	var expected uint64

	switch strings.ToLower(strings.TrimSpace(network)) {
	case "classic":
		expected = 61
	case "mordor":
		expected = 63
	default:
		return fmt.Errorf("unsupported network %q: expected classic or mordor", network)
	}

	actual, err := r.GetChainID()
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf(
			"wrong network: endpoint %s reports chain ID %d, expected %d for %s",
			r.Name, actual, expected, network,
		)
	}
	return nil
}

// IsTransportError reports whether an RPC request failed because the
// endpoint could not be reached or the network request timed out.
func IsTransportError(err error) bool {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return false
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

// TxReceiptOutcome distinguishes verified transaction results from uncertainty.
type TxReceiptOutcome uint8

const (
	TxReceiptUnknown TxReceiptOutcome = iota
	TxReceiptSucceeded
	TxReceiptFailed
)

// Outcome requires a complete mined receipt and an explicit status.
// Missing fields or an unrecognized status are never treated as success.
func (r *TxReceipt) Outcome() TxReceiptOutcome {
	if r == nil || strings.TrimSpace(r.TxHash) == "" ||
		strings.TrimSpace(r.BlockHash) == "" ||
		strings.TrimSpace(r.BlockNumber) == "" {
		return TxReceiptUnknown
	}

	switch strings.ToLower(strings.TrimSpace(r.Status)) {
	case "0x1":
		return TxReceiptSucceeded
	case "0x0":
		return TxReceiptFailed
	default:
		return TxReceiptUnknown
	}
}
