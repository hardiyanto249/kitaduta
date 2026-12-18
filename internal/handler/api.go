package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"kitadutazakat/internal/service"
)

func (h *Handler) handleAPIGet(w http.ResponseWriter, r *http.Request) {
	action := strings.TrimSpace(r.URL.Query().Get("action"))
	apiKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if apiKey == "" {
		apiKey = strings.TrimSpace(r.URL.Query().Get("api_key"))
	}

	// Rate limit GET /api per API key (max 120 req/min) (BUG-14)
	keyIdent := apiKey
	if len(keyIdent) > 32 {
		keyIdent = keyIdent[:32]
	}
	if !h.Svc.RateLimiter.Allow("API_GET", keyIdent, 120, time.Minute) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"success": false,
			"error":   "Rate limit tercapai. Maksimum 120 GET request per menit.",
		})
		return
	}

	if err := h.Svc.APIAuthCheck(r.Context(), apiKey); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": err.Error()})
		return
	}

	var (
		res map[string]any
		err error
	)

	switch action {
	case "getStats":
		daerah := r.URL.Query().Get("kab_kota")
		if daerah == "" {
			daerah = r.URL.Query().Get("daerah")
		}
		res, err = h.Svc.APIGetStats(r.Context(), daerah)
	case "getMember":
		idDuta := r.URL.Query().Get("id_duta")
		lembaga := r.URL.Query().Get("lembaga")
		res, err = h.Svc.APIGetMember(r.Context(), idDuta, lembaga)
	case "getHakDaerah":
		daerah := r.URL.Query().Get("kab_kota")
		if daerah == "" {
			daerah = r.URL.Query().Get("daerah")
		}
		res, err = h.Svc.APIGetHakDaerah(r.Context(), daerah)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Action tidak dikenal: " + action})
		return
	}

	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) handleAPIPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Gagal membaca request body."})
		return
	}

	var envelope struct {
		Action string `json:"action"`
		ApiKey string `json:"api_key"`
	}
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "JSON request body tidak valid."})
		return
	}

	apiKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if apiKey == "" {
		apiKey = strings.TrimSpace(envelope.ApiKey)
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(r.URL.Query().Get("api_key"))
	}

	// Rate limit per API key: max 60 req/min
	keyIdent := apiKey
	if len(keyIdent) > 32 {
		keyIdent = keyIdent[:32]
	}
	if !h.Svc.RateLimiter.Allow("API_POST", keyIdent, 60, time.Minute) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"success": false,
			"error":   "Rate limit tercapai. Maksimum 60 request per menit.",
		})
		return
	}

	if err := h.Svc.APIAuthCheck(r.Context(), apiKey); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": err.Error()})
		return
	}

	var res map[string]any
	switch strings.TrimSpace(envelope.Action) {
	case "addPenghimpunan":
		var req service.APIAddPenghimpunanReq
		if err := json.Unmarshal(rawBody, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Format payload addPenghimpunan tidak valid."})
			return
		}
		res, err = h.Svc.APIAddPenghimpunan(r.Context(), req)

	case "addPenghimpunanBatch":
		var req service.APIAddPenghimpunanBatchReq
		if err := json.Unmarshal(rawBody, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Format payload addPenghimpunanBatch tidak valid."})
			return
		}
		res, err = h.Svc.APIAddPenghimpunanBatch(r.Context(), req)

	case "inputTransaksi":
		var req service.APIInputTransaksiReq
		if err := json.Unmarshal(rawBody, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Format payload inputTransaksi tidak valid."})
			return
		}
		res, err = h.Svc.APIInputTransaksi(r.Context(), req)

	case "inputTransaksiBatch":
		var req service.APIInputTransaksiBatchReq
		if err := json.Unmarshal(rawBody, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Format payload inputTransaksiBatch tidak valid."})
			return
		}
		res, err = h.Svc.APIInputTransaksiBatch(r.Context(), req)

	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Action tidak dikenal: " + envelope.Action})
		return
	}

	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}

	status := http.StatusOK
	if ok, exists := res["success"].(bool); exists && !ok {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, res)
}

// handleAPITransaksi provides a direct REST endpoint POST /api/transaksi
// that automatically routes by id_kode to transaksi_khusus or rekap_penghimpunan.
func (h *Handler) handleAPITransaksi(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Gagal membaca request body."})
		return
	}

	var envelope struct {
		ApiKey  string            `json:"api_key"`
		Records []json.RawMessage `json:"records"`
	}
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "JSON request body tidak valid."})
		return
	}

	apiKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if apiKey == "" {
		apiKey = strings.TrimSpace(envelope.ApiKey)
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(r.URL.Query().Get("api_key"))
	}

	keyIdent := apiKey
	if len(keyIdent) > 32 {
		keyIdent = keyIdent[:32]
	}
	if !h.Svc.RateLimiter.Allow("API_POST", keyIdent, 60, time.Minute) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"success": false,
			"error":   "Rate limit tercapai. Maksimum 60 request per menit.",
		})
		return
	}

	if err := h.Svc.APIAuthCheck(r.Context(), apiKey); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"success": false, "error": err.Error()})
		return
	}

	var res map[string]any
	if len(envelope.Records) > 0 {
		var req service.APIInputTransaksiBatchReq
		if err := json.Unmarshal(rawBody, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Format payload batch transaksi tidak valid."})
			return
		}
		res, err = h.Svc.APIInputTransaksiBatch(r.Context(), req)
	} else {
		var req service.APIInputTransaksiReq
		if err := json.Unmarshal(rawBody, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "error": "Format payload transaksi tidak valid."})
			return
		}
		res, err = h.Svc.APIInputTransaksi(r.Context(), req)
	}

	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "error": err.Error()})
		return
	}
	status := http.StatusOK
	if ok, exists := res["success"].(bool); exists && !ok {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, res)
}
