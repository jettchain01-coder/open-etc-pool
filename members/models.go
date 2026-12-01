package members

import "time"

type Config struct {
	Enabled         bool   `json:"enabled"`
	SessionTTL      string `json:"sessionTTL"`
	PasswordMemory  uint32 `json:"passwordMemory"`
	PasswordTime    uint32 `json:"passwordTime"`
	PasswordThreads uint8  `json:"passwordThreads"`
}

type Member struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	PasswordHash  string    `json:"-"`
	CreatedAt     time.Time `json:"createdAt"`
	EmailVerified bool      `json:"emailVerified"`
	Status        string    `json:"status"`
}

type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Session struct {
	MemberID  string    `json:"memberId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}
