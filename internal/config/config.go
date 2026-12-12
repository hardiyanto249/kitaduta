package config

import (
	"bufio"
	"os"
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
