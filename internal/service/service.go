package service

import (
	"time"

	"kitadutazakat/internal/security"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	Pool                  *pgxpool.Pool
	Sessions              *security.SessionStore
	RateLimiter           *security.RateLimiter
	Storage               *LocalStorage
	Timezone              *time.Location
	LazmitraSyncEnabled   bool
	LazmitraWebhookURL    string
	LazmitraWebhookSecret string
}

func New(pool *pgxpool.Pool, sessions *security.SessionStore, rl *security.RateLimiter, storage *LocalStorage, tz *time.Location) *Service {
	return &Service{
		Pool:        pool,
		Sessions:    sessions,
		RateLimiter: rl,
		Storage:     storage,
		Timezone:    tz,
	}
}

func (s *Service) ConfigureLazmitraSync(enabled bool, webhookURL, webhookSecret string) {
	s.LazmitraSyncEnabled = enabled
	s.LazmitraWebhookURL = webhookURL
	s.LazmitraWebhookSecret = webhookSecret
}
