package security

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const SessionTTL = 4 * time.Hour

type SessionPayload struct {
	Token    string `json:"token,omitempty"`
	Role     string `json:"role"`
	NoWa     string `json:"noWa"`
	RawWa    string `json:"rawWa"`
	Nama     string `json:"nama,omitempty"`
	RowIndex int64  `json:"rowIndex"`
}

type SessionStore struct {
	pool *pgxpool.Pool
}

func NewSessionStore(pool *pgxpool.Pool) *SessionStore {
	return &SessionStore{pool: pool}
}

func (s *SessionStore) Create(ctx context.Context, p SessionPayload) (string, error) {
	token := uuid.NewString() + "-" + uuid.NewString()
	expiresAt := time.Now().Add(SessionTTL)

	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_sessions (token, role, no_wa_norm, raw_wa, nama, user_id, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, token, p.Role, p.NoWa, p.RawWa, p.Nama, p.RowIndex, expiresAt)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *SessionStore) Get(ctx context.Context, token string) (*SessionPayload, error) {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return nil, nil
	}

	var p SessionPayload
	var expiresAt time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT token, role, no_wa_norm, raw_wa, nama, user_id, expires_at
		FROM user_sessions
		WHERE token = $1
	`, tok).Scan(&p.Token, &p.Role, &p.NoWa, &p.RawWa, &p.Nama, &p.RowIndex, &expiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	if time.Now().After(expiresAt) {
		_, _ = s.pool.Exec(ctx, `DELETE FROM user_sessions WHERE token = $1`, tok)
		return nil, nil
	}

	// Sliding expiration: extend 4 hours on valid use
	_, _ = s.pool.Exec(ctx, `UPDATE user_sessions SET expires_at = $1 WHERE token = $2`, time.Now().Add(SessionTTL), tok)
	return &p, nil
}

func (s *SessionStore) Update(ctx context.Context, token string, p SessionPayload) error {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE user_sessions
		SET no_wa_norm = $1, raw_wa = $2, nama = $3, expires_at = $4
		WHERE token = $5
	`, p.NoWa, p.RawWa, p.Nama, time.Now().Add(SessionTTL), tok)
	return err
}

func (s *SessionStore) Destroy(ctx context.Context, token string) error {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM user_sessions WHERE token = $1`, tok)
	return err
}

func (s *SessionStore) RequireAdmin(ctx context.Context, token string) (*SessionPayload, error) {
	sess, err := s.Get(ctx, token)
	if err != nil {
		return nil, err
	}
	if sess == nil || sess.Role != "admin" {
		return nil, errors.New("Akses ditolak: Sesi administrator tidak valid atau telah berakhir. Silakan login ulang.")
	}
	return sess, nil
}

func (s *SessionStore) RequireMember(ctx context.Context, token string) (*SessionPayload, error) {
	sess, err := s.Get(ctx, token)
	if err != nil {
		return nil, err
	}
	if sess == nil || sess.Role != "member" {
		return nil, errors.New("Akses ditolak: Sesi member tidak valid atau telah berakhir. Silakan login ulang.")
	}
	return sess, nil
}
