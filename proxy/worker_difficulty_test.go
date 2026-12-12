package proxy

import "testing"

func TestEffectiveShareDifficulty(t *testing.T) {
	const wallet = "0xde78639ddaa555c2cca241d8a4737664d250738d"
	t.Setenv("MIDNIGHT_POOL_SHARE_OVERRIDE_WORKER", wallet+".liveproof")
	t.Setenv("MIDNIGHT_POOL_SHARE_OVERRIDE_DIFFICULTY", "1")
	if effectiveShareDifficulty(wallet, "liveproof", 2000000000) != 1 {
		t.Fatal("exact match failed")
	}
	if effectiveShareDifficulty(wallet, "s10", 2000000000) != 2000000000 {
		t.Fatal("worker isolation failed")
	}
	if effectiveShareDifficulty("0x0000000000000000000000000000000000000001", "liveproof", 2000000000) != 2000000000 {
		t.Fatal("wallet isolation failed")
	}
	t.Setenv("MIDNIGHT_POOL_SHARE_OVERRIDE_DIFFICULTY", "0")
	if effectiveShareDifficulty(wallet, "liveproof", 2000000000) != 2000000000 {
		t.Fatal("invalid override accepted")
	}
}
