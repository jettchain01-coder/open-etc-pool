package members

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	passwordMemory  uint32 = 32 * 1024
	passwordTime    uint32 = 2
	passwordThreads uint8  = 1
	passwordKeyLen  uint32 = 32
	passwordSaltLen        = 16
)

func hashPassword(password string) (string, error) {
	if len(password) < 12 || len(password) > 128 {
		return "", fmt.Errorf("password must be between 12 and 128 bytes")
	}

	salt := make([]byte, passwordSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}

	hash := argon2.IDKey(
		[]byte(password),
		salt,
		passwordTime,
		passwordMemory,
		passwordThreads,
		passwordKeyLen,
	)

	encoded := fmt.Sprintf(
		"argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		passwordMemory,
		passwordTime,
		passwordThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	)

	return encoded, nil
}

func hashPasswordWithConfig(password string, cfg Config) (string, error) {
	if len(password) < 12 || len(password) > 128 {
		return "", fmt.Errorf("password must be between 12 and 128 bytes")
	}
	if err := cfg.Validate(); err != nil {
		return "", fmt.Errorf("invalid password configuration: %w", err)
	}
	salt := make([]byte, passwordSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, cfg.PasswordTime, cfg.PasswordMemory, cfg.PasswordThreads, passwordKeyLen)
	encoded := fmt.Sprintf("argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", cfg.PasswordMemory, cfg.PasswordTime, cfg.PasswordThreads, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash))
	return encoded, nil
}

func verifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "argon2id" || parts[1] != "v=19" {
		return false
	}

	var memory uint32
	var iterations uint32
	var threads uint64

	for _, parameter := range strings.Split(parts[2], ",") {
		values := strings.SplitN(parameter, "=", 2)
		if len(values) != 2 {
			return false
		}

		value, err := strconv.ParseUint(values[1], 10, 32)
		if err != nil {
			return false
		}

		switch values[0] {
		case "m":
			memory = uint32(value)
		case "t":
			iterations = uint32(value)
		case "p":
			threads = value
		default:
			return false
		}
	}

	if memory < 8*1024 || memory > 256*1024 ||
		iterations < 1 || iterations > 6 ||
		threads < 1 || threads > 4 {
		return false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(salt) < 16 || len(salt) > 64 {
		return false
	}

	expected, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(expected) != 32 {
		return false
	}

	actual := argon2.IDKey(
		[]byte(password),
		salt,
		iterations,
		memory,
		uint8(threads),
		uint32(len(expected)),
	)

	return subtle.ConstantTimeCompare(actual, expected) == 1
}
