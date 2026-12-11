package payouts

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/etclabscore/open-etc-pool/rpc"
	"github.com/etclabscore/open-etc-pool/storage"
	"github.com/etclabscore/open-etc-pool/util"
)

const txCheckInterval = 5 * time.Second

const DefaultConfirmationDepth int64 = 12

func (c PayoutsConfig) EffectiveConfirmationDepth() int64 {
	if c.ConfirmationDepth == nil {
		return DefaultConfirmationDepth
	}
	return *c.ConfirmationDepth
}

type PayoutsConfig struct {
	Enabled           bool   `json:"enabled"`
	RequirePeers      int64  `json:"requirePeers"`
	Interval          string `json:"interval"`
	Daemon            string `json:"daemon"`
	Timeout           string `json:"timeout"`
	ConfirmationDepth *int64 `json:"confirmationDepth,omitempty"`
	Address           string `json:"address"`
	Gas               string `json:"gas"`
	GasPrice          string `json:"gasPrice"`
	AutoGas           bool   `json:"autoGas"`
	// In Shannon
	Threshold int64 `json:"threshold"`
	BgSave    bool  `json:"bgsave"`
}

func (self PayoutsConfig) GasHex() string {
	x := util.String2Big(self.Gas)
	return hexutil.EncodeBig(x)
}

func (self PayoutsConfig) GasPriceHex() string {
	x := util.String2Big(self.GasPrice)
	return hexutil.EncodeBig(x)
}

type PayoutsProcessor struct {
	config   *PayoutsConfig
	backend  *storage.RedisClient
	rpc      payerRPC
	halt     bool
	lastFail error
}

// payerRPC is the subset of *rpc.RPCClient the payouts processor uses, as an
// interface so tests can inject failures.
type payerRPC interface {
	GetBalance(address string) (*big.Int, error)
	Sign(from string, s string) (string, error)
	GetPeerCount() (int64, error)
	SendTransaction(from, to, gas, gasPrice, value string, autoGas bool) (string, error)
	GetTxReceipt(hash string) (*rpc.TxReceipt, error)
	GetBlockNumber() (uint64, error)
	GetBlockByHeight(height int64) (*rpc.GetBlockReply, error)
	GetTxCount(address, tag string) (uint64, error)
}

func NewPayoutsProcessor(cfg *PayoutsConfig, backend *storage.RedisClient) *PayoutsProcessor {
	u := &PayoutsProcessor{config: cfg, backend: backend}
	u.rpc = rpc.NewRPCClient("PayoutsProcessor", cfg.Daemon, cfg.Timeout)
	return u
}

func (u *PayoutsProcessor) Start(ctx context.Context) {
	log.Println("Starting payouts")

	if u.mustResolvePayout() {
		log.Println("Running with env RESOLVE_PAYOUT=1, now trying to resolve locked payouts")
		u.resolvePayouts()
		log.Println("Now you have to restart payouts module with RESOLVE_PAYOUT=0 for normal run")
		return
	}

	intv := util.MustParseDuration(u.config.Interval)
	timer := time.NewTimer(intv)
	log.Printf("Set payouts interval to %v", intv)

	payments := u.backend.GetPendingPayments()
	if len(payments) > 0 {
		log.Printf("Previous payout failed, you have to resolve it. List of failed payments:\n %v",
			formatPendingPayments(payments))
		return
	}

	locked, err := u.backend.IsPayoutsLocked()
	if err != nil {
		log.Println("Unable to start payouts:", err)
		return
	}
	if locked {
		log.Println("Unable to start payouts because they are locked")
		return
	}

	// Immediately process payouts after start
	u.process(ctx)
	timer.Reset(intv)

	for {
		select {
		case <-timer.C:
			u.process(ctx)
			timer.Reset(intv)
		case <-ctx.Done():
			log.Println("Stopping payouts")
			timer.Stop()
			return
		}
	}
}

func (u *PayoutsProcessor) process(ctx context.Context) {
	if u.halt {
		log.Println("Payments suspended due to last critical error:", u.lastFail)
		return
	}
	mustPay, minersPaid := 0, 0
	totalAmount := big.NewInt(0)
	stateChanged := false
	payees, err := u.backend.GetPayees()
	if err != nil {
		log.Println("Error while retrieving payees from backend:", err)
		return
	}
	for _, login := range payees {
		amount, err := u.backend.GetBalance(login)
		if err != nil {
			log.Printf("Unable to read balance for %s; skipping payout: %v", login, err)
			continue
		}
		amountInShannon := big.NewInt(amount)
		amountInWei := new(big.Int).Mul(amountInShannon, util.Shannon)
		if !u.reachedThreshold(amountInShannon) {
			continue
		}
		mustPay++
		if !u.checkPeers() || !u.isUnlockedAccount() {
			break
		}
		poolBalance, err := u.rpc.GetBalance(u.config.Address)
		if err != nil {
			log.Printf("Unable to get pool balance from node: %v", err)
			break
		}
		if poolBalance.Cmp(amountInWei) < 0 {
			log.Printf("Insufficient pool balance: need %s Wei, have %s Wei", amountInWei, poolBalance)
			break
		}
		nonce, err := u.rpc.GetTxCount(u.config.Address, "pending")
		if err != nil {
			log.Printf("Unable to read pool account nonce: %v", err)
			break
		}
		if err = u.backend.LockPayouts(login, amount); err != nil {
			log.Printf("Failed to lock payment for %s: %v", login, err)
			u.halt, u.lastFail = true, err
			break
		}
		if err = u.backend.UpdateBalance(login, amount); err != nil {
			log.Printf("Failed to debit balance for %s: %v", login, err)
			u.halt, u.lastFail = true, err
			break
		}
		stateChanged = true
		if err = u.backend.SetPendingPaymentNonce(login, amount, nonce); err != nil {
			log.Printf("Failed to record payout nonce for %s: %v", login, err)
			u.halt, u.lastFail = true, err
			break
		}
		txHash, err := u.rpc.SendTransaction(u.config.Address, login, u.config.GasHex(),
			u.config.GasPriceHex(), hexutil.EncodeBig(amountInWei), u.config.AutoGas)
		if err != nil {
			log.Printf("Ambiguous broadcast outcome for %s: %v; retaining debit and lock", login, err)
			u.halt, u.lastFail = true, err
			break
		}
		if err = u.backend.SetPendingPaymentTx(login, amount, txHash); err != nil {
			log.Printf("Cannot record pending tx %s for %s: %v; retaining lock", txHash, login, err)
			u.halt, u.lastFail = true, err
			break
		}
		for {
			select {
			case <-ctx.Done():
				log.Printf("Shutdown while payout %s remains pending; retaining its lock for recovery", txHash)
				return
			case <-time.After(txCheckInterval):
			}
			outcome, finalized, checkErr := u.finalizedPayoutOutcome(txHash)
			if checkErr != nil {
				log.Printf("Cannot verify finality for %s: %v; keeping payout pending", txHash, checkErr)
				continue
			}
			if !finalized {
				log.Printf("Payout %s is not yet canonical and 12-confirmation final; keeping it pending", txHash)
				continue
			}
			switch outcome {
			case rpc.TxReceiptSucceeded:
				if err := u.backend.WritePayment(login, txHash, amount); err != nil {
					u.halt, u.lastFail = true, err
					log.Printf("Failed to record finalized payment for %s: %v", login, err)
					break
				}
				minersPaid++
				totalAmount.Add(totalAmount, big.NewInt(amount))
				log.Printf("Recorded finalized payment of %v Shannon to %s, tx %s", amount, login, txHash)
			case rpc.TxReceiptFailed:
				if err := u.backend.RollbackBalance(login, amount); err != nil {
					u.halt, u.lastFail = true, err
					log.Printf("Failed to restore balance for %s: %v", login, err)
					break
				}
				log.Printf("Restored %v Shannon to %s after canonical failed tx %s", amount, login, txHash)
			default:
				log.Printf("Unknown receipt outcome for %s; keeping payout pending", txHash)
				continue
			}
			break
		}
		if u.halt {
			break
		}
	}
	if mustPay > 0 {
		log.Printf("Finalized %v payouts out of %v eligible payees; total %v Shannon", minersPaid, mustPay, totalAmount)
	} else {
		log.Println("No payees that have reached payout threshold")
	}
	if stateChanged && u.config.BgSave {
		u.bgSave()
	}
}
func (self PayoutsProcessor) isUnlockedAccount() bool {
	_, err := self.rpc.Sign(self.config.Address, "0x0")
	if err != nil {
		log.Println("Unable to process payouts:", err)
		return false
	}
	return true
}

func (self PayoutsProcessor) checkPeers() bool {
	n, err := self.rpc.GetPeerCount()
	if err != nil {
		log.Println("Unable to start payouts, failed to retrieve number of peers from node:", err)
		return false
	}
	if n < self.config.RequirePeers {
		log.Println("Unable to start payouts, number of peers on a node is less than required", self.config.RequirePeers)
		return false
	}
	return true
}

func (self PayoutsProcessor) reachedThreshold(amount *big.Int) bool {
	return big.NewInt(self.config.Threshold).Cmp(amount) < 0
}

func formatPendingPayments(list []*storage.PendingPayment) string {
	var s string
	for _, v := range list {
		s += fmt.Sprintf("\tAddress: %s, Amount: %v Shannon, %v\n", v.Address, v.Amount, time.Unix(v.Timestamp, 0))
	}
	return s
}

func (self PayoutsProcessor) bgSave() {
	result, err := self.backend.BgSave()
	if err != nil {
		log.Println("Failed to perform BGSAVE on backend:", err)
		return
	}
	log.Println("Saving backend state to disk:", result)
}

func (self PayoutsProcessor) resolvePayouts() {
	payments := self.backend.GetPendingPayments()
	if len(payments) > 0 {
		log.Printf("Resolving %v pending payment(s):\n%s", len(payments), formatPendingPayments(payments))
		for _, payment := range payments {
			txHash, err := self.backend.GetPendingPaymentTx(payment.Address, payment.Amount)
			if err != nil {
				log.Printf("Cannot read pending tx for %s; leaving payout locked: %v", payment.Address, err)
				return
			}
			if txHash == "" {
				log.Printf("Pending payout for %s has no tx hash; outcome ambiguous, leaving it locked", payment.Address)
				return
			}
			outcome, finalized, err := self.finalizedPayoutOutcome(txHash)
			if err != nil {
				log.Printf("Cannot verify payout %s for %s; leaving pending: %v", txHash, payment.Address, err)
				return
			}
			if !finalized {
				log.Printf("Payout %s for %s is not canonically finalized; leaving pending", txHash, payment.Address)
				return
			}
			switch outcome {
			case rpc.TxReceiptSucceeded:
				if err := self.backend.WritePayment(payment.Address, txHash, payment.Amount); err != nil {
					log.Printf("Cannot record finalized payment for %s: %v", payment.Address, err)
					return
				}
			case rpc.TxReceiptFailed:
				if err := self.backend.RollbackBalance(payment.Address, payment.Amount); err != nil {
					log.Printf("Cannot restore balance for %s: %v", payment.Address, err)
					return
				}
			default:
				log.Printf("Unknown outcome for %s; leaving payout pending", txHash)
				return
			}
		}
	} else {
		log.Println("No pending payments to resolve")
	}
	if err := self.backend.UnlockPayouts(); err != nil {
		log.Println("Failed to unlock payouts:", err)
		return
	}
	if self.config.BgSave {
		self.bgSave()
	}
	log.Println("Payouts unlocked")
}
func (self PayoutsProcessor) reconcileByNonce(v *storage.PendingPayment, nonce uint64, txHash string) (bool, error) {
	// A consumed nonce alone never proves that a payout succeeded or failed.
	_ = nonce
	if txHash == "" {
		return false, nil
	}
	outcome, finalized, err := self.finalizedPayoutOutcome(txHash)
	if err != nil || !finalized {
		return false, err
	}
	switch outcome {
	case rpc.TxReceiptSucceeded:
		if err := self.backend.WritePayment(v.Address, txHash, v.Amount); err != nil {
			return false, err
		}
		return true, nil
	case rpc.TxReceiptFailed:
		if err := self.backend.RollbackBalance(v.Address, v.Amount); err != nil {
			return false, err
		}
		return true, nil
	default:
		return false, nil
	}
}
func (self PayoutsProcessor) txReverted(txHash string) bool {
	outcome, finalized, err := self.finalizedPayoutOutcome(txHash)
	return err == nil && finalized && outcome == rpc.TxReceiptFailed
}
func (self PayoutsProcessor) finalizedPayoutOutcome(txHash string) (rpc.TxReceiptOutcome, bool, error) {
	if txHash == "" {
		return rpc.TxReceiptUnknown, false, nil
	}
	receipt, err := self.rpc.GetTxReceipt(txHash)
	if err != nil {
		return rpc.TxReceiptUnknown, false, err
	}
	if receipt == nil || !strings.EqualFold(strings.TrimSpace(receipt.TxHash), strings.TrimSpace(txHash)) {
		return rpc.TxReceiptUnknown, false, nil
	}
	outcome := receipt.Outcome()
	if outcome == rpc.TxReceiptUnknown {
		return rpc.TxReceiptUnknown, false, nil
	}
	height, err := hexutil.DecodeUint64(receipt.BlockNumber)
	if err != nil {
		return rpc.TxReceiptUnknown, false, fmt.Errorf("invalid receipt block number %q: %w", receipt.BlockNumber, err)
	}
	head, err := self.rpc.GetBlockNumber()
	if err != nil {
		return rpc.TxReceiptUnknown, false, err
	}
	if height > head {
		return rpc.TxReceiptUnknown, false, nil
	}
	canonical, err := self.rpc.GetBlockByHeight(int64(height))
	if err != nil {
		return rpc.TxReceiptUnknown, false, err
	}
	if canonical == nil {
		return rpc.TxReceiptUnknown, false, nil
	}
	canonicalHeight, err := hexutil.DecodeUint64(canonical.Number)
	if err != nil {
		return rpc.TxReceiptUnknown, false, fmt.Errorf("invalid canonical block number %q: %w", canonical.Number, err)
	}
	if canonicalHeight != height || canonical.Hash == "" ||
		!strings.EqualFold(strings.TrimSpace(canonical.Hash), strings.TrimSpace(receipt.BlockHash)) {
		return rpc.TxReceiptUnknown, false, nil
	}
	depth := self.config.EffectiveConfirmationDepth()
	if depth < 1 {
		depth = DefaultConfirmationDepth
	}
	if head-height+1 < uint64(depth) {
		return rpc.TxReceiptUnknown, false, nil
	}
	return outcome, true, nil
}

func (self PayoutsProcessor) mustResolvePayout() bool {
	v, _ := strconv.ParseBool(os.Getenv("RESOLVE_PAYOUT"))
	return v
}
