package proxy

import (
	"testing"
	"time"
)

func TestNewSessionVarDiffDisabled(t *testing.T) {
	if got := newSessionVarDiff(VarDiffConfig{}, 200); got != nil {
		t.Fatal("disabled VarDiff must return nil")
	}
}

func TestNewSessionVarDiffDefaults(t *testing.T) {
	v := newSessionVarDiff(VarDiffConfig{Enabled: true}, 200)
	if v == nil {
		t.Fatal("enabled VarDiff returned nil")
	}
	if v.Difficulty() != 200 {
		t.Fatalf("difficulty = %d, want 200", v.Difficulty())
	}
	if v.minDifficulty != 1 || v.maxDifficulty != 200 {
		t.Fatalf("bounds = %d..%d", v.minDifficulty, v.maxDifficulty)
	}
	if v.targetInterval != 30*time.Second || v.window != 6 {
		t.Fatalf("target/window = %s/%d", v.targetInterval, v.window)
	}
}

func TestNewSessionVarDiffConfigured(t *testing.T) {
	cfg := VarDiffConfig{Enabled: true, InitialDifficulty: 5, MinDifficulty: 2, MaxDifficulty: 50, TargetShareTime: "2s", RetargetWindow: 3}
	v := newSessionVarDiff(cfg, 200)
	if v == nil {
		t.Fatal("enabled VarDiff returned nil")
	}
	if v.Difficulty() != 5 || v.minDifficulty != 2 || v.maxDifficulty != 50 {
		t.Fatalf("unexpected difficulty/bounds: %d, %d..%d", v.Difficulty(), v.minDifficulty, v.maxDifficulty)
	}
	if v.targetInterval != 2*time.Second || v.window != 3 {
		t.Fatalf("target/window = %s/%d", v.targetInterval, v.window)
	}
}

func TestVarDiffExactWorkerOverridePrecedence(t *testing.T) {
	t.Setenv("MIDNIGHT_POOL_SHARE_OVERRIDE_WORKER", "0xAbC.rig1")
	t.Setenv("MIDNIGHT_POOL_SHARE_OVERRIDE_DIFFICULTY", "7")
	if got := effectiveShareDifficulty("0xabc", "rig1", 200); got != 7 {
		t.Fatalf("exact override = %d, want 7", got)
	}
	if got := effectiveShareDifficulty("0xabc", "rig2", 200); got != 200 {
		t.Fatalf("other worker = %d, want 200", got)
	}
	if got := effectiveShareDifficulty("0xdef", "rig1", 200); got != 200 {
		t.Fatalf("other wallet = %d, want 200", got)
	}
}

func TestVarDiffInvalidWorkerOverrideFallsBack(t *testing.T) {
	t.Setenv("MIDNIGHT_POOL_SHARE_OVERRIDE_WORKER", "0xabc.rig1")
	t.Setenv("MIDNIGHT_POOL_SHARE_OVERRIDE_DIFFICULTY", "not-a-number")
	if got := effectiveShareDifficulty("0xabc", "rig1", 200); got != 200 {
		t.Fatalf("invalid override = %d, want 200", got)
	}
}
