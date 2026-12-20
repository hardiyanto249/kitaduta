package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kitadutazakat/internal/config"
	"kitadutazakat/internal/db"
	"kitadutazakat/internal/handler"
	"kitadutazakat/internal/security"
	"kitadutazakat/internal/service"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	pool, err := db.ConnectAndMigrate(ctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		log.Fatalf("[FATAL] Gagal koneksi/migrasi PostgreSQL: %v", err)
	}
	defer pool.Close()

	for _, arg := range os.Args[1:] {
		if arg == "--init-only" {
			log.Println("[INIT] Inisialisasi & migrasi PostgreSQL selesai (--init-only).")
			return
		}
	}

	sessions := security.NewSessionStore(pool)
	rateLimiter := security.NewRateLimiterWithPool(pool)
	storage := service.NewLocalStorage(cfg.UploadDir)
	svc := service.New(pool, sessions, rateLimiter, storage, cfg.Timezone)
	svc.ConfigureLazmitraSync(cfg.LazmitraSyncEnabled, cfg.LazmitraWebhookURL, cfg.LazmitraWebhookSecret)
	svc.ConfigureHarfaSync(cfg.HarfaSyncEnabled, cfg.HarfaAPIURL, cfg.HarfaAPIKey, cfg.HarfaSyncIntervalMin)

	schedCtx, schedCancel := context.WithCancel(context.Background())
	defer schedCancel()
	svc.StartHarfaScheduler(schedCtx)

	h := handler.New(svc, "./web", cfg.UploadDir)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           h.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[SERVER] Portal Duta Zakat berjalan di http://localhost:%s", cfg.Port)
		log.Printf("[SERVER] REST API endpoint: http://localhost:%s/api (atau /exec)", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[FATAL] HTTP server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[SERVER] Shutting down...")

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
}
