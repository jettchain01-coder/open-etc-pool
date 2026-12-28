package miner

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/etclabscore/go-etchash"
	"github.com/ethereum/go-ethereum/common"
)

const minerNonceBytes = 5

type Message struct {
	ID     *int              `json:"id"`
	Method string            `json:"method"`
	Params []json.RawMessage `json:"params"`
	Result json.RawMessage   `json:"result"`
	Error  json.RawMessage   `json:"error"`
}

type Client struct {
	conn    net.Conn
	writeMu sync.Mutex
	mu      sync.Mutex
	nextID  int
	pending map[int]chan Message
	notify  chan Message
	done    chan struct{}
}

func newClient(conn net.Conn) *Client {
	c := &Client{
		conn:    conn,
		pending: make(map[int]chan Message),
		notify:  make(chan Message, 32),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *Client) readLoop() {
	defer func() {
		close(c.done)
		close(c.notify)
	}()
	scanner := bufio.NewScanner(c.conn)
	scanner.Buffer(make([]byte, 4096), 2*1024*1024)

	for scanner.Scan() {
		var m Message
		if err := json.Unmarshal(scanner.Bytes(), &m); err != nil {
			log.Printf("Invalid Stratum message: %v", err)
			continue
		}

		if m.ID != nil {
			c.mu.Lock()
			ch := c.pending[*m.ID]
			delete(c.pending, *m.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- m
			}
			continue
		}

		select {
		case c.notify <- m:
		default:
			log.Printf("Notification queue full")
		}
	}

	log.Printf("Stratum connection closed: %v", scanner.Err())
}

func (c *Client) request(method string, params interface{}) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan Message, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	payload, err := json.Marshal(map[string]interface{}{
		"id": id, "method": method, "params": params,
	})
	if err != nil {
		return nil, err
	}

	c.writeMu.Lock()
	_, err = c.conn.Write(append(payload, '\n'))
	c.writeMu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}

	select {
	case response := <-ch:
		if len(response.Error) != 0 && string(response.Error) != "null" {
			return nil, fmt.Errorf("%s returned error: %s", method, response.Error)
		}
		return response.Result, nil
	case <-c.done:
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s interrupted: connection closed", method)
	case <-time.After(30 * time.Second):
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s timed out", method)
	}
}

type RPCResult struct {
	Result json.RawMessage `json:"result"`
	Error  interface{}     `json:"error"`
}

func rpcCall(url, method string) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0", "id": 1, "method": method, "params": []interface{}{},
	})
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var result RPCResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	if result.Error != nil {
		return nil, fmt.Errorf("RPC %s: %v", method, result.Error)
	}
	return result.Result, nil
}

func liveHeight(rpcURL, header, seed string) (uint64, error) {
	workRaw, err := rpcCall(rpcURL, "eth_getWork")
	if err != nil {
		return 0, err
	}

	var work []string
	if err := json.Unmarshal(workRaw, &work); err != nil || len(work) < 2 {
		return 0, errors.New("invalid eth_getWork response")
	}

	if !strings.EqualFold(work[0], header) ||
		!strings.EqualFold(work[1], seed) {
		return 0, errors.New("Stratum job does not match current Core-Geth work")
	}

	heightRaw, err := rpcCall(rpcURL, "eth_blockNumber")
	if err != nil {
		return 0, err
	}
	var heightHex string
	if err := json.Unmarshal(heightRaw, &heightHex); err != nil {
		return 0, err
	}
	height, err := strconv.ParseUint(strings.TrimPrefix(heightHex, "0x"), 16, 64)
	if err != nil {
		return 0, err
	}
	return height + 1, nil
}

type Job struct {
	id     string
	header common.Hash
	seed   string
	height uint64
	diff   *big.Int
}

func maxTarget(difficulty *big.Int) *big.Int {
	max := new(big.Int).Lsh(big.NewInt(1), 256)
	max.Sub(max, big.NewInt(1))
	return max.Div(max, difficulty)
}

func randomNonce() uint64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 1
	}
	return new(big.Int).SetBytes(b[:]).Uint64() & ((uint64(1) << 40) - 1)
}

func mine(ctx context.Context, verifier *etchash.Etchash, job Job,
	extra string, client *Client, identity string) {
	ctx, thermalCancel := startCPUThermalGuard(ctx)
	defer thermalCancel()

	if len(extra) != 6 {
		log.Printf("Expected 3-byte extranonce, received %q", extra)
		return
	}
	prefixBytes, err := hex.DecodeString(extra)
	if err != nil || len(prefixBytes) != 3 {
		log.Printf("Invalid extranonce: %q", extra)
		return
	}
	prefix := new(big.Int).SetBytes(prefixBytes).Uint64() << 40
	target := maxTarget(job.diff)
	suffix := randomNonce()

	log.Printf("Mining job %s at height %d, difficulty %s",
		job.id, job.height, job.diff.String())

	var hashes uint64
	start := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		fullNonce := prefix | suffix
		_, result := verifier.Compute(job.height, job.header, fullNonce)

		if result.Big().Cmp(target) <= 0 {
			minerNonce := fmt.Sprintf("%010x", suffix)
			log.Printf("SHARE FOUND: nonce=%s result=%s",
				minerNonce, result.Hex())

			submitted, err := client.request("mining.submit",
				[]string{identity, job.id, minerNonce})
			if err != nil {
				log.Printf("Share submission failed: %v", err)
			} else {
				var accepted bool
				if err := json.Unmarshal(submitted, &accepted); err != nil {
					log.Printf("Invalid share submission response: %s", string(submitted))
				} else if accepted {
					log.Printf("SHARE ACCEPTED by MIDNIGHT POOL: nonce=%s job=%s", minerNonce, job.id)
				} else {
					log.Printf("SHARE REJECTED by MIDNIGHT POOL: nonce=%s job=%s", minerNonce, job.id)
				}
			}
		}

		suffix = (suffix + 1) & ((uint64(1) << 40) - 1)
		hashes++
		if hashes%1000 == 0 {
			pause := time.Duration(cpuMinerThermalPause.Load())
			if pause > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(pause):
				}
			}
		}

		if hashes%1000 == 0 {
			elapsed := time.Since(start).Seconds()
			if elapsed > 0 {
				log.Printf("CPU search rate: %.2f H/s", float64(hashes)/elapsed)
			}
		}
	}
}

func waitForMinerReconnect(ctx context.Context) bool {
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func main() {
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := Config{
		Host:     os.Getenv("MIDNIGHT_STRATUM_HOST"),
		Port:     os.Getenv("MIDNIGHT_STRATUM_PORT"),
		Wallet:   os.Getenv("MIDNIGHT_WALLET"),
		Password: os.Getenv("MIDNIGHT_PASSWORD"),
	}

	engine := NewEngine()
	if err := engine.Start(cfg); err != nil {
		log.Fatal(err)
	}

	<-rootCtx.Done()
	if err := engine.Stop(); err != nil {
		log.Printf("Miner shutdown: %v", err)
	}
}

func (e *Engine) run(rootCtx context.Context, cfg Config) {
	host := cfg.Host
	port := cfg.Port
	identity := cfg.Wallet
	password := cfg.Password

	var difficulty atomic.Int64
	var activeCancel context.CancelFunc
	var activeDone chan struct{}

reconnect:
	updateMinerState("connecting")
	if rootCtx.Err() != nil {
		return
	}
	difficulty.Store(0)
	activeCancel = nil
	activeDone = nil
	dialer := net.Dialer{Timeout: 15 * time.Second}
	conn, err := dialer.DialContext(rootCtx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		log.Printf("Stratum dial failed: %v; retrying", err)
		if !waitForMinerReconnect(rootCtx) {
			return
		}
		goto reconnect
	}

	client := newClient(conn)
	go func() {
		select {
		case <-rootCtx.Done():
			_ = conn.Close()
		case <-client.done:
		}
	}()

	subscription, err := client.request("mining.subscribe", []interface{}{})
	if err != nil {
		conn.Close()
		log.Printf("Stratum request failed: %v; retrying", err)
		if !waitForMinerReconnect(rootCtx) {
			return
		}
		goto reconnect
	}

	var subscribeResult []json.RawMessage
	if err := json.Unmarshal(subscription, &subscribeResult); err != nil || len(subscribeResult) < 2 {
		conn.Close()
		log.Printf("Invalid subscription response; retrying")
		if !waitForMinerReconnect(rootCtx) {
			return
		}
		goto reconnect
	}
	var extra string
	if err := json.Unmarshal(subscribeResult[1], &extra); err != nil {
		conn.Close()
		log.Printf("Stratum request failed: %v; retrying", err)
		if !waitForMinerReconnect(rootCtx) {
			return
		}
		goto reconnect
	}
	extra = strings.TrimPrefix(strings.ToLower(extra), "0x")
	log.Printf("Subscribed. Server extranonce: %s", extra)

	authorized, err := client.request("mining.authorize",
		[]string{identity, password})
	if err != nil {
		conn.Close()
		log.Printf("Stratum request failed: %v; retrying", err)
		if !waitForMinerReconnect(rootCtx) {
			return
		}
		goto reconnect
	}
	var accepted bool
	if err := json.Unmarshal(authorized, &accepted); err != nil || !accepted {
		conn.Close()
		log.Printf("Stratum authorization rejected; retrying")
		if !waitForMinerReconnect(rootCtx) {
			return
		}
		goto reconnect
	}
	log.Printf("Stratum authorization accepted")
	updateMinerState("authorized")

	var verifier = etchash.New(
		func() *uint64 { v := uint64(11700000); return &v }(), nil,
	)

	log.Printf("Waiting for live Stratum jobs")
	var pendingJob []json.RawMessage

	for message := range client.notify {
		switch message.Method {
		case "mining.set_difficulty":
			if len(message.Params) == 0 {
				continue
			}
			var d int64
			if err := json.Unmarshal(message.Params[0], &d); err != nil || d <= 0 {
				log.Printf("Invalid share difficulty")
				continue
			}
			difficulty.Store(d)
			log.Printf("Share difficulty: %d", d)
			if len(pendingJob) == 0 {
				continue
			}
			message.Params = pendingJob
			pendingJob = nil
			fallthrough

		case "mining.notify":
			if len(message.Params) < 5 {
				continue
			}
			var values []string
			for _, p := range message.Params[:3] {
				var value string
				if json.Unmarshal(p, &value) != nil {
					values = nil
					break
				}
				values = append(values, value)
			}
			if len(values) != 3 {
				continue
			}

			d := difficulty.Load()
			if d <= 0 {
				pendingJob = append([]json.RawMessage(nil), message.Params...)
				log.Printf("Job received; waiting for fresh difficulty")
				continue
			}

			header := common.HexToHash(values[2])
			var height uint64
			if err := json.Unmarshal(message.Params[4], &height); err != nil || height == 0 {
				log.Printf("Invalid Stratum job height")
				continue
			}

			if activeCancel != nil {
				activeCancel()
				<-activeDone
			}
			ctx, cancel := context.WithCancel(rootCtx)
			activeCancel = cancel
			activeDone = make(chan struct{})
			done := activeDone
			job := Job{
				id: values[0], seed: values[1], header: header,
				height: height, diff: big.NewInt(d),
			}
			updateMinerJob(job.height)
			updateMinerState("mining")
			go func() {
				defer func() { log.Printf("MINING WORKERS STOPPED: job=%s", job.id); close(done) }()
				mineWithWorkers(ctx, verifier, job, extra, client, identity)
			}()
		}
	}
	if activeCancel != nil {
		activeCancel()
		<-activeDone
	}

	updateMinerState("reconnecting")
	conn.Close()
	log.Printf("Stratum session closed; reconnecting in 3s")
	if !waitForMinerReconnect(rootCtx) {
		return
	}
	goto reconnect

}
