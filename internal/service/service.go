package service

import (
	"sync"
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
	HarfaAPIURL           string
	HarfaAPIKey           string
	HarfaSyncEnabled      bool
	HarfaSyncIntervalMin  int
	harfaSyncMu           sync.Mutex
}

func New(pool *pgxpool.Pool, sessions *security.SessionStore, rl *security.RateLimiter, storage *LocalStorage, tz *time.Location) *Service {
	return &Service{
		Pool:                 pool,
		Sessions:             sessions,
		RateLimiter:          rl,
		Storage:              storage,
		Timezone:             tz,
		HarfaAPIURL:          "https://lazharfa.org/wp-json/harfa-kawan/v1/portal",
		HarfaSyncEnabled:     true,
		HarfaSyncIntervalMin: 60,
	}
}

func (s *Service) ConfigureLazmitraSync(enabled bool, webhookURL, webhookSecret string) {
	s.LazmitraSyncEnabled = enabled
	s.LazmitraWebhookURL = webhookURL
	s.LazmitraWebhookSecret = webhookSecret
}

func (s *Service) ConfigureHarfaSync(enabled bool, apiURL, apiKey string, intervalMin int) {
	s.HarfaSyncEnabled = enabled
	if apiURL != "" {
		s.HarfaAPIURL = apiURL
	}
	s.HarfaAPIKey = apiKey
	if intervalMin >= 15 && intervalMin <= 1440 {
		s.HarfaSyncIntervalMin = intervalMin
	}
}
