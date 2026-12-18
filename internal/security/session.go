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
	Token     string `json:"token,omitempty"`
	Role      string `json:"role"`
	AdminRole string `json:"adminRole,omitempty"`
	Daerah    string `json:"daerah,omitempty"`
	NoWa      string `json:"noWa"`
	RawWa     string `json:"rawWa"`
	Nama      string `json:"nama,omitempty"`
	RowIndex  int64  `json:"rowIndex"`
}

func (p *SessionPayload) IsSuperAdmin() bool {
	if p == nil || p.Role != "admin" {
		return false
	}
	ar := strings.ToLower(strings.TrimSpace(p.AdminRole))
	if ar == "admin_daerah" && strings.TrimSpace(p.Daerah) != "" {
		return false
	}
	return true
}

func (p *SessionPayload) ScopedDaerah() string {
	if p == nil || p.IsSuperAdmin() {
		return ""
	}
	return strings.TrimSpace(p.Daerah)
}

type SessionStore struct {
	pool *pgxpool.Pool
}

func NewSessionStore(pool *pgxpool.Pool) *SessionStore {
	store := &SessionStore{pool: pool}
	if pool != nil {
		go store.cleanupLoop()
	}
	return store
}

func (s *SessionStore) cleanupLoop() {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = s.pool.Exec(ctx, `DELETE FROM user_sessions WHERE expires_at < NOW()`)
		cancel()
	}
}

func (s *SessionStore) Create(ctx context.Context, p SessionPayload) (string, error) {
	token := uuid.NewString() + "-" + uuid.NewString()
	expiresAt := time.Now().Add(SessionTTL)
	adminRole := strings.TrimSpace(p.AdminRole)
	if adminRole == "" {
		adminRole = "super_admin"
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_sessions (token, role, admin_role, daerah, no_wa_norm, raw_wa, nama, user_id, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, token, p.Role, adminRole, strings.TrimSpace(p.Daerah), p.NoWa, p.RawWa, p.Nama, p.RowIndex, expiresAt)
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
		SELECT token, role, COALESCE(admin_role, 'super_admin'), COALESCE(daerah, ''), no_wa_norm, raw_wa, nama, user_id, expires_at
		FROM user_sessions
		WHERE token = $1
	`, tok).Scan(&p.Token, &p.Role, &p.AdminRole, &p.Daerah, &p.NoWa, &p.RawWa, &p.Nama, &p.RowIndex, &expiresAt)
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
	adminRole := strings.TrimSpace(p.AdminRole)
	if adminRole == "" {
		adminRole = "super_admin"
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE user_sessions
		SET admin_role = $1, daerah = $2, no_wa_norm = $3, raw_wa = $4, nama = $5, expires_at = $6
		WHERE token = $7
	`, adminRole, strings.TrimSpace(p.Daerah), p.NoWa, p.RawWa, p.Nama, time.Now().Add(SessionTTL), tok)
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

// DestroyByUser revokes all active sessions for a deleted or updated user (by role + user_id or no_wa_norm).
func (s *SessionStore) DestroyByUser(ctx context.Context, role string, userID int64, noWaNorm string) error {
	cleanRole := strings.TrimSpace(role)
	cleanWa := strings.TrimSpace(noWaNorm)
	if cleanRole == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		DELETE FROM user_sessions
		WHERE role = $1 AND (user_id = $2 OR ($3 <> '' AND no_wa_norm = $3))
	`, cleanRole, userID, cleanWa)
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

func (s *SessionStore) RequireSuperAdmin(ctx context.Context, token string) (*SessionPayload, error) {
	sess, err := s.RequireAdmin(ctx, token)
	if err != nil {
		return nil, err
	}
	if !sess.IsSuperAdmin() {
		return nil, errors.New("Akses ditolak: Fitur ini hanya dapat diakses oleh Super Admin.")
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
