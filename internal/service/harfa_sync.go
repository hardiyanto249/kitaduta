package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kitadutazakat/internal/security"
)

const (
	harfaDefaultAPIURL     = "https://lazharfa.org/wp-json/harfa-kawan/v1/portal"
	harfaDataStartDate     = "2026-12-01"
	harfaSumberData        = "API_HARFA"
	harfaRekapBatchID      = "HARFA-SYNC"
	harfaDefaultPeriodeID  = "RAMADHAN_1448H"
	harfaSettingURL        = "HARFA_API_URL"
	harfaSettingKey        = "HARFA_API_KEY"
	harfaSettingEnabled    = "HARFA_SYNC_ENABLED"
	harfaSettingInterval   = "HARFA_SYNC_INTERVAL_MIN"
	harfaSettingLastResult = "HARFA_LAST_SYNC_JSON"
)

type HarfaSyncConfigForm struct {
	Enabled     bool   `json:"enabled"`
	APIURL      string `json:"api_url"`
	APIKey      string `json:"api_key"`
	IntervalMin int    `json:"interval_min"`
}

type HarfaResolvedConfig struct {
	Enabled      bool   `json:"enabled"`
	APIURL       string `json:"api_url"`
	apiKey       string
	APIKeyMasked string `json:"api_key_masked"`
	HasKey       bool   `json:"has_key"`
	KeySource    string `json:"key_source"` // "env", "db", "none"
	IntervalMin  int    `json:"interval_min"`
}

type HarfaSyncSummary struct {
	Success           bool   `json:"success"`
	Message           string `json:"message"`
	RanAt             string `json:"ran_at"`
	Dari              string `json:"dari"`
	Sampai            string `json:"sampai"`
	Fetched           int    `json:"fetched"`
	SpecialInserted   int    `json:"special_inserted"`
	SpecialUpdated    int    `json:"special_updated"`
	SpecialDeleted    int    `json:"special_deleted"`
	RegularSynced     int    `json:"regular_synced"`
	Skipped           int    `json:"skipped"`
	LazmitraForwarded int    `json:"lazmitra_forwarded"`
	Error             string `json:"error,omitempty"`
}

type harfaPingResponse struct {
	Success     bool     `json:"success"`
	Lembaga     string   `json:"lembaga"`
	DataMulai   string   `json:"data_mulai"`
	Jenis       []string `json:"jenis"`
	WaktuServer string   `json:"waktu_server"`
	Message     string   `json:"message,omitempty"`
	Error       string   `json:"error,omitempty"`
}

type harfaTransaksiItem struct {
	TrxID   string  `json:"trx_id"`
	IdKode  string  `json:"id_kode"`
	Lembaga string  `json:"lembaga"`
	Jenis   string  `json:"jenis"`
	Pos     string  `json:"pos"`
	Program string  `json:"program"`
	Nominal float64 `json:"nominal"`
	Tanggal string  `json:"tanggal"`
	Sumber  string  `json:"sumber"`
	Daerah  *string `json:"daerah"`
	Status  string  `json:"status"`
}

type harfaTransaksiPageResp struct {
	Success   bool                 `json:"success"`
	Lembaga   string               `json:"lembaga"`
	Dari      string               `json:"dari"`
	Sampai    string               `json:"sampai"`
	Page      int                  `json:"page"`
	PerPage   int                  `json:"per_page"`
	TotalData int                  `json:"total_data"`
	TotalPage int                  `json:"total_page"`
	Data      []harfaTransaksiItem `json:"data"`
	Error     string               `json:"error,omitempty"`
	Message   string               `json:"message,omitempty"`
}

func maskSecretKey(k string) string {
	k = strings.TrimSpace(k)
	if k == "" {
		return ""
	}
	if len(k) <= 8 {
		return "••••••••"
	}
	return k[:4] + "••••" + k[len(k)-4:]
}

func (s *Service) readSettingVal(ctx context.Context, param string) string {
	var val string
	_ = s.Pool.QueryRow(ctx, `SELECT nilai FROM pengaturan_sistem WHERE parameter = $1 LIMIT 1`, param).Scan(&val)
	return strings.TrimSpace(val)
}

func (s *Service) upsertSettingVal(ctx context.Context, param, val string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO pengaturan_sistem (parameter, nilai, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (parameter) DO UPDATE SET nilai = EXCLUDED.nilai, updated_at = NOW()
	`, param, val)
	return err
}

// ResolveHarfaConfig resolves API URL, API Key (env priority -> DB fallback), enabled flag, and interval.
func (s *Service) ResolveHarfaConfig(ctx context.Context) HarfaResolvedConfig {
	apiURL := strings.TrimRight(strings.TrimSpace(s.HarfaAPIURL), "/")
	if dbURL := strings.TrimRight(s.readSettingVal(ctx, harfaSettingURL), "/"); dbURL != "" {
		apiURL = dbURL
	}
	if apiURL == "" {
		apiURL = harfaDefaultAPIURL
	}

	apiKey := strings.TrimSpace(s.HarfaAPIKey)
	keySource := "none"
	if apiKey != "" {
		keySource = "env"
	} else if dbKey := s.readSettingVal(ctx, harfaSettingKey); dbKey != "" {
		apiKey = dbKey
		keySource = "db"
	}

	enabled := s.HarfaSyncEnabled
	if dbEn := strings.ToLower(s.readSettingVal(ctx, harfaSettingEnabled)); dbEn != "" {
		enabled = dbEn == "true" || dbEn == "1" || dbEn == "yes" || dbEn == "on"
	}

	interval := s.HarfaSyncIntervalMin
	if dbInt := s.readSettingVal(ctx, harfaSettingInterval); dbInt != "" {
		if n, err := strconv.Atoi(dbInt); err == nil && n >= 15 && n <= 1440 {
			interval = n
		}
	}
	if interval < 15 || interval > 1440 {
		interval = 60
	}

	return HarfaResolvedConfig{
		Enabled:      enabled,
		APIURL:       apiURL,
		apiKey:       apiKey,
		APIKeyMasked: maskSecretKey(apiKey),
		HasKey:       apiKey != "",
		KeySource:    keySource,
		IntervalMin:  interval,
	}
}

func (s *Service) GetHarfaSyncConfig(ctx context.Context, sessionToken string) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}

	cfg := s.ResolveHarfaConfig(ctx)
	var lastSync *HarfaSyncSummary
	if raw := s.readSettingVal(ctx, harfaSettingLastResult); raw != "" {
		var parsed HarfaSyncSummary
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
			lastSync = &parsed
		}
	}

	return map[string]any{
		"success":   true,
		"config":    cfg,
		"last_sync": lastSync,
	}, nil
}

func (s *Service) SaveHarfaSyncConfig(ctx context.Context, sessionToken string, form HarfaSyncConfigForm) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}

	apiURL := strings.TrimRight(strings.TrimSpace(form.APIURL), "/")
	if apiURL == "" {
		apiURL = harfaDefaultAPIURL
	}
	if !strings.HasPrefix(apiURL, "https://") && !strings.HasPrefix(apiURL, "http://") {
		return map[string]any{"success": false, "message": "URL API LAZ Harfa harus diawali https:// atau http://."}, nil
	}

	interval := form.IntervalMin
	if interval < 15 {
		interval = 15
	}
	if interval > 1440 {
		interval = 1440
	}

	enVal := "false"
	if form.Enabled {
		enVal = "true"
	}

	if err := s.upsertSettingVal(ctx, harfaSettingURL, apiURL); err != nil {
		return nil, err
	}
	if err := s.upsertSettingVal(ctx, harfaSettingEnabled, enVal); err != nil {
		return nil, err
	}
	if err := s.upsertSettingVal(ctx, harfaSettingInterval, strconv.Itoa(interval)); err != nil {
		return nil, err
	}

	// Only overwrite DB key when admin supplies a new non-empty key
	newKey := strings.TrimSpace(form.APIKey)
	if newKey != "" {
		if err := s.upsertSettingVal(ctx, harfaSettingKey, newKey); err != nil {
			return nil, err
		}
	}

	return map[string]any{
		"success": true,
		"message": "Konfigurasi integrasi API LAZ Harfa berhasil disimpan.",
		"config":  s.ResolveHarfaConfig(ctx),
	}, nil
}

func (s *Service) TestHarfaPing(ctx context.Context, sessionToken string) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}

	cfg := s.ResolveHarfaConfig(ctx)
	if !cfg.HasKey {
		return map[string]any{
			"success": false,
			"message": "API Key LAZ Harfa belum diatur (isi di .env server atau form di atas).",
		}, nil
	}

	pingURL := cfg.APIURL + "/ping"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pingURL, nil)
	if err != nil {
		return map[string]any{"success": false, "message": "URL tidak valid: " + err.Error()}, nil
	}
	req.Header.Set("X-API-Key", cfg.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "KitaDutaPortal/1.0 (+https://kitaduta.lazmitra.my.id)")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return map[string]any{"success": false, "message": "Gagal menghubungi API LAZ Harfa: " + err.Error()}, nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var parsed harfaPingResponse
	_ = json.Unmarshal(body, &parsed)

	if resp.StatusCode != http.StatusOK || !parsed.Success {
		errMsg := firstNonEmpty(parsed.Error, parsed.Message, fmt.Sprintf("HTTP %d", resp.StatusCode))
		return map[string]any{
			"success":     false,
			"http_status": resp.StatusCode,
			"message":     "API LAZ Harfa menolak koneksi: " + errMsg,
		}, nil
	}

	return map[string]any{
		"success":      true,
		"message":      fmt.Sprintf("Koneksi ke API %s berhasil! Data mulai %s (%d jenis akad).", parsed.Lembaga, parsed.DataMulai, len(parsed.Jenis)),
		"lembaga":      parsed.Lembaga,
		"data_mulai":   parsed.DataMulai,
		"jenis":        parsed.Jenis,
		"waktu_server": parsed.WaktuServer,
	}, nil
}

func (s *Service) RunHarfaSyncNow(ctx context.Context, sessionToken, dari, sampai string) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}

	summary := s.SyncHarfaTransactions(ctx, strings.TrimSpace(dari), strings.TrimSpace(sampai))
	return map[string]any{
		"success": summary.Success,
		"message": summary.Message,
		"summary": summary,
	}, nil
}

func (s *Service) defaultHarfaSyncWindow() (string, string) {
	now := time.Now().In(s.Timezone)
	sampai := now.Format("2006-01-02")

	// Bulan berjalan, plus bulan sebelumnya pada tanggal 1-5 sesuai saran LAZ Harfa
	startMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, s.Timezone)
	if now.Day() <= 5 {
		startMonth = startMonth.AddDate(0, -1, 0)
	}
	dari := startMonth.Format("2006-01-02")
	if dari < harfaDataStartDate {
		dari = harfaDataStartDate
	}
	if sampai < dari {
		sampai = dari
	}
	return dari, sampai
}

func isValidISODate(v string) bool {
	if len(v) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", v)
	return err == nil
}

func harfaDateWindow1Day(isoDate string) (string, string) {
	t, err := time.Parse("2006-01-02", isoDate)
	if err != nil {
		return isoDate, isoDate
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02"), t.AddDate(0, 0, 1).Format("2006-01-02")
}

// SyncHarfaTransactions pulls all pages of /transaksi for [dari, sampai] and atomically reconciles:
// - Special Duta (Wilayah Banten) -> transaksi_khusus (sumber_data='API_HARFA') + forward new rows to lazmitra.my.id/live
// - Regular Duta (Daerah) -> rekap_penghimpunan (batch_id='HARFA-SYNC') with Tangerang daerah lookup from data_member
func (s *Service) SyncHarfaTransactions(ctx context.Context, dari, sampai string) HarfaSyncSummary {
	s.harfaSyncMu.Lock()
	defer s.harfaSyncMu.Unlock()

	nowStr := time.Now().In(s.Timezone).Format(time.RFC3339)
	defDari, defSampai := s.defaultHarfaSyncWindow()
	if !isValidISODate(dari) {
		dari = defDari
	}
	if !isValidISODate(sampai) {
		sampai = defSampai
	}
	if dari < harfaDataStartDate {
		dari = harfaDataStartDate
	}
	if sampai < dari {
		sampai = dari
	}

	summary := HarfaSyncSummary{
		RanAt:  nowStr,
		Dari:   dari,
		Sampai: sampai,
	}

	saveSummary := func(res HarfaSyncSummary) HarfaSyncSummary {
		if b, err := json.Marshal(res); err == nil {
			_ = s.upsertSettingVal(ctx, harfaSettingLastResult, string(b))
		}
		return res
	}

	cfg := s.ResolveHarfaConfig(ctx)
	if !cfg.HasKey {
		summary.Success = false
		summary.Error = "API Key LAZ Harfa belum dikonfigurasi."
		summary.Message = summary.Error
		return saveSummary(summary)
	}

	// 1. Fetch all pages from LAZ Harfa /transaksi
	allItems, err := s.fetchAllHarfaTransaksi(ctx, cfg.APIURL, cfg.apiKey, dari, sampai)
	if err != nil {
		summary.Success = false
		summary.Error = err.Error()
		summary.Message = "Gagal menarik data dari API LAZ Harfa: " + err.Error()
		log.Printf("[HARFA-SYNC] ERROR fetch %s..%s: %v", dari, sampai, err)
		return saveSummary(summary)
	}
	summary.Fetched = len(allItems)

	// 2. Preload jenis configs & data_member daerah lookup for HARFA (for Tangerang null daerah)
	jenisConfigs := s.ReadJenisConfigs(ctx)
	memberDaerahMap := make(map[string]string)
	if mRows, err := s.Pool.Query(ctx, `
		SELECT LOWER(TRIM(id_duta_lembaga)), TRIM(daerah)
		FROM data_member
		WHERE LOWER(TRIM(lembaga_zakat)) = 'harfa' AND TRIM(daerah) <> ''
	`); err == nil {
		defer mRows.Close()
		for mRows.Next() {
			var idLower, daerah string
			if mRows.Scan(&idLower, &daerah) == nil && idLower != "" && daerah != "" {
				memberDaerahMap[idLower] = daerah
			}
		}
	}

	type specialRow struct {
		trxHash      string
		kodeWilayah  string
		kodeMitra    string
		programID    string
		jenisKanonik string
		tanggal      string
		donatur      string
		nominal      int64
		catatan      string
	}
	type regularRow struct {
		tanggal string
		idDuta  string
		jenis   string
		donatur string
		nominal int64
		daerah  string
	}

	specialByHash := make(map[string]specialRow)
	specialOrder := make([]string, 0)
	regularRows := make([]regularRow, 0)

	for _, item := range allItems {
		trxID := security.SanitizeText(item.TrxID, 80)
		idKode := security.SanitizeText(item.IdKode, 80)
		nominal := int64(item.Nominal)
		tanggal := security.SanitizeText(item.Tanggal, 10)
		if trxID == "" || idKode == "" || nominal <= 0 || !isValidISODate(tanggal) {
			summary.Skipped++
			continue
		}

		// Resolve jenis (including "Wakaf" -> "Wakaf Tunai" fallback)
		programID, jenisKanonik, _, ok := ResolveJenisFromConfigs(jenisConfigs, item.Jenis)
		if !ok && strings.EqualFold(strings.TrimSpace(item.Jenis), "wakaf") {
			programID, jenisKanonik, _, ok = ResolveJenisFromConfigs(jenisConfigs, "wakaf_tunai")
		}
		if !ok {
			summary.Skipped++
			continue
		}

		sumberLabel := strings.ToLower(strings.TrimSpace(item.Sumber))
		if sumberLabel == "" {
			sumberLabel = "api"
		}
		donatur := "Donatur LAZ Harfa"
		if sumberLabel == "online" {
			donatur = "Donatur Online Harfa"
		} else if sumberLabel == "offline" {
			donatur = "Donatur Offline Harfa"
		}
		catatan := security.SanitizeText(strings.TrimSpace(firstNonEmpty(item.Program, item.Pos)+" ["+sumberLabel+"]"), 250)

		canonicalKode, isSpecial, err := s.LookupSpecialDutaKodeWilayah(ctx, idKode)
		if err != nil {
			summary.Skipped++
			continue
		}

		if isSpecial {
			if canonicalKode == "" {
				canonicalKode = idKode
			}
			hash := "HARFA-" + trxID
			if _, dup := specialByHash[hash]; !dup {
				specialOrder = append(specialOrder, hash)
			}
			specialByHash[hash] = specialRow{
				trxHash:      hash,
				kodeWilayah:  canonicalKode,
				kodeMitra:    idKode,
				programID:    programID,
				jenisKanonik: jenisKanonik,
				tanggal:      tanggal,
				donatur:      donatur,
				nominal:      nominal,
				catatan:      catatan,
			}
		} else {
			daerah := ""
			if item.Daerah != nil {
				daerah = strings.TrimSpace(*item.Daerah)
			}
			if daerah == "" {
				if mapped, exists := memberDaerahMap[strings.ToLower(idKode)]; exists {
					daerah = mapped
				} else {
					daerah = "BELUM_DIPETAKAN"
				}
			}
			regularRows = append(regularRows, regularRow{
				tanggal: tanggal,
				idDuta:  idKode,
				jenis:   jenisKanonik,
				donatur: donatur,
				nominal: nominal,
				daerah:  daerah,
			})
		}
	}

	// 3. Atomic reconcile in PostgreSQL
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		summary.Success = false
		summary.Error = err.Error()
		summary.Message = "Gagal memulai transaksi database: " + err.Error()
		return saveSummary(summary)
	}
	defer tx.Rollback(ctx)

	// 3a. Reconcile transaksi_khusus (ONLY sumber_data = 'API_HARFA' within [dari, sampai])
	type existingSpecial struct {
		nominal      int64
		jenisKanonik string
		programID    string
		tanggal      string
		catatan      string
	}
	existingMap := make(map[string]existingSpecial)
	exRows, err := tx.Query(ctx, `
		SELECT trx_hash, nominal, jenis_kanonik, program_id, tanggal, catatan
		FROM transaksi_khusus
		WHERE sumber_data = $1 AND tanggal >= $2 AND tanggal <= $3
	`, harfaSumberData, dari, sampai)
	if err != nil {
		summary.Success = false
		summary.Error = err.Error()
		summary.Message = "Gagal membaca data transaksi_khusus eksisting: " + err.Error()
		return saveSummary(summary)
	}
	for exRows.Next() {
		var h string
		var ex existingSpecial
		if exRows.Scan(&h, &ex.nominal, &ex.jenisKanonik, &ex.programID, &ex.tanggal, &ex.catatan) == nil {
			existingMap[h] = ex
		}
	}
	exRows.Close()

	newlyInserted := make([]specialRow, 0)
	updatedSpecial := make([]specialRow, 0)

	for _, hash := range specialOrder {
		sr := specialByHash[hash]
		// Pengaman B2: tandai [POTENSI-DOBEL] bila ada transaksi non-API_HARFA (mis. input manual)
		// dengan duta + nominal + tanggal (±1 hari) yang sama, tanpa memblokir data resmi Harfa.
		winStart, winEnd := harfaDateWindow1Day(sr.tanggal)
		var manualMatchCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM transaksi_khusus
			WHERE sumber_data <> $1
			  AND LOWER(laz_id) = 'harfa'
			  AND LOWER(kode_wilayah) = LOWER($2)
			  AND nominal = $3
			  AND tanggal >= $4 AND tanggal <= $5
		`, harfaSumberData, sr.kodeWilayah, sr.nominal, winStart, winEnd).Scan(&manualMatchCount); err == nil && manualMatchCount > 0 {
			if !strings.HasPrefix(sr.catatan, "[POTENSI-DOBEL]") {
				sr.catatan = security.SanitizeText("[POTENSI-DOBEL] "+sr.catatan, 250)
			}
		}

		ex, exists := existingMap[hash]
		if !exists {
			tag, err := tx.Exec(ctx, `
				INSERT INTO transaksi_khusus (
					trx_hash, laz_id, periode_id, kode_wilayah, kode_mitra_raw, program_id,
					jenis_raw, jenis_kanonik, tanggal, nama_donatur, nominal, lk, catatan, sumber_data, status, daerah
				)
				VALUES ($1,'HARFA',$2,$3,$4,$5,$6,$7,$8,$9,$10,'',$11,$12,'VERIFIED',$13)
				ON CONFLICT (trx_hash) DO UPDATE SET
					program_id = EXCLUDED.program_id,
					jenis_raw = EXCLUDED.jenis_raw,
					jenis_kanonik = EXCLUDED.jenis_kanonik,
					tanggal = EXCLUDED.tanggal,
					nominal = EXCLUDED.nominal,
					catatan = EXCLUDED.catatan,
					updated_at = NOW()
				WHERE transaksi_khusus.sumber_data = $12
			`, sr.trxHash, harfaDefaultPeriodeID, sr.kodeWilayah, sr.kodeMitra, sr.programID,
				sr.jenisKanonik, sr.jenisKanonik, sr.tanggal, sr.donatur, sr.nominal,
				sr.catatan, harfaSumberData, DaerahWilayahBanten)
			if err != nil {
				summary.Success = false
				summary.Error = err.Error()
				summary.Message = "Gagal menyimpan transaksi khusus Harfa: " + err.Error()
				return saveSummary(summary)
			}
			if tag.RowsAffected() > 0 {
				summary.SpecialInserted++
				newlyInserted = append(newlyInserted, sr)
			}
		} else if ex.nominal != sr.nominal || ex.jenisKanonik != sr.jenisKanonik || ex.programID != sr.programID || ex.tanggal != sr.tanggal || ex.catatan != sr.catatan {
			if _, err := tx.Exec(ctx, `
				UPDATE transaksi_khusus
				SET program_id = $2, jenis_raw = $3, jenis_kanonik = $3, tanggal = $4, nominal = $5, catatan = $6, updated_at = NOW()
				WHERE trx_hash = $1 AND sumber_data = $7
			`, sr.trxHash, sr.programID, sr.jenisKanonik, sr.tanggal, sr.nominal, sr.catatan, harfaSumberData); err != nil {
				summary.Success = false
				summary.Error = err.Error()
				summary.Message = "Gagal memperbarui transaksi khusus Harfa: " + err.Error()
				return saveSummary(summary)
			}
			summary.SpecialUpdated++
			updatedSpecial = append(updatedSpecial, sr)
		}
	}

	deletedHashes := make([]string, 0)
	for existingHash := range existingMap {
		if _, stillPresent := specialByHash[existingHash]; !stillPresent {
			tag, err := tx.Exec(ctx, `
				DELETE FROM transaksi_khusus
				WHERE trx_hash = $1 AND sumber_data = $2
			`, existingHash, harfaSumberData)
			if err != nil {
				summary.Success = false
				summary.Error = err.Error()
				summary.Message = "Gagal menghapus transaksi khusus Harfa yang dibatalkan: " + err.Error()
				return saveSummary(summary)
			}
			if tag.RowsAffected() > 0 {
				summary.SpecialDeleted++
				deletedHashes = append(deletedHashes, existingHash)
			}
		}
	}

	// 3b. Reconcile rekap_penghimpunan (ONLY batch_id = 'HARFA-SYNC' within [dari, sampai])
	if _, err := tx.Exec(ctx, `
		DELETE FROM rekap_penghimpunan
		WHERE batch_id = $1 AND tanggal_update >= $2 AND tanggal_update <= $3
	`, harfaRekapBatchID, dari, sampai); err != nil {
		summary.Success = false
		summary.Error = err.Error()
		summary.Message = "Gagal membersihkan periode rekap Harfa: " + err.Error()
		return saveSummary(summary)
	}

	for _, rr := range regularRows {
		// Pengaman B2 (Duta Daerah): tandai [POTENSI-DOBEL] bila ada transaksi non-HARFA-SYNC
		// (mis. input manual / impor CSV) untuk duta + nominal + tanggal (±1 hari) yang sama.
		winStart, winEnd := harfaDateWindow1Day(rr.tanggal)
		var manualRekapCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM rekap_penghimpunan
			WHERE batch_id <> $1
			  AND LOWER(lembaga_zakat) = 'harfa'
			  AND LOWER(id_duta_lembaga) = LOWER($2)
			  AND nominal_terkumpul = $3
			  AND tanggal_update >= $4 AND tanggal_update <= $5
		`, harfaRekapBatchID, rr.idDuta, rr.nominal, winStart, winEnd).Scan(&manualRekapCount); err == nil && manualRekapCount > 0 {
			if !strings.HasPrefix(rr.donatur, "[POTENSI-DOBEL]") {
				rr.donatur = security.SanitizeText("[POTENSI-DOBEL] "+rr.donatur, 100)
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO rekap_penghimpunan (
				tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan,
				nama_donatur, nominal_terkumpul, batch_id, daerah
			)
			VALUES ($1, 'HARFA', $2, $3, $4, $5, $6, $7)
		`, rr.tanggal, rr.idDuta, rr.jenis, rr.donatur, rr.nominal, harfaRekapBatchID, rr.daerah); err != nil {
			summary.Success = false
			summary.Error = err.Error()
			summary.Message = "Gagal menyimpan rekap daerah Harfa: " + err.Error()
			return saveSummary(summary)
		}
		summary.RegularSynced++
	}

	// 3c. Mirror updates & deletes to shared LAZMitra `transaksi` table if present in this DB
	if len(updatedSpecial) > 0 || len(deletedHashes) > 0 {
		var hasTransaksiTable bool
		_ = tx.QueryRow(ctx, `SELECT to_regclass('public.transaksi') IS NOT NULL`).Scan(&hasTransaksiTable)
		if hasTransaksiTable {
			for _, sr := range updatedSpecial {
				_, _ = tx.Exec(ctx, `
					UPDATE transaksi
					SET nominal = $2, jenis_raw = $3, tanggal = $4, catatan = $5
					WHERE trx_hash = $1
				`, sr.trxHash, sr.nominal, sr.jenisKanonik, sr.tanggal, sr.catatan)
			}
			if len(deletedHashes) > 0 {
				_, _ = tx.Exec(ctx, `DELETE FROM transaksi WHERE trx_hash = ANY($1)`, deletedHashes)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		summary.Success = false
		summary.Error = err.Error()
		summary.Message = "Gagal commit transaksi database: " + err.Error()
		return saveSummary(summary)
	}

	// 4. Forward newly inserted Duta Wilayah transactions to lazmitra.my.id/api/webhook/donasi
	//    so they appear immediately in lazmitra.my.id and trigger realtime /live broadcast.
	if s.LazmitraSyncEnabled && s.LazmitraWebhookURL != "" && len(newlyInserted) > 0 {
		for _, sr := range newlyInserted {
			fwd := s.forwardToLazmitra(ctx, map[string]any{
				"trx_hash":     sr.trxHash,
				"laz_id":       "HARFA",
				"kode_wilayah": sr.kodeWilayah,
				"kode_mitra":   sr.kodeMitra,
				"daerah":       DaerahWilayahBanten,
				"program_id":   mapProgramIDToLazmitra(sr.programID),
				"jenis":        sr.jenisKanonik,
				"jenis_raw":    sr.jenisKanonik,
				"tanggal":      sr.tanggal,
				"nama_donatur": sr.donatur,
				"nominal":      sr.nominal,
				"lk":           "",
				"catatan":      sr.catatan,
				"status":       "VERIFIED",
			})
			if st, _ := fwd["status"].(string); st == "FORWARDED" {
				summary.LazmitraForwarded++
			}
		}
	}

	summary.Success = true
	summary.Message = fmt.Sprintf(
		"Sinkron LAZ Harfa (%s s.d. %s) selesai: %d ditarik | Wilayah +%d / ~%d / -%d (forward LAZMitra: %d) | Daerah: %d | Lewati: %d.",
		dari, sampai, summary.Fetched,
		summary.SpecialInserted, summary.SpecialUpdated, summary.SpecialDeleted,
		summary.LazmitraForwarded, summary.RegularSynced, summary.Skipped,
	)
	log.Printf("[HARFA-SYNC] %s", summary.Message)
	return saveSummary(summary)
}

func (s *Service) fetchAllHarfaTransaksi(ctx context.Context, apiURL, apiKey, dari, sampai string) ([]harfaTransaksiItem, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	all := make([]harfaTransaksiItem, 0)
	const maxPages = 100

	for page := 1; page <= maxPages; page++ {
		q := url.Values{}
		q.Set("dari", dari)
		q.Set("sampai", sampai)
		q.Set("page", strconv.Itoa(page))
		q.Set("per_page", "500")
		q.Set("_t", strconv.FormatInt(time.Now().UnixNano(), 10))

		endpoint := apiURL + "/transaksi?" + q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("buat request halaman %d: %w", page, err)
		}
		req.Header.Set("X-API-Key", apiKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("User-Agent", "KitaDutaPortal/1.0 (+https://kitaduta.lazmitra.my.id)")

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("request halaman %d gagal: %w", page, err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("baca respons halaman %d gagal: %w", page, readErr)
		}

		var parsed harfaTransaksiPageResp
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("parse JSON halaman %d (HTTP %d): %w", page, resp.StatusCode, err)
		}
		if resp.StatusCode != http.StatusOK || !parsed.Success {
			errMsg := firstNonEmpty(parsed.Error, parsed.Message, fmt.Sprintf("HTTP %d", resp.StatusCode))
			return nil, fmt.Errorf("API Harfa menolak halaman %d: %s", page, errMsg)
		}

		all = append(all, parsed.Data...)
		if parsed.TotalPage <= page || len(parsed.Data) == 0 {
			break
		}
	}

	return all, nil
}

// StartHarfaScheduler runs periodic LAZ Harfa pull-sync in the background.
// Re-reads config dynamically on each tick so changes in Tab 5 take effect without restart.
func (s *Service) StartHarfaScheduler(ctx context.Context) {
	go func() {
		// Wait 30 seconds after server boot before first check
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}

		for {
			cfg := s.ResolveHarfaConfig(ctx)
			interval := time.Duration(cfg.IntervalMin) * time.Minute
			if interval < 15*time.Minute {
				interval = 60 * time.Minute
			}

			if cfg.Enabled && cfg.HasKey {
				syncCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
				s.SyncHarfaTransactions(syncCtx, "", "")
				cancel()
			}

			select {
			case <-ctx.Done():
				return
			case <-time.After(interval):
			}
		}
	}()
}
