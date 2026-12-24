package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

// AllConfigurableDaerah returns the 8 Banten Kab/Kota plus Wilayah Banten.
func AllConfigurableDaerah() []string {
	out := make([]string, 0, len(DaftarDaerah)+1)
	out = append(out, DaftarDaerah...)
	out = append(out, DaerahWilayahBanten)
	return out
}

// CanonicalDaerahOrWilayah resolves either one of the 8 Kab/Kota Banten or "Wilayah Banten".
func CanonicalDaerahOrWilayah(input string) string {
	if IsWilayahBantenAlias(input) {
		return DaerahWilayahBanten
	}
	return CanonicalDaerah(input)
}

// ResolveOrgIdentityForDaerah returns the effective organization identity
// (NamaOrganisasi, NamaKetua, IdOrganisasiTetap, UrlPortal) for a given daerah.
// Per-daerah overrides apply ONLY to the 8 Kab/Kota (CanonicalDaerah), and any
// empty field automatically falls back to the global Super Admin configuration.
func ResolveOrgIdentityForDaerah(
	globalCfg model.WaConfig,
	daerahMap map[string]model.DaerahSettingInternal,
	daerah string,
) model.DaerahOrgIdentity {
	idOrg := strings.TrimSpace(globalCfg.IdOrganisasiTetap)
	if idOrg == "" {
		idOrg = "ORG-ZAKAT"
	}
	res := model.DaerahOrgIdentity{
		NamaOrganisasi:    strings.TrimSpace(globalCfg.NamaOrganisasi),
		NamaKetua:         strings.TrimSpace(globalCfg.NamaKetua),
		IdOrganisasiTetap: idOrg,
		UrlPortal:         strings.TrimSpace(globalCfg.UrlPortal),
	}
	canon := CanonicalDaerah(daerah)
	if canon == "" || daerahMap == nil {
		return res
	}
	ds, ok := daerahMap[canon]
	if !ok {
		return res
	}
	if v := strings.TrimSpace(ds.NamaOrganisasi); v != "" {
		res.NamaOrganisasi = v
	}
	if v := strings.TrimSpace(ds.NamaKetua); v != "" {
		res.NamaKetua = v
	}
	if v := strings.TrimSpace(ds.IdOrganisasiTetap); v != "" {
		res.IdOrganisasiTetap = v
	}
	if v := strings.TrimSpace(ds.UrlPortal); v != "" {
		res.UrlPortal = v
	}
	return res
}

func (s *Service) ReadDaerahSettingsMap(ctx context.Context) map[string]model.DaerahSettingInternal {
	globalWa := s.ReadWaConfig(ctx)
	globalReward := s.ReadRewardAndSplitConfig(ctx)
	waGwMap := s.ReadWaGatewayDaerahMap(ctx)
	visibleJenis := globalReward.VisibleJenis
	if len(visibleJenis) == 0 {
		visibleJenis = DaftarJenisPenghimpunan
	}

	result := make(map[string]model.DaerahSettingInternal, len(DaftarDaerah)+1)
	for _, d := range AllConfigurableDaerah() {
		gw := waGwMap[d]
		prov := gw.Provider
		if prov == "" {
			prov = "starsender"
		}
		jenisCopy := make([]string, len(visibleJenis))
		copy(jenisCopy, visibleJenis)

		item := model.DaerahSettingInternal{
			Daerah:           d,
			RewardMinNominal: globalReward.RewardMinNominal,
			RewardPersen:     globalReward.RewardPersen,
			RewardJenisList:  jenisCopy,
			OutboundApiUrl:   "",
			OutboundApiKey:   "",
			OutboundAutoPush: true,
			WaProvider:       prov,
			WaApiKey:         gw.ApiKey,
			WaCustomEndpoint: gw.CustomEndpoint,
			WaAktif:          gw.Aktif,
			WaTplCapaian:     globalWa.TplCapaian,
			WaTplAkun:        globalWa.TplAkun,
		}
		if CanonicalDaerah(d) != "" {
			item.NamaOrganisasi = globalWa.NamaOrganisasi
			item.NamaKetua = globalWa.NamaKetua
			item.IdOrganisasiTetap = globalWa.IdOrganisasiTetap
			item.UrlPortal = globalWa.UrlPortal
		}
		result[d] = item
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT daerah, reward_min_nominal, reward_persen, reward_jenis_json,
		       outbound_api_url, outbound_api_key, outbound_auto_push,
		       wa_tpl_capaian, wa_tpl_akun,
		       COALESCE(nama_organisasi, ''), COALESCE(nama_ketua, ''),
		       COALESCE(id_organisasi_tetap, ''), COALESCE(url_portal, '')
		FROM daerah_settings
	`)
	if err != nil {
		return result
	}
	defer rows.Close()

	for rows.Next() {
		var d, jenisJSON, outUrl, outKey, tplCap, tplAkun string
		var namaOrg, namaKetua, idOrgTetap, urlPortal string
		var rMin int64
		var rPersen float64
		var autoPush bool
		if err := rows.Scan(&d, &rMin, &rPersen, &jenisJSON, &outUrl, &outKey, &autoPush, &tplCap, &tplAkun, &namaOrg, &namaKetua, &idOrgTetap, &urlPortal); err != nil {
			continue
		}
		canon := CanonicalDaerahOrWilayah(d)
		if canon == "" {
			canon = strings.TrimSpace(d)
		}
		item, ok := result[canon]
		if !ok {
			gw := waGwMap[canon]
			item = model.DaerahSettingInternal{
				Daerah:           canon,
				WaProvider:       gw.Provider,
				WaApiKey:         gw.ApiKey,
				WaCustomEndpoint: gw.CustomEndpoint,
				WaAktif:          gw.Aktif,
				WaTplCapaian:     globalWa.TplCapaian,
				WaTplAkun:        globalWa.TplAkun,
			}
			if CanonicalDaerah(canon) != "" {
				item.NamaOrganisasi = globalWa.NamaOrganisasi
				item.NamaKetua = globalWa.NamaKetua
				item.IdOrganisasiTetap = globalWa.IdOrganisasiTetap
				item.UrlPortal = globalWa.UrlPortal
			}
		}

		item.RewardMinNominal = rMin
		item.RewardPersen = rPersen

		var parsedJenis []string
		if strings.TrimSpace(jenisJSON) != "" {
			_ = json.Unmarshal([]byte(jenisJSON), &parsedJenis)
		}
		if len(parsedJenis) > 0 {
			item.RewardJenisList = parsedJenis
		} else {
			jenisCopy := make([]string, len(visibleJenis))
			copy(jenisCopy, visibleJenis)
			item.RewardJenisList = jenisCopy
		}

		item.OutboundApiUrl = strings.TrimSpace(outUrl)
		item.OutboundApiKey = strings.TrimSpace(outKey)
		item.OutboundAutoPush = autoPush
		if strings.TrimSpace(tplCap) != "" {
			item.WaTplCapaian = tplCap
		}
		if strings.TrimSpace(tplAkun) != "" {
			item.WaTplAkun = tplAkun
		}
		if CanonicalDaerah(canon) != "" {
			if strings.TrimSpace(namaOrg) != "" {
				item.NamaOrganisasi = strings.TrimSpace(namaOrg)
			}
			if strings.TrimSpace(namaKetua) != "" {
				item.NamaKetua = strings.TrimSpace(namaKetua)
			}
			if strings.TrimSpace(idOrgTetap) != "" {
				item.IdOrganisasiTetap = strings.TrimSpace(idOrgTetap)
			}
			if strings.TrimSpace(urlPortal) != "" {
				item.UrlPortal = strings.TrimSpace(urlPortal)
			}
		}
		result[canon] = item
	}
	return result
}

func (s *Service) ReadDaerahConfigsClient(ctx context.Context, scopeDaerah string) map[string]model.DaerahConfigClient {
	internalMap := s.ReadDaerahSettingsMap(ctx)
	canonScope := CanonicalDaerahOrWilayah(scopeDaerah)
	out := make(map[string]model.DaerahConfigClient)

	for _, d := range AllConfigurableDaerah() {
		if canonScope != "" && !strings.EqualFold(d, canonScope) {
			continue
		}
		it, ok := internalMap[d]
		if !ok {
			continue
		}
		out[d] = model.DaerahConfigClient{
			Daerah:            it.Daerah,
			KabKota:           it.Daerah,
			RewardMinNominal:  it.RewardMinNominal,
			RewardPersen:      it.RewardPersen,
			RewardJenisList:   it.RewardJenisList,
			OutboundApiUrl:    it.OutboundApiUrl,
			HasOutboundApiKey: strings.TrimSpace(it.OutboundApiKey) != "",
			OutboundAutoPush:  it.OutboundAutoPush,
			WaProvider:        it.WaProvider,
			HasWaApiKey:       strings.TrimSpace(it.WaApiKey) != "",
			WaCustomEndpoint:  it.WaCustomEndpoint,
			WaAktif:           it.WaAktif,
			WaTplCapaian:      it.WaTplCapaian,
			WaTplAkun:         it.WaTplAkun,
			NamaOrganisasi:    it.NamaOrganisasi,
			NamaKetua:         it.NamaKetua,
			IdOrganisasiTetap: it.IdOrganisasiTetap,
			UrlPortal:         it.UrlPortal,
		}
	}
	return out
}

// CalculateRewardForDaerah computes member reward eligibility & estimate using
// per-daerah min nominal, percentage, and checked jenis penghimpunan list.
func CalculateRewardForDaerah(
	perJenis map[string]int64,
	visibleJenis []string,
	daerahMap map[string]model.DaerahSettingInternal,
	daerah string,
	globalRewardCfg model.RewardSplitConfig,
) model.RewardInfo {
	if len(visibleJenis) == 0 {
		visibleJenis = DaftarJenisPenghimpunan
	}
	minSyarat := globalRewardCfg.RewardMinNominal
	persen := globalRewardCfg.RewardPersen
	includedJenis := make([]string, 0, len(visibleJenis))

	canon := CanonicalDaerahOrWilayah(daerah)
	var cfgJenis []string
	if canon != "" && daerahMap != nil {
		if dc, ok := daerahMap[canon]; ok {
			minSyarat = dc.RewardMinNominal
			persen = dc.RewardPersen
			cfgJenis = dc.RewardJenisList
		}
	}

	if len(cfgJenis) > 0 {
		allowed := make(map[string]bool, len(cfgJenis))
		for _, j := range cfgJenis {
			allowed[strings.ToLower(strings.TrimSpace(j))] = true
		}
		for _, vj := range visibleJenis {
			if allowed[strings.ToLower(strings.TrimSpace(vj))] {
				includedJenis = append(includedJenis, vj)
			}
		}
	} else {
		includedJenis = append(includedJenis, visibleJenis...)
	}

	var nominalDasar int64
	for _, j := range includedJenis {
		nominalDasar += perJenis[j]
	}

	eligible := len(includedJenis) > 0 && nominalDasar >= minSyarat && (minSyarat > 0 || nominalDasar > 0)
	var estimasi int64
	if eligible {
		estimasi = int64(math.Round((float64(nominalDasar) * persen) / 100.0))
	}
	kurang := minSyarat - nominalDasar
	if kurang < 0 {
		kurang = 0
	}

	return model.RewardInfo{
		Eligible:           eligible,
		MinSyarat:          minSyarat,
		Persen:             persen,
		EstimasiReward:     estimasi,
		KurangMinimum:      kurang,
		NominalDasarReward: nominalDasar,
		JenisIncluded:      includedJenis,
	}
}

type SaveDaerahSettingsForm struct {
	Daerah            string          `json:"daerah"`
	KabKota           string          `json:"kabKota"`
	ActiveScope       string          `json:"activeScope"`
	RewardMinNominal  model.FlexFloat `json:"rewardMinNominal"`
	RewardPersen      model.FlexFloat `json:"rewardPersen"`
	RewardJenisList   []string        `json:"rewardJenisList"`
	OutboundApiUrl    string          `json:"outboundApiUrl"`
	OutboundApiKey    string          `json:"outboundApiKey"`
	OutboundAutoPush  bool            `json:"outboundAutoPush"`
	WaProvider        string          `json:"waProvider"`
	WaApiKey          string          `json:"waApiKey"`
	WaCustomEndpoint  string          `json:"waCustomEndpoint"`
	WaAktif           *bool           `json:"waAktif,omitempty"`
	WaTplCapaian      string          `json:"waTplCapaian"`
	WaTplAkun         string          `json:"waTplAkun"`
	NamaOrganisasi    *string         `json:"namaOrganisasi,omitempty"`
	NamaKetua         *string         `json:"namaKetua,omitempty"`
	IdOrganisasiTetap *string         `json:"idOrganisasiTetap,omitempty"`
	UrlPortal         *string         `json:"urlPortal,omitempty"`
}

func (s *Service) SaveDaerahSettings(ctx context.Context, sessionToken string, form SaveDaerahSettingsForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}

	rawDaerah := strings.TrimSpace(form.Daerah)
	if rawDaerah == "" {
		rawDaerah = strings.TrimSpace(form.KabKota)
	}
	canon := CanonicalDaerahOrWilayah(rawDaerah)
	if canon == "" {
		return map[string]any{"success": false, "message": "Daerah / Kabupaten-Kota tidak valid."}, nil
	}

	if scope := sess.ScopedDaerah(); scope != "" && !strings.EqualFold(scope, canon) {
		return nil, fmt.Errorf("Akses ditolak: Admin Daerah hanya dapat mengatur wilayah %s.", scope)
	}

	if len(form.RewardJenisList) == 0 {
		return map[string]any{"success": false, "message": "Pilih minimal 1 jenis penghimpunan untuk syarat reward."}, nil
	}

	// Sanitize & deduplicate rewardJenisList
	seen := make(map[string]bool)
	cleanJenis := make([]string, 0, len(form.RewardJenisList))
	for _, j := range form.RewardJenisList {
		cj := security.SanitizeText(j, 80)
		if cj != "" && !seen[strings.ToLower(cj)] {
			seen[strings.ToLower(cj)] = true
			cleanJenis = append(cleanJenis, cj)
		}
	}
	jenisBytes, _ := json.Marshal(cleanJenis)

	existingMap := s.ReadDaerahSettingsMap(ctx)
	existing := existingMap[canon]

	rawOutKey := strings.TrimSpace(form.OutboundApiKey)
	finalOutKey := rawOutKey
	if rawOutKey == "" || strings.Contains(rawOutKey, "••••") {
		finalOutKey = existing.OutboundApiKey
	}

	rawWaKey := strings.TrimSpace(form.WaApiKey)
	finalWaKey := rawWaKey
	if rawWaKey == "" || strings.Contains(rawWaKey, "••••") {
		finalWaKey = existing.WaApiKey
	}

	rewardMin := int64(form.RewardMinNominal)
	if rewardMin < 0 {
		rewardMin = 0
	}
	rewardPersen := float64(form.RewardPersen)
	if rewardPersen < 0 {
		rewardPersen = 0
	}
	if rewardPersen > 100 {
		rewardPersen = 100
	}

	waProv := strings.ToLower(security.SanitizeText(form.WaProvider, 30))
	if waProv == "" {
		waProv = "starsender"
	}
	waEp := security.SanitizeText(form.WaCustomEndpoint, 250)
	if waEp != "" {
		if err := security.ValidateExternalURL(waEp); err != nil {
			return map[string]any{"success": false, "message": "Custom Endpoint WA ditolak: " + err.Error()}, nil
		}
	}
	outUrl := security.SanitizeText(form.OutboundApiUrl, 300)
	if outUrl != "" {
		if err := security.ValidateExternalURL(outUrl); err != nil {
			return map[string]any{"success": false, "message": "URL Outbound API ditolak: " + err.Error()}, nil
		}
	}
	tplCap := strings.TrimSpace(form.WaTplCapaian)
	if tplCap == "" {
		tplCap = DefaultTplCapaian
	}
	tplAkun := strings.TrimSpace(form.WaTplAkun)
	if tplAkun == "" {
		tplAkun = DefaultTplAkun
	}

	isKabKota := CanonicalDaerah(canon) != ""
	var dbNamaOrg, dbNamaKetua, dbIdOrgTetap, dbUrlPortal string
	if isKabKota {
		// Read raw stored columns so omitted pointer fields preserve existing DB values
		_ = s.Pool.QueryRow(ctx, `
			SELECT COALESCE(nama_organisasi, ''), COALESCE(nama_ketua, ''),
			       COALESCE(id_organisasi_tetap, ''), COALESCE(url_portal, '')
			FROM daerah_settings WHERE daerah = $1
		`, canon).Scan(&dbNamaOrg, &dbNamaKetua, &dbIdOrgTetap, &dbUrlPortal)

		if form.NamaOrganisasi != nil {
			dbNamaOrg = security.SanitizeText(*form.NamaOrganisasi, 120)
		}
		if form.NamaKetua != nil {
			dbNamaKetua = security.SanitizeText(*form.NamaKetua, 100)
		}
		if form.IdOrganisasiTetap != nil {
			dbIdOrgTetap = security.SanitizeText(*form.IdOrganisasiTetap, 40)
		}
		if form.UrlPortal != nil {
			dbUrlPortal = security.SanitizeText(*form.UrlPortal, 250)
		}
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO daerah_settings (
			daerah, reward_min_nominal, reward_persen, reward_jenis_json,
			outbound_api_url, outbound_api_key, outbound_auto_push,
			wa_tpl_capaian, wa_tpl_akun,
			nama_organisasi, nama_ketua, id_organisasi_tetap, url_portal, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW())
		ON CONFLICT (daerah) DO UPDATE SET
			reward_min_nominal = EXCLUDED.reward_min_nominal,
			reward_persen = EXCLUDED.reward_persen,
			reward_jenis_json = EXCLUDED.reward_jenis_json,
			outbound_api_url = EXCLUDED.outbound_api_url,
			outbound_api_key = EXCLUDED.outbound_api_key,
			outbound_auto_push = EXCLUDED.outbound_auto_push,
			wa_tpl_capaian = EXCLUDED.wa_tpl_capaian,
			wa_tpl_akun = EXCLUDED.wa_tpl_akun,
			nama_organisasi = EXCLUDED.nama_organisasi,
			nama_ketua = EXCLUDED.nama_ketua,
			id_organisasi_tetap = EXCLUDED.id_organisasi_tetap,
			url_portal = EXCLUDED.url_portal,
			updated_at = NOW()
	`, canon, rewardMin, rewardPersen, string(jenisBytes), outUrl, finalOutKey, form.OutboundAutoPush, tplCap, tplAkun,
		dbNamaOrg, dbNamaKetua, dbIdOrgTetap, dbUrlPortal)
	if err != nil {
		return nil, err
	}

	// Sync existing members' id_organisasi in this Kab/Kota when IdOrganisasiTetap is saved
	var updatedMembersCount int64
	if isKabKota && form.IdOrganisasiTetap != nil {
		effectiveIdOrg := dbIdOrgTetap
		if effectiveIdOrg == "" {
			globalCfg := s.ReadWaConfig(ctx)
			effectiveIdOrg = strings.TrimSpace(globalCfg.IdOrganisasiTetap)
			if effectiveIdOrg == "" {
				effectiveIdOrg = "ORG-ZAKAT"
			}
		}
		tag, upErr := tx.Exec(ctx, `
			UPDATE data_member
			SET id_organisasi = $1
			WHERE LOWER(TRIM(daerah)) = LOWER($2)
			  AND id_organisasi <> $1
		`, effectiveIdOrg, canon)
		if upErr != nil {
			return nil, upErr
		}
		updatedMembersCount = tag.RowsAffected()
	}

	// Sync WA Gateway table; update aktif only when explicitly sent (preserves existing toggle for legacy callers, BUG-10)
	if form.WaAktif != nil {
		_, err = tx.Exec(ctx, `
			INSERT INTO wa_gateway_daerah (daerah, provider, api_key, custom_endpoint, aktif, updated_at)
			VALUES ($1, $2, $3, $4, $5, NOW())
			ON CONFLICT (daerah) DO UPDATE SET
				provider = EXCLUDED.provider,
				api_key = EXCLUDED.api_key,
				custom_endpoint = EXCLUDED.custom_endpoint,
				aktif = EXCLUDED.aktif,
				updated_at = NOW()
		`, canon, waProv, finalWaKey, waEp, *form.WaAktif)
	} else {
		_, err = tx.Exec(ctx, `
			INSERT INTO wa_gateway_daerah (daerah, provider, api_key, custom_endpoint, aktif, updated_at)
			VALUES ($1, $2, $3, $4, TRUE, NOW())
			ON CONFLICT (daerah) DO UPDATE SET
				provider = EXCLUDED.provider,
				api_key = EXCLUDED.api_key,
				custom_endpoint = EXCLUDED.custom_endpoint,
				updated_at = NOW()
		`, canon, waProv, finalWaKey, waEp)
	}
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	effectiveScope := s.ResolveEffectiveAdminScope(sess, form.ActiveScope)
	adminData, err := s.BuildAdminDashboardDataForScope(ctx, sess, effectiveScope)
	if err != nil {
		return nil, err
	}

	msg := fmt.Sprintf("Seluruh pengaturan daerah %s berhasil disimpan.", canon)
	if updatedMembersCount > 0 {
		msg = fmt.Sprintf("Seluruh pengaturan daerah %s berhasil disimpan. %d data duta ikut diperbarui ID Organisasinya.", canon, updatedMembersCount)
	}
	return map[string]any{
		"success":             true,
		"message":             msg,
		"updatedMembersCount": updatedMembersCount,
		"adminData":           adminData,
	}, nil
}
