package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

var (
	ErrAPIKeyNotConfigured = errors.New("REST API Key belum dikonfigurasi. Isi di Tab 5 → Pengaturan Sistem → REST API Key.")
	ErrAPIKeyInvalid       = errors.New("REST API Key tidak valid atau tidak diberikan.")
)

func (s *Service) APIAuthCheck(ctx context.Context, inputKey string) error {
	cfg := s.ReadWaConfig(ctx)
	restKey := strings.TrimSpace(cfg.RestApiKey)
	if restKey == "" {
		return ErrAPIKeyNotConfigured
	}
	inKey := strings.TrimSpace(inputKey)
	if len(inKey) != len(restKey) || subtle.ConstantTimeCompare([]byte(inKey), []byte(restKey)) != 1 {
		return ErrAPIKeyInvalid
	}
	return nil
}

func (s *Service) APIGetStats(ctx context.Context, daerah ...string) (map[string]any, error) {
	scope := ""
	if len(daerah) > 0 {
		scope = CanonicalDaerahOrWilayah(daerah[0])
	}
	data, err := s.buildAdminDashboardInternal(ctx, true, "", scope)
	if err != nil {
		return nil, err
	}
	scopeLabel := scope
	if scopeLabel == "" {
		scopeLabel = "ALL"
	}
	return map[string]any{
		"success":  true,
		"kab_kota": scopeLabel,
		"daerah":   scopeLabel,
		"data": map[string]any{
			"totalMember":    len(data.Members),
			"totalGlobal":    data.TotalGlobal,
			"globalPerJenis": data.GlobalPerJenis,
			"pembagianHasil": data.PembagianHasil,
			"totalLembaga":   len(data.LembagaList),
		},
	}, nil
}

func (s *Service) APIGetMember(ctx context.Context, idDuta, lembaga string) (map[string]any, error) {
	idDuta = strings.TrimSpace(idDuta)
	lembaga = strings.TrimSpace(lembaga)
	if idDuta == "" {
		return map[string]any{"success": false, "error": "Parameter id_duta wajib diisi."}, nil
	}

	// Targeted single-member query instead of loading full AdminDashboardData (BUG-14)
	var mNama, mIdDuta, mLembaga, mDaerah string
	var mTarget int64
	var err error
	if lembaga != "" {
		err = s.Pool.QueryRow(ctx, `
			SELECT nama_lengkap, id_duta_lembaga, lembaga_zakat, COALESCE(daerah, ''), target_pribadi
			FROM data_member
			WHERE LOWER(id_duta_lembaga) = LOWER($1) AND LOWER(lembaga_zakat) = LOWER($2)
			ORDER BY id ASC
			LIMIT 1
		`, idDuta, lembaga).Scan(&mNama, &mIdDuta, &mLembaga, &mDaerah, &mTarget)
	} else {
		err = s.Pool.QueryRow(ctx, `
			SELECT nama_lengkap, id_duta_lembaga, lembaga_zakat, COALESCE(daerah, ''), target_pribadi
			FROM data_member
			WHERE LOWER(id_duta_lembaga) = LOWER($1)
			ORDER BY id ASC
			LIMIT 1
		`, idDuta).Scan(&mNama, &mIdDuta, &mLembaga, &mDaerah, &mTarget)
	}
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return map[string]any{"success": false, "error": "Member tidak ditemukan."}, nil
		}
		return nil, err
	}

	jenisConfigs := s.ReadJenisConfigs(ctx)
	visibleSet := VisibleJenisSet(jenisConfigs)
	_, targetDaerahMap := s.ReadTargetDaerahConfigs(ctx)
	effectiveTarget := ResolveMemberTarget(targetDaerahMap, mDaerah, mTarget)

	var terkumpul int64
	rRows, err := s.Pool.Query(ctx, `
		SELECT jenis_penghimpunan, nominal_terkumpul
		FROM rekap_penghimpunan
		WHERE LOWER(id_duta_lembaga) = LOWER($1)
		  AND (LOWER(lembaga_zakat) = LOWER($2) OR UPPER(TRIM(lembaga_zakat)) IN ('SPM', 'ADARA', 'MDR', 'ADARA RELIEF', 'ADARA RELIEF INTERNATIONAL', 'MANDIRI', 'MANDIRI (LK)', 'LK-01', 'LK01', 'LK-02', 'LK02', 'LM-01', 'LM01'))
		  AND nominal_terkumpul > 0
	`, mIdDuta, mLembaga)
	if err != nil {
		return nil, err
	}
	for rRows.Next() {
		var jRaw string
		var nom int64
		if err := rRows.Scan(&jRaw, &nom); err != nil {
			continue
		}
		j := strings.TrimSpace(jRaw)
		if j == "" {
			j = "Infak Sedekah"
		}
		if _, canon, _, ok := ResolveJenisFromConfigs(jenisConfigs, j); ok {
			j = canon
		}
		if visibleSet[strings.ToLower(j)] {
			terkumpul += nom
		}
	}
	rRows.Close()

	var persen float64
	if effectiveTarget > 0 {
		persen = (float64(terkumpul) / float64(effectiveTarget)) * 100.0
		if persen > 100 {
			persen = 100
		}
	}
	return map[string]any{
		"success": true,
		"data": map[string]any{
			"nama":          strings.TrimSpace(mNama),
			"idDuta":        strings.TrimSpace(mIdDuta),
			"lembaga":       strings.TrimSpace(mLembaga),
			"daerah":        strings.TrimSpace(mDaerah),
			"terkumpul":     terkumpul,
			"targetPribadi": effectiveTarget,
			"persentase":    persen,
		},
	}, nil
}

type APIAddPenghimpunanReq struct {
	IdDuta       string          `json:"id_duta"`
	Lembaga      string          `json:"lembaga"`
	Jenis        string          `json:"jenis"`
	Nominal      model.FlexFloat `json:"nominal"`
	Donatur      string          `json:"donatur"`
	Tanggal      string          `json:"tanggal"`
	Daerah       string          `json:"daerah"`
	KotaKab      string          `json:"kota_kab"`
	KirimNotifWa any             `json:"kirim_notif_wa"`
}

func (s *Service) lookupMemberDaerah(ctx context.Context, lembaga, idDuta string) string {
	var d string
	err := s.Pool.QueryRow(ctx, `
		SELECT daerah FROM data_member
		WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2)
		LIMIT 1
	`, lembaga, idDuta).Scan(&d)
	if err != nil {
		return ""
	}
	return CanonicalDaerah(d)
}

func (s *Service) resolveNonKhususDaerah(ctx context.Context, lembaga, idDuta, rawDaerah string) (string, string, string) {
	clean := strings.TrimSpace(rawDaerah)
	if clean != "" {
		canon := CanonicalDaerah(clean)
		if canon == "" {
			return "", "", "Daerah tidak valid: " + clean + ". Gunakan salah satu dari 8 daerah resmi Banten."
		}
		return canon, "", ""
	}
	if memberDaerah := s.lookupMemberDaerah(ctx, lembaga, idDuta); memberDaerah != "" {
		return memberDaerah, "", ""
	}
	return DaerahBelumDipetakan, "Daerah tidak dikirim dan id_kode belum terdaftar di data_member; disimpan sebagai 'BELUM_DIPETAKAN' untuk rekonsiliasi.", ""
}

func toBool(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case string:
		return strings.EqualFold(strings.TrimSpace(val), "true")
	default:
		return false
	}
}

func (s *Service) APIAddPenghimpunan(ctx context.Context, req APIAddPenghimpunanReq) (map[string]any, error) {
	idDuta := security.SanitizeText(req.IdDuta, 40)
	lembaga := security.SanitizeText(req.Lembaga, 80)
	jenis := security.SanitizeText(req.Jenis, 60)
	nominal := int64(req.Nominal)
	donatur := security.SanitizeText(req.Donatur, 100)
	if donatur == "" {
		donatur = "Akumulasi API"
	}
	sendWa := toBool(req.KirimNotifWa)

	if idDuta == "" {
		return map[string]any{"success": false, "error": "Field id_duta wajib diisi."}, nil
	}
	if lembaga == "" {
		return map[string]any{"success": false, "error": "Field lembaga wajib diisi."}, nil
	}
	if jenis == "" {
		return map[string]any{"success": false, "error": "Field jenis wajib diisi."}, nil
	}
	if nominal <= 0 || nominal > maxReasonableNominal {
		return map[string]any{"success": false, "error": "Field nominal harus lebih dari 0 dan dalam batas wajar."}, nil
	}

	if !IsLKName(lembaga) {
		var lbgCount int
		if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM target_lembaga WHERE LOWER(lembaga_zakat) = LOWER($1)`, lembaga).Scan(&lbgCount); err != nil {
			return nil, err
		}
		if lbgCount == 0 {
			return map[string]any{"success": false, "error": "Lembaga tidak terdaftar: " + lembaga}, nil
		}
	}
	var memberCount int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM data_member
		WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2)
	`, lembaga, idDuta).Scan(&memberCount); err != nil {
		return nil, err
	}
	if memberCount == 0 {
		return map[string]any{"success": false, "error": fmt.Sprintf("ID Duta %s tidak terdaftar pada lembaga %s.", idDuta, lembaga)}, nil
	}

	jenisConfigs := s.ReadJenisConfigs(ctx)
	_, jenisCanonical, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenis)
	if !ok {
		return map[string]any{
			"success":     false,
			"error":       "Jenis penghimpunan tidak valid.",
			"valid_jenis": AllJenisNames(jenisConfigs),
		}, nil
	}

	rawDaerah := security.SanitizeText(firstNonEmpty(req.Daerah, req.KotaKab), 60)
	daerahFinal, daerahWarn, daerahErr := s.resolveNonKhususDaerah(ctx, lembaga, idDuta, rawDaerah)
	if daerahErr != "" {
		return map[string]any{
			"success":      false,
			"error":        daerahErr,
			"valid_daerah": DaftarDaerah,
		}, nil
	}

	now := time.Now().In(s.Timezone)
	tanggal := security.SanitizeText(req.Tanggal, 30)
	if tanggal == "" {
		tanggal = now.Format("2006-01-02")
	}
	batchId := fmt.Sprintf("API-%s-%03d", now.Format("20060102-150405"), now.Nanosecond()/1e6)

	_, err := s.Pool.Exec(ctx, `
		INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, tanggal, lembaga, idDuta, jenisCanonical, donatur, nominal, batchId, daerahFinal)
	if err != nil {
		return nil, err
	}

	rewardSplitCfg := s.ReadRewardAndSplitConfig(ctx)
	porsi := rewardSplitCfg.PembagianAkad[jenisCanonical]
	hakDaerahNom := int64(math.Round((float64(nominal) * float64(porsi.Daerah)) / 100.0))
	outboundRes := s.PushHakDaerahOutbound(ctx, daerahFinal, []HakDaerahTxItem{{
		Tanggal:          FormatDateDisplay(tanggal),
		Lembaga:          lembaga,
		IdDuta:           idDuta,
		Jenis:            jenisCanonical,
		Donatur:          donatur,
		Nominal:          nominal,
		PersenDaerah:     float64(porsi.Daerah),
		NominalHakDaerah: hakDaerahNom,
		BatchId:          batchId,
	}}, false)

	notifStatus := model.WaReport{Sent: 0, Failed: 0, Skipped: true}
	if sendWa {
		updated, err := s.BuildAdminDashboardData(ctx)
		if err == nil {
			targets := make([]model.AdminMemberItem, 0)
			for _, m := range updated.Members {
				if strings.EqualFold(m.IdDuta, idDuta) && strings.EqualFold(m.Lembaga, lembaga) {
					targets = append(targets, m)
				}
			}
			if len(targets) > 0 {
				notifStatus = BroadcastCapaianToMembersWithDaerahTpl(s.ReadWaConfig(ctx), s.ReadWaGatewayDaerahMap(ctx), s.ReadDaerahSettingsMap(ctx), rewardSplitCfg, s.Timezone, targets, updated.TotalGlobal)
			}
		}
	}

	resp := map[string]any{
		"success":      true,
		"message":      "Data penghimpunan berhasil ditambahkan.",
		"batchId":      batchId,
		"outboundSync": outboundRes,
		"data": map[string]any{
			"tanggal": tanggal,
			"lembaga": lembaga,
			"id_duta": idDuta,
			"daerah":  daerahFinal,
			"jenis":   jenisCanonical,
			"nominal": nominal,
			"donatur": donatur,
		},
		"notifikasi_wa": notifStatus,
	}
	if daerahWarn != "" {
		resp["warning"] = daerahWarn
	}
	return resp, nil
}

type APIBatchRecord struct {
	IdDuta  string          `json:"id_duta"`
	Jenis   string          `json:"jenis"`
	Nominal model.FlexFloat `json:"nominal"`
	Donatur string          `json:"donatur"`
	Tanggal string          `json:"tanggal"`
	Daerah  string          `json:"daerah"`
	KotaKab string          `json:"kota_kab"`
}

type APIAddPenghimpunanBatchReq struct {
	Lembaga      string           `json:"lembaga"`
	Daerah       string           `json:"daerah"`
	KotaKab      string           `json:"kota_kab"`
	Records      []APIBatchRecord `json:"records"`
	KirimNotifWa any              `json:"kirim_notif_wa"`
}

func (s *Service) APIAddPenghimpunanBatch(ctx context.Context, req APIAddPenghimpunanBatchReq) (map[string]any, error) {
	lembaga := security.SanitizeText(req.Lembaga, 80)
	if lembaga == "" {
		return map[string]any{"success": false, "error": "Field lembaga wajib diisi."}, nil
	}
	if len(req.Records) == 0 {
		return map[string]any{"success": false, "error": "Field records harus berupa array dan tidak boleh kosong."}, nil
	}
	if len(req.Records) > 500 {
		return map[string]any{"success": false, "error": "Maksimum 500 record per batch request."}, nil
	}

	now := time.Now().In(s.Timezone)
	today := now.Format("2006-01-02")
	batchId := "APIBATCH-" + now.Format("20060102-150405")
	sendWa := toBool(req.KirimNotifWa)

	defaultDaerah := security.SanitizeText(firstNonEmpty(req.Daerah, req.KotaKab), 60)

	type validRow struct {
		tanggal, idDuta, jenis, donatur, daerah string
		nominal                                 int64
	}
	errs := make([]map[string]any, 0)
	validRows := make([]validRow, 0, len(req.Records))
	affectedIds := make(map[string]bool)

	jenisConfigs := s.ReadJenisConfigs(ctx)
	for idx, r := range req.Records {
		idDuta := security.SanitizeText(r.IdDuta, 40)
		jenis := security.SanitizeText(r.Jenis, 60)
		nominal := int64(r.Nominal)
		donatur := security.SanitizeText(r.Donatur, 100)
		if donatur == "" {
			donatur = "Akumulasi API"
		}
		tanggal := security.SanitizeText(r.Tanggal, 30)
		if tanggal == "" {
			tanggal = today
		}
		rawDaerah := security.SanitizeText(firstNonEmpty(r.Daerah, r.KotaKab, defaultDaerah), 60)

		if idDuta == "" {
			errs = append(errs, map[string]any{"index": idx, "error": "id_duta kosong"})
			continue
		}
		if jenis == "" {
			errs = append(errs, map[string]any{"index": idx, "error": "jenis kosong"})
			continue
		}
		if nominal <= 0 {
			errs = append(errs, map[string]any{"index": idx, "error": "nominal harus > 0"})
			continue
		}
		_, jenisCanonical, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenis)
		if !ok {
			errs = append(errs, map[string]any{"index": idx, "error": "jenis tidak valid: " + jenis})
			continue
		}
		daerahFinal, _, daerahErr := s.resolveNonKhususDaerah(ctx, lembaga, idDuta, rawDaerah)
		if daerahErr != "" {
			errs = append(errs, map[string]any{"index": idx, "error": daerahErr})
			continue
		}

		affectedIds[strings.ToLower(idDuta)] = true
		validRows = append(validRows, validRow{
			tanggal: tanggal,
			idDuta:  idDuta,
			jenis:   jenisCanonical,
			donatur: donatur,
			daerah:  daerahFinal,
			nominal: nominal,
		})
	}

	if len(validRows) == 0 {
		return map[string]any{
			"success": false,
			"error":   "Semua record gagal validasi.",
			"errors":  errs,
		}, nil
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	for _, vr := range validRows {
		if _, err := tx.Exec(ctx, `
			INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, vr.tanggal, lembaga, vr.idDuta, vr.jenis, vr.donatur, vr.nominal, batchId, vr.daerah); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	notifStatus := model.WaReport{Sent: 0, Failed: 0, Skipped: true}
	if sendWa {
		updated, err := s.BuildAdminDashboardData(ctx)
		if err == nil {
			targets := make([]model.AdminMemberItem, 0)
			for _, m := range updated.Members {
				if strings.EqualFold(m.Lembaga, lembaga) && affectedIds[strings.ToLower(m.IdDuta)] {
					targets = append(targets, m)
				}
			}
			if len(targets) > 0 {
				notifStatus = BroadcastCapaianToMembersWithDaerahTpl(s.ReadWaConfig(ctx), s.ReadWaGatewayDaerahMap(ctx), s.ReadDaerahSettingsMap(ctx), s.ReadRewardAndSplitConfig(ctx), s.Timezone, targets, updated.TotalGlobal)
			}
		}
	}

	return map[string]any{
		"success":       true,
		"message":       fmt.Sprintf("%d record berhasil ditambahkan.", len(validRows)),
		"batchId":       batchId,
		"importedCount": len(validRows),
		"errorCount":    len(errs),
		"errors":        errs,
		"notifikasi_wa": notifStatus,
	}, nil
}

// IsSpecialDutaCode determines whether id_kode belongs to Duta Khusus:
// Strictly exact full-code match in whitelist_duta_khusus (aktif = TRUE) on either
// kode_wilayah or kode_mitra (so RUMAHZAKAT codes like 9032436000001..7 also match).
func (s *Service) IsSpecialDutaCode(ctx context.Context, idKode string) (bool, error) {
	_, ok, err := s.LookupSpecialDutaKodeWilayah(ctx, idKode)
	return ok, err
}

// LookupSpecialDutaKodeWilayah returns the canonical kode_wilayah from whitelist_duta_khusus
// if idKode matches either kode_wilayah or kode_mitra (case-insensitive, exact match).
func (s *Service) LookupSpecialDutaKodeWilayah(ctx context.Context, idKode string) (string, bool, error) {
	clean := strings.TrimSpace(idKode)
	if clean == "" {
		return "", false, nil
	}
	var kodeWilayah string
	err := s.Pool.QueryRow(ctx, `
		SELECT kode_wilayah FROM whitelist_duta_khusus
		WHERE aktif = TRUE
		  AND (LOWER(kode_wilayah) = LOWER($1)
		       OR (TRIM(kode_mitra) <> '' AND LOWER(kode_mitra) = LOWER($1)))
		LIMIT 1
	`, clean).Scan(&kodeWilayah)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return "", false, nil
		}
		return "", false, err
	}
	return strings.TrimSpace(kodeWilayah), true, nil
}

type APIInputTransaksiReq struct {
	IdKode       string          `json:"id_kode"`
	IdDuta       string          `json:"id_duta"`
	KodeWilayah  string          `json:"kode_wilayah"`
	Lembaga      string          `json:"lembaga"`
	LazId        string          `json:"laz_id"`
	Jenis        string          `json:"jenis"`
	ProgramId    string          `json:"program_id"`
	Nominal      model.FlexFloat `json:"nominal"`
	NamaDonatur  string          `json:"nama_donatur"`
	Donatur      string          `json:"donatur"`
	Tanggal      string          `json:"tanggal"`
	Daerah       string          `json:"daerah"`
	KotaKab      string          `json:"kota_kab"`
	Catatan      string          `json:"catatan"`
	Status       string          `json:"status"`
	PeriodeId    string          `json:"periode_id"`
	Lk           string          `json:"lk"`
	TrxHash      string          `json:"trx_hash"`
	KirimNotifWa any             `json:"kirim_notif_wa"`
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func buildUnifiedTrxHash(lembaga, idKode, programId, tanggal, donatur string, nominal int64, suffix string) string {
	raw := fmt.Sprintf("%s|%s|%s|%s|%s|%d|%s", lembaga, idKode, programId, tanggal, donatur, nominal, suffix)
	sum := sha256.Sum256([]byte(raw))
	return "TRX-" + hex.EncodeToString(sum[:16])
}

func mapProgramIDToLazmitra(programID string) string {
	switch strings.ToLower(strings.TrimSpace(programID)) {
	case "zakat_fitrah", "fitrah":
		return "fitrah"
	case "zakat_maal", "maal":
		return "maal"
	case "profesi":
		return "profesi"
	case "fidyah":
		return "fidyah"
	case "infak_sedekah", "sedekah":
		return "sedekah"
	case "infak_terikat", "infak_terikat_daerah":
		return "infak_terikat"
	case "infak_palestina", "palestina", "dunia_islam":
		return "dunia_islam"
	default:
		return strings.TrimSpace(programID)
	}
}

func (s *Service) forwardToLazmitra(ctx context.Context, payload map[string]any) map[string]any {
	if !s.LazmitraSyncEnabled || strings.TrimSpace(s.LazmitraWebhookURL) == "" {
		return map[string]any{
			"status":  "SKIPPED",
			"message": "Auto-forward LAZMitra dinonaktifkan.",
		}
	}

	rawBody, err := json.Marshal(payload)
	if err != nil {
		return map[string]any{
			"status": "FAILED",
			"error":  "Gagal serialisasi payload LAZMitra: " + err.Error(),
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.LazmitraWebhookURL, bytes.NewReader(rawBody))
	if err != nil {
		return map[string]any{
			"status": "FAILED",
			"error":  "URL webhook LAZMitra tidak valid: " + err.Error(),
		}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if s.LazmitraWebhookSecret != "" {
		httpReq.Header.Set("X-Webhook-Secret", s.LazmitraWebhookSecret)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		log.Printf("[LAZMITRA-FORWARD] Gagal kirim ke %s: %v", s.LazmitraWebhookURL, err)
		return map[string]any{
			"status": "FAILED",
			"error":  err.Error(),
		}
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var respJSON map[string]any
	_ = json.Unmarshal(respBytes, &respJSON)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errMsg := fmt.Sprintf("HTTP %d", resp.StatusCode)
		if e, ok := respJSON["error"].(string); ok && e != "" {
			errMsg = e
		}
		log.Printf("[LAZMITRA-FORWARD] Ditolak oleh %s (%s)", s.LazmitraWebhookURL, errMsg)
		return map[string]any{
			"status":      "FAILED",
			"http_status": resp.StatusCode,
			"error":       errMsg,
		}
	}

	out := map[string]any{
		"status":      "FORWARDED",
		"http_status": resp.StatusCode,
	}
	if ins, ok := respJSON["inserted"]; ok {
		out["inserted"] = ins
	}
	if skp, ok := respJSON["skipped"]; ok {
		out["skipped"] = skp
	}
	return out
}

// APIInputTransaksi routes a transaction automatically by id_kode:
// - Special duta (whitelist_duta_khusus exact match or BANTEN/BNTN) -> transaksi_khusus
// - Non-special duta -> rekap_penghimpunan (kitaduta.lazmitra.my.id)
func (s *Service) APIInputTransaksi(ctx context.Context, req APIInputTransaksiReq) (map[string]any, error) {
	idKode := security.SanitizeText(firstNonEmpty(req.IdKode, req.KodeWilayah, req.IdDuta), 80)
	lembaga := security.SanitizeText(firstNonEmpty(req.Lembaga, req.LazId), 80)
	rawJenis := security.SanitizeText(firstNonEmpty(req.Jenis, req.ProgramId), 60)
	nominal := int64(req.Nominal)
	donatur := security.SanitizeText(firstNonEmpty(req.NamaDonatur, req.Donatur, "Hamba Allah"), 120)
	catatan := security.SanitizeText(req.Catatan, 250)
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status != "PERLU_CEK" {
		status = "VERIFIED"
	}
	periodeId := security.SanitizeText(firstNonEmpty(req.PeriodeId, "RAMADHAN_1448H"), 60)
	lk := security.SanitizeText(req.Lk, 40)
	sendWa := toBool(req.KirimNotifWa)

	if idKode == "" {
		return map[string]any{"success": false, "error": "Field id_kode (atau id_duta / kode_wilayah) wajib diisi."}, nil
	}
	if lembaga == "" {
		return map[string]any{"success": false, "error": "Field lembaga (atau laz_id) wajib diisi."}, nil
	}
	if rawJenis == "" {
		return map[string]any{"success": false, "error": "Field jenis (atau program_id) wajib diisi."}, nil
	}
	if nominal <= 0 || nominal > maxReasonableNominal {
		return map[string]any{"success": false, "error": "Field nominal harus lebih dari 0 dan dalam batas wajar."}, nil
	}

	jenisConfigs := s.ReadJenisConfigs(ctx)
	programID, jenisKanonik, _, ok := ResolveJenisFromConfigs(jenisConfigs, rawJenis)
	if !ok {
		return map[string]any{
			"success":     false,
			"error":       "Jenis/program penghimpunan tidak valid: " + rawJenis,
			"valid_jenis": AllJenisNames(jenisConfigs),
		}, nil
	}

	now := time.Now().In(s.Timezone)
	tanggal := security.SanitizeText(req.Tanggal, 30)
	if tanggal == "" {
		tanggal = now.Format("2006-01-02")
	}

	rawDaerah := security.SanitizeText(firstNonEmpty(req.Daerah, req.KotaKab), 60)

	canonicalKodeWilayah, isSpecial, err := s.LookupSpecialDutaKodeWilayah(ctx, idKode)
	if err != nil {
		return nil, err
	}

	if isSpecial {
		if canonicalKodeWilayah == "" {
			canonicalKodeWilayah = idKode
		}
		daerahFinal := DaerahWilayahBanten
		daerahWarn := ""
		if rawDaerah != "" && !IsWilayahBantenAlias(rawDaerah) {
			daerahWarn = fmt.Sprintf("id_kode terdaftar sebagai Duta Khusus; daerah otomatis dikunci ke '%s' (input '%s' diabaikan).", DaerahWilayahBanten, rawDaerah)
			auditNote := fmt.Sprintf("[koreksi daerah: %s -> %s]", rawDaerah, DaerahWilayahBanten)
			if catatan == "" {
				catatan = auditNote
			} else {
				catatan = catatan + " " + auditNote
			}
			catatan = security.SanitizeText(catatan, 250)
		}

		trxHash := security.SanitizeText(req.TrxHash, 120)
		if trxHash == "" {
			trxHash = buildUnifiedTrxHash(lembaga, canonicalKodeWilayah, programID, tanggal, donatur, nominal, fmt.Sprintf("%d", now.UnixNano()))
		}
		tag, err := s.Pool.Exec(ctx, `
			INSERT INTO transaksi_khusus (
				trx_hash, laz_id, periode_id, kode_wilayah, kode_mitra_raw, program_id,
				jenis_raw, jenis_kanonik, tanggal, nama_donatur, nominal, lk, catatan, sumber_data, status, daerah
			)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'API_UNIFIED',$14,$15)
			ON CONFLICT (trx_hash) DO NOTHING
		`, trxHash, lembaga, periodeId, canonicalKodeWilayah, idKode, programID, jenisKanonik, jenisKanonik, tanggal, donatur, nominal, lk, catatan, status, daerahFinal)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			resp := map[string]any{
				"success":      true,
				"inserted":     false,
				"duplicate":    true,
				"message":      "Transaksi Duta Khusus dengan trx_hash ini sudah tercatat sebelumnya (duplikat dilewati).",
				"is_khusus":    true,
				"target_table": "transaksi_khusus",
				"trx_hash":     trxHash,
				"lazmitra_forward": map[string]any{
					"status":  "SKIPPED_DUPLICATE",
					"message": "Duplikat trx_hash tidak di-forward ulang ke LAZMitra.",
				},
			}
			if daerahWarn != "" {
				resp["warning"] = daerahWarn
			}
			return resp, nil
		}

		forwardRes := s.forwardToLazmitra(ctx, map[string]any{
			"trx_hash":     trxHash,
			"laz_id":       lembaga,
			"kode_wilayah": canonicalKodeWilayah,
			"kode_mitra":   idKode,
			"daerah":       daerahFinal,
			"program_id":   mapProgramIDToLazmitra(programID),
			"jenis":        jenisKanonik,
			"jenis_raw":    jenisKanonik,
			"tanggal":      tanggal,
			"nama_donatur": donatur,
			"nominal":      nominal,
			"lk":           lk,
			"catatan":      catatan,
			"status":       status,
		})

		resp := map[string]any{
			"success":          true,
			"inserted":         true,
			"duplicate":        false,
			"message":          "Transaksi Duta Khusus berhasil disimpan ke tabel khusus.",
			"is_khusus":        true,
			"target_table":     "transaksi_khusus",
			"trx_hash":         trxHash,
			"lazmitra_forward": forwardRes,
			"data": map[string]any{
				"id_kode":      canonicalKodeWilayah,
				"kode_mitra":   idKode,
				"lembaga":      lembaga,
				"daerah":       daerahFinal,
				"program_id":   programID,
				"jenis":        jenisKanonik,
				"nominal":      nominal,
				"nama_donatur": donatur,
				"tanggal":      tanggal,
				"status":       status,
				"catatan":      catatan,
			},
		}
		if daerahWarn != "" {
			resp["warning"] = daerahWarn
		}
		return resp, nil
	}

	// Non-special duta -> rekap_penghimpunan (kitaduta.lazmitra.my.id)
	lkCanon := CanonicalLK(lk)
	if lkCanon == "" && IsLKName(lembaga) {
		lkCanon = CanonicalLK(lembaga)
	}
	daerahFinal, daerahWarn, daerahErr := s.resolveNonKhususDaerah(ctx, lembaga, idKode, rawDaerah)
	if daerahErr != "" {
		return map[string]any{
			"success":      false,
			"error":        daerahErr,
			"valid_daerah": DaftarDaerah,
		}, nil
	}
	if daerahFinal == DaerahBelumDipetakan && (lkCanon != "" || IsLKName(lembaga)) {
		var memberDaerah string
		_ = s.Pool.QueryRow(ctx, `SELECT daerah FROM data_member WHERE LOWER(id_duta_lembaga) = LOWER($1) LIMIT 1`, idKode).Scan(&memberDaerah)
		if c := CanonicalDaerah(memberDaerah); c != "" {
			daerahFinal = c
			daerahWarn = ""
		}
	}

	batchId := fmt.Sprintf("API-%s-%03d", now.Format("20060102-150405"), now.Nanosecond()/1e6)
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah, lk)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, tanggal, lembaga, idKode, jenisKanonik, donatur, nominal, batchId, daerahFinal, lkCanon)
	if err != nil {
		return nil, err
	}

	rewardSplitCfg := s.ReadRewardAndSplitConfig(ctx)
	porsi := rewardSplitCfg.PembagianAkad[jenisKanonik]
	hakDaerahNom := int64(math.Round((float64(nominal) * float64(porsi.Daerah)) / 100.0))
	outboundRes := s.PushHakDaerahOutbound(ctx, daerahFinal, []HakDaerahTxItem{{
		Tanggal:          FormatDateDisplay(tanggal),
		Lembaga:          lembaga,
		Lk:               lkCanon,
		IdDuta:           idKode,
		Jenis:            jenisKanonik,
		Donatur:          donatur,
		Nominal:          nominal,
		PersenDaerah:     float64(porsi.Daerah),
		NominalHakDaerah: hakDaerahNom,
		BatchId:          batchId,
	}}, false)

	notifStatus := model.WaReport{Sent: 0, Failed: 0, Skipped: true}
	if sendWa {
		updated, err := s.BuildAdminDashboardData(ctx)
		if err == nil {
			targets := make([]model.AdminMemberItem, 0)
			for _, m := range updated.Members {
				if strings.EqualFold(m.IdDuta, idKode) && strings.EqualFold(m.Lembaga, lembaga) {
					targets = append(targets, m)
				}
			}
			if len(targets) == 0 && (lkCanon != "" || IsLKName(lembaga)) {
				for _, m := range updated.Members {
					if strings.EqualFold(m.IdDuta, idKode) && (daerahFinal == "" || daerahFinal == DaerahBelumDipetakan || strings.EqualFold(CanonicalDaerah(m.Daerah), daerahFinal)) {
						targets = append(targets, m)
						break
					}
				}
			}
			if len(targets) > 0 {
				notifStatus = BroadcastCapaianToMembersWithDaerahTpl(s.ReadWaConfig(ctx), s.ReadWaGatewayDaerahMap(ctx), s.ReadDaerahSettingsMap(ctx), rewardSplitCfg, s.Timezone, targets, updated.TotalGlobal)
			}
		}
	}

	resp := map[string]any{
		"success":      true,
		"message":      "Transaksi Duta Non-Khusus berhasil disimpan ke kitaduta (rekap_penghimpunan).",
		"is_khusus":    false,
		"target_table": "rekap_penghimpunan",
		"batchId":      batchId,
		"outboundSync": outboundRes,
		"data": map[string]any{
			"id_kode":      idKode,
			"lembaga":      lembaga,
			"lk":           lkCanon,
			"daerah":       daerahFinal,
			"program_id":   programID,
			"jenis":        jenisKanonik,
			"nominal":      nominal,
			"nama_donatur": donatur,
			"tanggal":      tanggal,
		},
		"notifikasi_wa": notifStatus,
	}
	if daerahWarn != "" {
		resp["warning"] = daerahWarn
	}
	return resp, nil
}

type APIInputTransaksiBatchReq struct {
	Lembaga      string                 `json:"lembaga"`
	LazId        string                 `json:"laz_id"`
	Daerah       string                 `json:"daerah"`
	KotaKab      string                 `json:"kota_kab"`
	Records      []APIInputTransaksiReq `json:"records"`
	KirimNotifWa any                    `json:"kirim_notif_wa"`
}

func (s *Service) APIInputTransaksiBatch(ctx context.Context, req APIInputTransaksiBatchReq) (map[string]any, error) {
	if len(req.Records) == 0 {
		return map[string]any{"success": false, "error": "Field records harus berupa array dan tidak boleh kosong."}, nil
	}
	if len(req.Records) > 500 {
		return map[string]any{"success": false, "error": "Maksimum 500 record per batch request."}, nil
	}

	defaultLembaga := security.SanitizeText(firstNonEmpty(req.Lembaga, req.LazId), 80)
	defaultDaerah := security.SanitizeText(firstNonEmpty(req.Daerah, req.KotaKab), 60)
	khususCount := 0
	nonKhususCount := 0
	errs := make([]map[string]any, 0)
	warnings := make([]map[string]any, 0)

	for idx, rec := range req.Records {
		if strings.TrimSpace(rec.Lembaga) == "" && strings.TrimSpace(rec.LazId) == "" {
			rec.Lembaga = defaultLembaga
		}
		if strings.TrimSpace(rec.Daerah) == "" && strings.TrimSpace(rec.KotaKab) == "" {
			rec.Daerah = defaultDaerah
		}
		if rec.KirimNotifWa == nil {
			rec.KirimNotifWa = req.KirimNotifWa
		}
		res, err := s.APIInputTransaksi(ctx, rec)
		if err != nil {
			errs = append(errs, map[string]any{"index": idx, "error": err.Error()})
			continue
		}
		if ok, _ := res["success"].(bool); !ok {
			errs = append(errs, map[string]any{"index": idx, "error": res["error"]})
			continue
		}
		if w, ok := res["warning"].(string); ok && w != "" {
			warnings = append(warnings, map[string]any{"index": idx, "warning": w})
		}
		if isK, _ := res["is_khusus"].(bool); isK {
			khususCount++
		} else {
			nonKhususCount++
		}
	}

	totalImported := khususCount + nonKhususCount
	if totalImported == 0 {
		return map[string]any{
			"success": false,
			"error":   "Semua record gagal validasi.",
			"errors":  errs,
		}, nil
	}

	out := map[string]any{
		"success":        true,
		"message":        fmt.Sprintf("%d record berhasil diproses (Khusus: %d, Non-Khusus: %d).", totalImported, khususCount, nonKhususCount),
		"importedCount":  totalImported,
		"khususCount":    khususCount,
		"nonKhususCount": nonKhususCount,
		"errorCount":     len(errs),
		"errors":         errs,
	}
	if len(warnings) > 0 {
		out["warningCount"] = len(warnings)
		out["warnings"] = warnings
	}
	return out, nil
}
