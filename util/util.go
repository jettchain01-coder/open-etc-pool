package util

import (
	"math/big"
	"regexp"
	"strconv"
	"time"

	"errors"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/common/math"
)

var Ether = math.BigPow(10, 18)
var Shannon = math.BigPow(10, 9)

var pow256 = math.BigPow(2, 256)
var addressPattern = regexp.MustCompile("^0x[0-9a-fA-F]{40}$")
var zeroHash = regexp.MustCompile("^0?x?0+$")

func IsValidHexAddress(s string) bool {
	if IsZeroHash(s) || !addressPattern.MatchString(s) {
		return false
	}
	return true
}

func IsZeroHash(s string) bool {
	return zeroHash.MatchString(s)
}

func MakeTimestamp() int64 {
	return time.Now().UnixNano() / int64(time.Millisecond)
}

func DifficultyToHashrate(difficulty, seconds int64) int64 {
	if difficulty <= 0 || seconds <= 0 {
		return 0
	}

	return difficulty / seconds
}

func GetTargetHex(diff int64) string {
	difficulty := big.NewInt(diff)
	diff1 := new(big.Int).Div(pow256, difficulty)
	return string(hexutil.Encode(diff1.Bytes()))
}

func TargetHexToDiffChecked(targetHex string) (*big.Int, error) {
	targetBytes, err := hexutil.Decode(targetHex)
	if err != nil {
		return nil, err
	}
	if len(targetBytes) > 32 {
		return nil, errors.New("target exceeds 256 bits")
	}

	target := new(big.Int).SetBytes(targetBytes)
	if target.Sign() <= 0 {
		return nil, errors.New("target must be greater than zero")
	}

	difficulty := new(big.Int).Div(new(big.Int).Set(pow256), target)
	return difficulty, nil
}

func TargetHexToDiff(targetHex string) *big.Int {
	difficulty, err := TargetHexToDiffChecked(targetHex)
	if err != nil {
		return nil
	}
	return difficulty
}

func ToHex(n int64) string {
	return "0x0" + strconv.FormatInt(n, 16)
}

func FormatReward(reward *big.Int) string {
	return reward.String()
}

func FormatRatReward(reward *big.Rat) string {
	wei := new(big.Rat).SetInt(Ether)
	reward = reward.Quo(reward, wei)
	return reward.FloatString(8)
}

func StringInSlice(a string, list []string) bool {
	for _, b := range list {
		if b == a {
			return true
		}
	}
	return false
}

func MustParseDuration(s string) time.Duration {
	value, err := time.ParseDuration(s)
	if err != nil {
		panic("util: Can't parse duration `" + s + "`: " + err.Error())
	}
	return value
}

func String2Big(num string) *big.Int {
	n := new(big.Int)
	n.SetString(num, 0)
	return n
}
