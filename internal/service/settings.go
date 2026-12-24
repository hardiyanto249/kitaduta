package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

func (s *Service) ReadWaConfig(ctx context.Context) model.WaConfig {
	cfg := model.WaConfig{
		Provider:          "starsender",
		NamaOrganisasi:    "ORGANISASI PENGELOLA DUTA ZAKAT",
		NamaKetua:         "Pimpinan Organisasi",
		IdOrganisasiTetap: "ORG-ZAKAT",
		TplCapaian:        DefaultTplCapaian,
		TplAktivasi:       DefaultTplAktivasi,
		TplAkun:           DefaultTplAkun,
		MasterLembaga:     DefaultMasterLembaga(),
	}

	rows, err := s.Pool.Query(ctx, `SELECT parameter, nilai FROM pengaturan_sistem`)
	if err != nil {
		return cfg
	}
	defer rows.Close()

	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch key {
		case "PROVIDER":
			if val != "" {
				cfg.Provider = strings.ToLower(val)
			}
		case "API_KEY":
			cfg.ApiKey = val
		case "REST_API_KEY":
			cfg.RestApiKey = val
		case "OUTBOUND_API_URL":
			cfg.OutboundApiUrl = val
		case "OUTBOUND_API_KEY":
			cfg.OutboundApiKey = val
		case "CUSTOM_ENDPOINT":
			cfg.CustomEndpoint = val
		case "URL_PORTAL":
			cfg.UrlPortal = val
		case "NAMA_ORGANISASI":
			if val != "" {
				cfg.NamaOrganisasi = val
			}
		case "NAMA_KETUA":
			if val != "" {
				cfg.NamaKetua = val
			}
		case "ID_ORGANISASI_TETAP":
			if val != "" {
				cfg.IdOrganisasiTetap = val
			}
		case "TPL_WA_CAPAIAN":
			if val != "" {
				cfg.TplCapaian = val
			}
		case "TPL_WA_AKTIVASI":
			if val != "" {
				cfg.TplAktivasi = val
			}
		case "TPL_WA_AKUN":
			if val != "" {
				cfg.TplAkun = val
			}
		case "MASTER_LEMBAGA_JSON":
			if val != "" {
				cfg.MasterLembaga = NormalizeMasterLembagaList(val)
			}
		}
	}
	return cfg
}

func (s *Service) ReadRewardAndSplitConfig(ctx context.Context) model.RewardSplitConfig {
	jenisConfigs := s.ReadJenisConfigs(ctx)
	pembagian := make(map[string]model.SplitAkad, len(jenisConfigs))
	for _, j := range jenisConfigs {
		pembagian[j.Nama] = model.SplitAkad{
			Laz:     j.PersenLaz,
			Daerah:  j.PersenDaerah,
			Wilayah: j.PersenWilayah,
		}
	}

	cfg := model.RewardSplitConfig{
		RewardMinNominal: 5000000,
		RewardPersen:     5,
		PembagianAkad:    pembagian,
		VisibleJenis:     VisibleJenisNames(jenisConfigs),
	}

	rows, err := s.Pool.Query(ctx, `SELECT parameter, nilai FROM pengaturan_sistem WHERE parameter IN ('REWARD_MIN_NOMINAL', 'REWARD_PERSEN')`)
	if err != nil {
		return cfg
	}
	defer rows.Close()

	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch key {
		case "REWARD_MIN_NOMINAL":
			if n, err := strconv.ParseInt(val, 10, 64); err == nil && n >= 0 {
				cfg.RewardMinNominal = n
			}
		case "REWARD_PERSEN":
			if f, err := strconv.ParseFloat(val, 64); err == nil && f >= 0 {
				cfg.RewardPersen = f
			}
		}
	}
	return cfg
}

type SaveSettingsForm struct {
	Provider          string                     `json:"provider"`
	ApiKey            string                     `json:"apiKey"`
	RestApiKey        string                     `json:"restApiKey"`
	OutboundApiUrl    string                     `json:"outboundApiUrl"`
	OutboundApiKey    string                     `json:"outboundApiKey"`
	CustomEndpoint    string                     `json:"customEndpoint"`
	UrlPortal         string                     `json:"urlPortal"`
	NamaOrganisasi    string                     `json:"namaOrganisasi"`
	NamaKetua         string                     `json:"namaKetua"`
	IdOrganisasiTetap string                     `json:"idOrganisasiTetap"`
	RewardMinNominal  *model.FlexFloat           `json:"rewardMinNominal,omitempty"`
	RewardPersen      *model.FlexFloat           `json:"rewardPersen,omitempty"`
	PembagianAkad     map[string]model.SplitAkad `json:"pembagianAkad"`
	JenisVisibility   map[string]bool            `json:"jenisVisibility"`
	TplCapaian        string                     `json:"tplCapaian"`
	TplAktivasi       string                     `json:"tplAktivasi"`
	TplAkun           string                     `json:"tplAkun"`
	MasterLembaga     *[]model.MasterLembagaItem `json:"masterLembaga,omitempty"`
}

func (s *Service) SaveSystemSettings(ctx context.Context, sessionToken string, form SaveSettingsForm) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}

	existing := s.ReadWaConfig(ctx)

	// Keep existing key if empty or masked, matching K-03 security hardening
	rawApiKey := strings.TrimSpace(form.ApiKey)
	finalApiKey := rawApiKey
	if rawApiKey == "" || strings.Contains(rawApiKey, "••••") {
		finalApiKey = existing.ApiKey
	}

	rawRestKey := strings.TrimSpace(form.RestApiKey)
	finalRestKey := rawRestKey
	if rawRestKey == "" || strings.Contains(rawRestKey, "••••") {
		finalRestKey = existing.RestApiKey
	}

	rawOutboundKey := strings.TrimSpace(form.OutboundApiKey)
	finalOutboundKey := rawOutboundKey
	if rawOutboundKey == "" || strings.Contains(rawOutboundKey, "••••") {
		finalOutboundKey = existing.OutboundApiKey
	}

	pembagianMap := form.PembagianAkad
	if len(pembagianMap) == 0 {
		pembagianMap = DefaultPembagianAkad()
	}
	for nama, sp := range pembagianMap {
		sum := clampPct(float64(sp.Laz)) + clampPct(float64(sp.Daerah)) + clampPct(float64(sp.Wilayah))
		if math.Abs(sum-100.0) > 0.01 {
			return map[string]any{
				"success": false,
				"message": fmt.Sprintf(`Total persentase pembagian untuk "%s" harus tepat 100%% (saat ini %.2f%%).`, nama, sum),
			}, nil
		}
	}
	pembagianBytes, _ := json.Marshal(pembagianMap)

	tplCapaian := strings.TrimSpace(form.TplCapaian)
	if tplCapaian == "" {
		tplCapaian = DefaultTplCapaian
	}
	tplAktivasi := strings.TrimSpace(form.TplAktivasi)
	if tplAktivasi == "" {
		tplAktivasi = DefaultTplAktivasi
	}
	tplAkun := strings.TrimSpace(form.TplAkun)
	if tplAkun == "" {
		tplAkun = DefaultTplAkun
	}

	idOrgTetap := security.SanitizeText(form.IdOrganisasiTetap, 40)
	if idOrgTetap == "" {
		idOrgTetap = "ORG-ZAKAT"
	}

	provider := strings.ToLower(security.SanitizeText(form.Provider, 30))
	if provider == "" {
		provider = "starsender"
	}

	outboundApiUrl := security.SanitizeText(form.OutboundApiUrl, 300)
	if outboundApiUrl != "" {
		if err := security.ValidateExternalURL(outboundApiUrl); err != nil {
			return map[string]any{"success": false, "message": "URL Outbound API ditolak: " + err.Error()}, nil
		}
	}
	customEndpoint := security.SanitizeText(form.CustomEndpoint, 250)
	if customEndpoint != "" {
		if err := security.ValidateExternalURL(customEndpoint); err != nil {
			return map[string]any{"success": false, "message": "Custom Endpoint WA ditolak: " + err.Error()}, nil
		}
	}

	masterLembagaList := NormalizeMasterLembagaList(existing.MasterLembaga)
	if form.MasterLembaga != nil {
		masterLembagaList = NormalizeMasterLembagaList(*form.MasterLembaga)
	}
	masterLembagaBytes, _ := json.Marshal(masterLembagaList)

	pairs := map[string]string{
		"PROVIDER":            provider,
		"API_KEY":             finalApiKey,
		"REST_API_KEY":        finalRestKey,
		"OUTBOUND_API_URL":    outboundApiUrl,
		"OUTBOUND_API_KEY":    finalOutboundKey,
		"CUSTOM_ENDPOINT":     customEndpoint,
		"URL_PORTAL":          security.SanitizeText(form.UrlPortal, 250),
		"NAMA_ORGANISASI":     security.SanitizeText(form.NamaOrganisasi, 120),
		"NAMA_KETUA":          security.SanitizeText(form.NamaKetua, 100),
		"ID_ORGANISASI_TETAP": idOrgTetap,
		"PEMBAGIAN_AKAD_JSON": string(pembagianBytes),
		"MASTER_LEMBAGA_JSON": string(masterLembagaBytes),
		"TPL_WA_CAPAIAN":      tplCapaian,
		"TPL_WA_AKTIVASI":     tplAktivasi,
		"TPL_WA_AKUN":         tplAkun,
	}
	if form.RewardMinNominal != nil {
		rewardMin := int64(*form.RewardMinNominal)
		if rewardMin < 0 {
			rewardMin = 0
		}
		pairs["REWARD_MIN_NOMINAL"] = strconv.FormatInt(rewardMin, 10)
	}
	if form.RewardPersen != nil {
		rewardPersen := float64(*form.RewardPersen)
		if rewardPersen < 0 {
			rewardPersen = 0
		}
		if rewardPersen > 100 {
			rewardPersen = 100
		}
		pairs["REWARD_PERSEN"] = strconv.FormatFloat(rewardPersen, 'f', -1, 64)
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	for k, v := range pairs {
		_, err := tx.Exec(ctx, `
			INSERT INTO pengaturan_sistem (parameter, nilai, updated_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (parameter) DO UPDATE SET nilai = EXCLUDED.nilai, updated_at = NOW()
		`, k, v)
		if err != nil {
			return nil, err
		}
	}

	// Sync split percentages & visibility into jenis_penghimpunan master table
	for nama, sp := range pembagianMap {
		if vis, hasVis := form.JenisVisibility[nama]; hasVis {
			_, _ = tx.Exec(ctx, `
				UPDATE jenis_penghimpunan
				SET persen_laz = $1, persen_daerah = $2, persen_wilayah = $3, visible = $4, updated_at = NOW()
				WHERE LOWER(nama) = LOWER($5)
			`, clampPct(float64(sp.Laz)), clampPct(float64(sp.Daerah)), clampPct(float64(sp.Wilayah)), vis, nama)
		} else {
			_, _ = tx.Exec(ctx, `
				UPDATE jenis_penghimpunan
				SET persen_laz = $1, persen_daerah = $2, persen_wilayah = $3, updated_at = NOW()
				WHERE LOWER(nama) = LOWER($4)
			`, clampPct(float64(sp.Laz)), clampPct(float64(sp.Daerah)), clampPct(float64(sp.Wilayah)), nama)
		}
	}
	for nama, vis := range form.JenisVisibility {
		if _, ok := pembagianMap[nama]; !ok {
			_, _ = tx.Exec(ctx, `
				UPDATE jenis_penghimpunan SET visible = $1, updated_at = NOW() WHERE LOWER(nama) = LOWER($2)
			`, vis, nama)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardData(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":   true,
		"adminData": adminData,
	}, nil
}

func (s *Service) ReadWaGatewayDaerahMap(ctx context.Context) map[string]model.DaerahWaConfig {
	result := make(map[string]model.DaerahWaConfig, len(DaftarDaerah))
	for _, d := range DaftarDaerah {
		result[d] = model.DaerahWaConfig{
			Daerah:   d,
			Provider: "starsender",
			Aktif:    true,
		}
	}

	rows, err := s.Pool.Query(ctx, `SELECT daerah, provider, api_key, custom_endpoint, aktif FROM wa_gateway_daerah`)
	if err != nil {
		return result
	}
	defer rows.Close()

	for rows.Next() {
		var d, prov, key, ep string
		var aktif bool
		if err := rows.Scan(&d, &prov, &key, &ep, &aktif); err != nil {
			continue
		}
		canon := CanonicalDaerah(d)
		if canon == "" {
			canon = strings.TrimSpace(d)
		}
		prov = strings.ToLower(strings.TrimSpace(prov))
		if prov == "" {
			prov = "starsender"
		}
		key = strings.TrimSpace(key)
		result[canon] = model.DaerahWaConfig{
			Daerah:         canon,
			Provider:       prov,
			ApiKey:         key,
			HasApiKey:      key != "",
			CustomEndpoint: strings.TrimSpace(ep),
			Aktif:          aktif,
		}
	}
	return result
}

func (s *Service) ReadWaGatewayDaerahClient(ctx context.Context) []model.DaerahWaConfig {
	m := s.ReadWaGatewayDaerahMap(ctx)
	out := make([]model.DaerahWaConfig, 0, len(DaftarDaerah))
	for _, d := range DaftarDaerah {
		cfg := m[d]
		cfg.ApiKey = "" // K-03: never expose API Key to client DOM
		out = append(out, cfg)
	}
	return out
}

// ResolveWaConfigForDaerah selects the Daerah-specific WA Gateway if active and configured,
// otherwise falls back to the global WA Gateway configuration.
func ResolveWaConfigForDaerah(baseCfg model.WaConfig, daerahMap map[string]model.DaerahWaConfig, daerah string) model.WaConfig {
	canon := CanonicalDaerah(daerah)
	if canon != "" && daerahMap != nil {
		if dg, ok := daerahMap[canon]; ok && dg.Aktif && strings.TrimSpace(dg.ApiKey) != "" {
			resolved := baseCfg
			resolved.Provider = dg.Provider
			resolved.ApiKey = dg.ApiKey
			resolved.CustomEndpoint = dg.CustomEndpoint
			return resolved
		}
	}
	return baseCfg
}

type SaveWaGatewayDaerahForm struct {
	Daerah         string `json:"daerah"`
	Provider       string `json:"provider"`
	ApiKey         string `json:"apiKey"`
	CustomEndpoint string `json:"customEndpoint"`
	Aktif          bool   `json:"aktif"`
}

func (s *Service) SaveWaGatewayDaerah(ctx context.Context, sessionToken string, form SaveWaGatewayDaerahForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}

	canon := CanonicalDaerah(form.Daerah)
	if canon == "" {
		return map[string]any{"success": false, "message": "Daerah tidak valid. Pilih salah satu dari 8 daerah resmi."}, nil
	}
	if scope := sess.ScopedDaerah(); scope != "" && !strings.EqualFold(canon, scope) {
		return map[string]any{"success": false, "message": "Akses ditolak: Anda hanya dapat mengatur WA Gateway untuk daerah " + scope + "."}, nil
	}

	existingMap := s.ReadWaGatewayDaerahMap(ctx)
	existing := existingMap[canon]

	rawKey := strings.TrimSpace(form.ApiKey)
	finalKey := rawKey
	if rawKey == "" || strings.Contains(rawKey, "••••") {
		finalKey = existing.ApiKey
	}

	provider := strings.ToLower(security.SanitizeText(form.Provider, 30))
	if provider == "" {
		provider = "starsender"
	}
	endpoint := security.SanitizeText(form.CustomEndpoint, 250)
	if endpoint != "" {
		if err := security.ValidateExternalURL(endpoint); err != nil {
			return map[string]any{"success": false, "message": "Custom Endpoint WA ditolak: " + err.Error()}, nil
		}
	}

	_, err = s.Pool.Exec(ctx, `
		INSERT INTO wa_gateway_daerah (daerah, provider, api_key, custom_endpoint, aktif, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (daerah) DO UPDATE
		SET provider = EXCLUDED.provider,
		    api_key = EXCLUDED.api_key,
		    custom_endpoint = EXCLUDED.custom_endpoint,
		    aktif = EXCLUDED.aktif,
		    updated_at = NOW()
	`, canon, provider, finalKey, endpoint, form.Aktif)
	if err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, sess.ScopedDaerah())
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":   true,
		"message":   "Pengaturan WA Gateway Daerah " + canon + " berhasil disimpan.",
		"adminData": adminData,
	}, nil
}

func (s *Service) TestSendWaDaerah(ctx context.Context, sessionToken, daerah, targetPhone string) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}

	canon := CanonicalDaerah(daerah)
	if canon == "" {
		return map[string]any{"success": false, "message": "Daerah tidak valid."}, nil
	}
	if scope := sess.ScopedDaerah(); scope != "" && !strings.EqualFold(canon, scope) {
		return map[string]any{"success": false, "message": "Akses ditolak: Anda hanya dapat menguji WA Gateway untuk daerah " + scope + "."}, nil
	}

	baseCfg := s.ReadWaConfig(ctx)
	dMap := s.ReadWaGatewayDaerahMap(ctx)
	dg, ok := dMap[canon]
	if !ok || strings.TrimSpace(dg.ApiKey) == "" {
		return map[string]any{"success": false, "message": "API Key WA Gateway untuk daerah " + canon + " masih kosong. Simpan terlebih dahulu."}, nil
	}

	cfg := baseCfg
	cfg.Provider = dg.Provider
	cfg.ApiKey = dg.ApiKey
	cfg.CustomEndpoint = dg.CustomEndpoint

	orgIdentity := ResolveOrgIdentityForDaerah(baseCfg, s.ReadDaerahSettingsMap(ctx), canon)
	urlPortal := orgIdentity.UrlPortal
	if urlPortal == "" {
		urlPortal = "-"
	}
	pesan := "✅ *Tes Koneksi WA Gateway Daerah (" + canon + ")*\n\n• Provider: *" + strings.ToUpper(cfg.Provider) + "*\n• Organisasi: *" + orgIdentity.NamaOrganisasi + "*\n• Portal: " + urlPortal

	if SendSingleWa(cfg, targetPhone, pesan) {
		return map[string]any{"success": true, "message": "Pesan tes WA Daerah " + canon + " berhasil dikirim ke " + targetPhone + "!"}, nil
	}
	return map[string]any{"success": false, "message": "Gagal mengirim pesan WA Daerah " + canon + ". Periksa API Key, Provider, atau status perangkat."}, nil
}
