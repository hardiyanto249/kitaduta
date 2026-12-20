package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port                  string
	DatabaseURL           string
	UploadDir             string
	Timezone              *time.Location
	LazmitraSyncEnabled   bool
	LazmitraWebhookURL    string
	LazmitraWebhookSecret string
	HarfaAPIURL           string
	HarfaAPIKey           string
	HarfaSyncEnabled      bool
	HarfaSyncIntervalMin  int
}

func Load() *Config {
	loadDotEnv(".env")

	port := getEnv("PORT", "8080")
	dsn := getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/kitadutazakat?sslmode=disable")
	uploadDir := getEnv("UPLOAD_DIR", "./uploads")
	tzName := getEnv("TIMEZONE", "Asia/Jakarta")
	lazmitraURL := getEnv("LAZMITRA_WEBHOOK_URL", "https://lazmitra.my.id/api/webhook/donasi")
	lazmitraSecret := strings.TrimSpace(os.Getenv("LAZMITRA_WEBHOOK_SECRET"))
	syncFlag := strings.ToLower(strings.TrimSpace(os.Getenv("LAZMITRA_SYNC_ENABLED")))
	lazmitraEnabled := syncFlag != "false" && syncFlag != "0" && syncFlag != "off" &&
		strings.ToLower(lazmitraURL) != "off" && lazmitraURL != ""

	harfaURL := getEnv("HARFA_API_URL", "https://lazharfa.org/wp-json/harfa-kawan/v1/portal")
	harfaKey := strings.TrimSpace(os.Getenv("HARFA_API_KEY"))
	harfaFlag := strings.ToLower(strings.TrimSpace(os.Getenv("HARFA_SYNC_ENABLED")))
	harfaEnabled := harfaFlag != "false" && harfaFlag != "0" && harfaFlag != "off"
	harfaInterval := 60
	if rawInt := strings.TrimSpace(os.Getenv("HARFA_SYNC_INTERVAL_MIN")); rawInt != "" {
		if n, err := strconv.Atoi(rawInt); err == nil && n >= 15 && n <= 1440 {
			harfaInterval = n
		}
	}

	loc, err := time.LoadLocation(tzName)
	if err != nil {
		// Fallback to UTC+7 (WIB) when tzdata is not present on Windows
		loc = time.FixedZone("WIB", 7*3600)
	}

	return &Config{
		Port:                  port,
		DatabaseURL:           dsn,
		UploadDir:             uploadDir,
		Timezone:              loc,
		LazmitraSyncEnabled:   lazmitraEnabled,
		LazmitraWebhookURL:    lazmitraURL,
		LazmitraWebhookSecret: lazmitraSecret,
		HarfaAPIURL:           strings.TrimRight(harfaURL, "/"),
		HarfaAPIKey:           harfaKey,
		HarfaSyncEnabled:      harfaEnabled,
		HarfaSyncIntervalMin:  harfaInterval,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		v = strings.Trim(v, `"'`)
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
