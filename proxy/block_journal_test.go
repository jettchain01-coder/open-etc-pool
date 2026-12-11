package proxy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/etclabscore/open-etc-pool/rpc"
)

func TestBlockJournalPersistsLatestState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blocks.jsonl")
	journal, err := openBlockJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	record := blockJournalRecord{ID: "proof-1", State: blockStatePrepared, Login: "0xaa", Params: []string{"0x01", "0x02", "0x03"}}
	if err := journal.append(record); err != nil {
		t.Fatal(err)
	}
	record.State = blockStateAccepted
	if err := journal.append(record); err != nil {
		t.Fatal(err)
	}
	pending, err := journal.pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].State != blockStateAccepted {
		t.Fatalf("pending journal records = %+v, want one accepted record", pending)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Fatalf("journal permissions = %o, want private file", info.Mode().Perm())
	}
}

func TestBlockJournalIgnoresTruncatedFinalLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blocks.jsonl")
	journal, err := openBlockJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	record := blockJournalRecord{ID: "proof-1", State: blockStatePrepared}
	if err := journal.append(record); err != nil {
		t.Fatal(err)
	}
	if _, err := journal.file.Write([]byte(`{"id":"partial"}`)); err != nil {
		t.Fatal(err)
	}
	pending, err := journal.pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].ID != "proof-1" {
		t.Fatalf("pending records = %+v, want the last complete record only", pending)
	}
}

func TestSameSubmittedProofRequiresNonceAndMixDigest(t *testing.T) {
	record := blockJournalRecord{Params: []string{"0x0000000000000001", "0xheader", "0xmix"}}
	if !sameSubmittedProof(&rpc.GetBlockReply{Nonce: record.Params[0], MixHash: record.Params[2]}, record) {
		t.Fatal("matching nonce and mix digest should match")
	}
	if sameSubmittedProof(&rpc.GetBlockReply{Nonce: record.Params[0]}, record) {
		t.Fatal("nonce-only match must be rejected")
	}
	if sameSubmittedProof(&rpc.GetBlockReply{Nonce: record.Params[0], MixHash: "0xother"}, record) {
		t.Fatal("different mix digest must be rejected")
	}
}
