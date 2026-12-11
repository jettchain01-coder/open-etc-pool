package util

import (
	"github.com/ethereum/go-ethereum/common/hexutil"
	"math/big"
	"strings"
	"testing"
)

func TestGetTargetHexProductionDifficulty(t *testing.T) {
	const difficulty int64 = 2000000000
	got := GetTargetHex(difficulty)
	b, err := hexutil.Decode(got)
	if err != nil {
		t.Fatal(err)
	}
	target := new(big.Int).SetBytes(b)
	two256 := new(big.Int).Exp(big.NewInt(2), big.NewInt(256), nil)
	want := new(big.Int).Div(two256, big.NewInt(difficulty))
	if target.Cmp(want) != 0 {
		t.Fatalf("got %s, want %s", target, want)
	}
}
func TestProductionTargetDifficultyRoundTrip(t *testing.T) {
	target := GetTargetHex(2000000000)
	got, err := TargetHexToDiffChecked(target)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cmp(big.NewInt(2000000000)) < 0 || got.Cmp(big.NewInt(2000000001)) > 0 {
		t.Fatalf("unexpected difficulty: %s", got)
	}
}
func TestTargetHexToDiffCheckedRejectsInvalidTargets(t *testing.T) {
	for _, target := range []string{"", "not-hex", "0x00", "0x" + strings.Repeat("01", 33)} {
		if _, err := TargetHexToDiffChecked(target); err == nil {
			t.Errorf("expected rejection for %q", target)
		}
	}
}
