package storage

import "testing"

func TestPublicWorkerFingerprint(t *testing.T) {
	key := make([]byte, 32)
	a, err := publicWorkerFingerprint("account:worker", key)
	if err != nil {
		t.Fatal(err)
	}
	b, err := publicWorkerFingerprint("account:worker", key)
	if err != nil {
		t.Fatal(err)
	}
	if a != b || len(a) != 16 {
		t.Fatalf("unstable or invalid fingerprint: %q %q", a, b)
	}
	key[0] = 1
	c, err := publicWorkerFingerprint("account:worker", key)
	if err != nil {
		t.Fatal(err)
	}
	if a == c {
		t.Fatal("different keys produced same fingerprint")
	}
}

func TestPublicWorkerFingerprintRejectsInvalidSecret(t *testing.T) {
	if _, err := publicWorkerFingerprint("account:worker", []byte("short")); err == nil {
		t.Fatal("expected invalid secret error")
	}
}
