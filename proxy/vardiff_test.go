package proxy

import (
	"testing"
	"time"
)

func TestVarDiffControllerInitialDifficulty(t *testing.T) {
	v := NewVarDiffController(200, 1, 1000, 30*time.Second, 2)
	if got := v.Difficulty(); got != 200 {
		t.Fatalf("initial difficulty = %d, want 200", got)
	}
}

func TestVarDiffControllerRaisesDifficulty(t *testing.T) {
	v := NewVarDiffController(200, 1, 1000, 30*time.Second, 2)
	now := time.Now()
	v.RecordAcceptedShare(now)
	v.RecordAcceptedShare(now.Add(time.Second))
	got := v.RecordAcceptedShare(now.Add(2 * time.Second))
	if got != 400 {
		t.Fatalf("difficulty = %d, want 400", got)
	}
}

func TestVarDiffControllerMinimum(t *testing.T) {
	v := NewVarDiffController(2, 1, 100, 30*time.Second, 2)
	now := time.Now()
	v.RecordAcceptedShare(now)
	v.RecordAcceptedShare(now.Add(time.Hour))
	got := v.RecordAcceptedShare(now.Add(2 * time.Hour))
	if got != 1 {
		t.Fatalf("difficulty = %d, want minimum 1", got)
	}
}

func TestVarDiffControllerMaximum(t *testing.T) {
	v := NewVarDiffController(900, 1, 1000, 30*time.Second, 2)
	now := time.Now()
	v.RecordAcceptedShare(now)
	v.RecordAcceptedShare(now.Add(time.Second))
	got := v.RecordAcceptedShare(now.Add(2 * time.Second))
	if got != 1000 {
		t.Fatalf("difficulty = %d, want maximum 1000", got)
	}
}
