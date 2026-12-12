package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"kitadutazakat/internal/service"
)

type Handler struct {
	Svc       *service.Service
	WebDir    string
	UploadDir string
}

func New(svc *service.Service, webDir, uploadDir string) *Handler {
	return &Handler{
		Svc:       svc,
		WebDir:    webDir,
		UploadDir: uploadDir,
	}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"time":   time.Now().Format(time.RFC3339),
		})
	})

	// Internal RPC endpoint for SPA frontend (replaces google.script.run)
	mux.HandleFunc("POST /rpc/{method}", h.handleRPC)

	// External REST API endpoints (supports /api, /api/transaksi, /exec, and / with ?action=...)
	mux.HandleFunc("GET /api", h.handleAPIGet)
	mux.HandleFunc("POST /api", h.handleAPIPost)
	mux.HandleFunc("POST /api/transaksi", h.handleAPITransaksi)
	mux.HandleFunc("GET /exec", h.handleAPIGet)
	mux.HandleFunc("POST /exec", h.handleAPIPost)
	mux.HandleFunc("POST /", h.handleAPIPost)

	// Local uploaded files (berkas pendaftaran)
	fileServer := http.FileServer(http.Dir(h.UploadDir))
	mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", fileServer))

	// Root: if ?action= is provided, serve REST API GET; otherwise serve SPA index.html
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("action") != "" {
			h.handleAPIGet(w, r)
			return
		}
		indexPath := filepath.Join(h.WebDir, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			http.Error(w, "Frontend index.html tidak ditemukan", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeFile(w, r, indexPath)
	})

	return withMiddleware(mux)
}

func withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")

		// CORS headers for external API consumers
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("[HTTP] %s %s (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
