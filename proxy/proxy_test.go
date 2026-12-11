package proxy

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// writeError must set the Content-Type before WriteHeader (so it isn't dropped)
// and write the message to the body.
func TestWriteError(t *testing.T) {
	s := &ProxyServer{}
	rec := httptest.NewRecorder()

	s.writeError(rec, 405, "rpc: POST method required")

	if rec.Code != 405 {
		t.Errorf("status = %d, want 405", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type = %q, want text/plain", ct)
	}
	if body := rec.Body.String(); !strings.Contains(body, "POST method required") {
		t.Errorf("body = %q, must contain the error message", body)
	}
}

func TestFinalizeJournalRecordMarksAccounted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blocks.jsonl")
	journal, err := openBlockJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	defer journal.file.Close()

	s := &ProxyServer{blockJournal: journal}
	record := blockJournalRecord{ID: "proof-success", State: blockStateAccepted}
	if err := s.finalizeJournalRecord(record); err != nil {
		t.Fatalf("finalizeJournalRecord() error = %v", err)
	}
	if s.blockRecoveryBlocked.Load() {
		t.Fatal("successful journal finalization must not block recovery")
	}
	pending, err := journal.pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending records = %+v, want accounted record excluded", pending)
	}
}

func TestFinalizeJournalRecordBlocksOnWriteFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blocks.jsonl")
	journal, err := openBlockJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := journal.file.Close(); err != nil {
		t.Fatal(err)
	}

	s := &ProxyServer{blockJournal: journal}
	record := blockJournalRecord{ID: "proof-write-failure", State: blockStateAccepted}
	if err := s.finalizeJournalRecord(record); err == nil {
		t.Fatal("finalizeJournalRecord() error = nil, want journal write failure")
	}
	if !s.blockRecoveryBlocked.Load() {
		t.Fatal("journal finalization failure must block recovery")
	}
}

func TestJournalRecordNeedsManualReconciliation(t *testing.T) {
	cases := []struct {
		name           string
		state          string
		canonicalFound bool
		want           bool
	}{
		{"prepared without match", blockStatePrepared, false, true},
		{"prepared with match", blockStatePrepared, true, false},
		{"unknown without match", blockStateUnknown, false, false},
		{"accepted without match", blockStateAccepted, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := blockJournalRecord{State: tc.state}
			got := journalRecordNeedsManualReconciliation(record, tc.canonicalFound)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
