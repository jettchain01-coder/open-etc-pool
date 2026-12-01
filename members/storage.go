package members

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrEmailExists     = errors.New("email already registered")
	ErrMemberNotFound  = errors.New("member not found")
	ErrSessionNotFound = errors.New("session not found")
)

type Store struct {
	client *redis.Client
	prefix string
}

func NewStore(client *redis.Client) *Store {
	return &Store{
		client: client,
		prefix: "midnight:members:",
	}
}

func (s *Store) key(parts ...string) string {
	result := s.prefix
	for i, part := range parts {
		if i > 0 {
			result += ":"
		}
		result += part
	}
	return result
}

var createMemberScript = redis.NewScript(`
if redis.call("EXISTS", KEYS[1]) == 1 then
    return 0
end

redis.call("HSET", KEYS[2],
    "id", ARGV[1],
    "email", ARGV[2],
    "passwordHash", ARGV[3],
    "createdAt", ARGV[4],
    "emailVerified", "false",
    "status", "active"
)

redis.call("SET", KEYS[1], ARGV[1])
return 1
`)

func (s *Store) CreateMember(ctx context.Context, member *Member) error {
	result, err := createMemberScript.Run(
		ctx,
		s.client,
		[]string{
			s.key("email", member.Email),
			s.key("account", member.ID),
		},
		member.ID,
		member.Email,
		member.PasswordHash,
		member.CreatedAt.Format(time.RFC3339Nano),
	).Int64()

	if err != nil {
		return fmt.Errorf("create member: %w", err)
	}

	if result == 0 {
		return ErrEmailExists
	}

	return nil
}

func (s *Store) GetMemberByEmail(ctx context.Context, email string) (*Member, error) {
	id, err := s.client.Get(ctx, s.key("email", email)).Result()
	if err == redis.Nil {
		return nil, ErrMemberNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find member email: %w", err)
	}

	return s.GetMemberByID(ctx, id)
}

func (s *Store) GetMemberByID(ctx context.Context, id string) (*Member, error) {
	values, err := s.client.HGetAll(ctx, s.key("account", id)).Result()
	if err != nil {
		return nil, fmt.Errorf("read member: %w", err)
	}
	if len(values) == 0 {
		return nil, ErrMemberNotFound
	}

	createdAt, err := time.Parse(time.RFC3339Nano, values["createdAt"])
	if err != nil {
		return nil, fmt.Errorf("invalid member creation time: %w", err)
	}

	verified, err := strconv.ParseBool(values["emailVerified"])
	if err != nil {
		return nil, fmt.Errorf("invalid email verification status: %w", err)
	}

	return &Member{
		ID:            values["id"],
		Email:         values["email"],
		PasswordHash:  values["passwordHash"],
		CreatedAt:     createdAt,
		EmailVerified: verified,
		Status:        values["status"],
	}, nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateSession(ctx context.Context, token string, session *Session, ttl time.Duration) error {
	if ttl <= 0 {
		return errors.New("session lifetime must be positive")
	}

	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}

	if err := s.client.Set(ctx, s.key("session", tokenHash(token)), data, ttl).Err(); err != nil {
		return fmt.Errorf("save session: %w", err)
	}

	return nil
}

func (s *Store) GetSession(ctx context.Context, token string) (*Session, error) {
	data, err := s.client.Get(ctx, s.key("session", tokenHash(token))).Bytes()
	if err == redis.Nil {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read session: %w", err)
	}

	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}

	if time.Now().After(session.ExpiresAt) {
		return nil, ErrSessionNotFound
	}

	return &session, nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	return s.client.Del(ctx, s.key("session", tokenHash(token))).Err()
}
