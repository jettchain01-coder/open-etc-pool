package members

import "testing"

func TestPasswordHashAndVerify(t *testing.T) {
	password := "Midnight-Test-Password-2026!"

	hash, err := hashPassword(password)
	if err != nil {
		t.Fatalf("hashPassword failed: %v", err)
	}

	if hash == password {
		t.Fatal("password was stored as plain text")
	}

	if !verifyPassword(password, hash) {
		t.Fatal("correct password was rejected")
	}

	if verifyPassword("Wrong-Password-2026!", hash) {
		t.Fatal("incorrect password was accepted")
	}
}

func TestHashPasswordWithConfig(t *testing.T) {
	cfg := validTestConfig()
	password := "Midnight-Configured-Password-2026!"

	hash, err := hashPasswordWithConfig(password, cfg)
	if err != nil {
		t.Fatalf("configured hashing failed: %v", err)
	}

	if !verifyPassword(password, hash) {
		t.Fatal("configured password hash could not be verified")
	}

	if verifyPassword("Wrong-Password-2026!", hash) {
		t.Fatal("incorrect password was accepted")
	}

	if _, err := hashPasswordWithConfig("short", cfg); err == nil {
		t.Fatal("short password was accepted")
	}
}

func TestPasswordLengthValidation(t *testing.T) {
	if _, err := hashPassword("short"); err == nil {
		t.Fatal("expected short password to be rejected")
	}

	if _, err := hashPassword(string(make([]byte, 129))); err == nil {
		t.Fatal("expected oversized password to be rejected")
	}
}

func TestMalformedPasswordHash(t *testing.T) {
	if verifyPassword("anything", "not-a-valid-hash") {
		t.Fatal("malformed hash was accepted")
	}
}
