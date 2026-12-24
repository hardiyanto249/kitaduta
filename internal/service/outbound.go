package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

var outboundHTTPClient = security.NewSafeHTTPClient(15 * time.Second)

type HakDaerahTxItem struct {
	Tanggal          string  `json:"tanggal"`
	Lembaga          string  `json:"lembaga"`
	Lk               string  `json:"lk,omitempty"`
	IdDuta           string  `json:"id_duta"`
	Jenis            string  `json:"jenis"`
	Donatur          string  `json:"donatur"`
	Nominal          int64   `json:"nominal"`
	PersenDaerah     float64 `json:"persen_daerah"`
	NominalHakDaerah int64   `json:"nominal_hak_daerah"`
	BatchId          string  `json:"batch_id"`
}

func (s *Service) resolveOutboundEndpoint(ctx context.Context, daerah string) (string, string, bool) {
	canon := CanonicalDaerahOrWilayah(daerah)
	dMap := s.ReadDaerahSettingsMap(ctx)
	globalWa := s.ReadWaConfig(ctx)

	url := ""
	key := ""
	autoPush := true

	if canon != "" {
		if dc, ok := dMap[canon]; ok {
			url = strings.TrimSpace(dc.OutboundApiUrl)
			key = strings.TrimSpace(dc.OutboundApiKey)
			autoPush = dc.OutboundAutoPush
		}
	}
	if url == "" {
		url = strings.TrimSpace(globalWa.OutboundApiUrl)
		if key == "" {
			key = strings.TrimSpace(globalWa.OutboundApiKey)
		}
	}
	return url, key, autoPush
}

// BuildHakDaerahSummary computes active Hak Daerah breakdown & transaction list for a daerah (or all if empty).
func (s *Service) BuildHakDaerahSummary(ctx context.Context, daerah string) (map[string]any, []HakDaerahTxItem, error) {
	canon := CanonicalDaerahOrWilayah(daerah)
	jenisConfigs := s.ReadJenisConfigs(ctx)
	visibleList := VisibleJenisNames(jenisConfigs)
	visibleSet := VisibleJenisSet(jenisConfigs)
	rewardSplit := s.ReadRewardAndSplitConfig(ctx)

	globalPerJenis := NewZeroPerJenisFromList(visibleList)
	lkPerJenis := NewZeroPerJenisFromList(visibleList)
	txItems := make([]HakDaerahTxItem, 0)

	rows, err := s.Pool.Query(ctx, `
		SELECT tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, COALESCE(daerah, ''), COALESCE(lk, '')
		FROM rekap_penghimpunan
		ORDER BY id DESC
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var tgl, lbg, idDuta, jenisRaw, donatur, batchId, rowDaerah, rowLK string
		var nom int64
		if err := rows.Scan(&tgl, &lbg, &idDuta, &jenisRaw, &donatur, &nom, &batchId, &rowDaerah, &rowLK); err != nil {
			continue
		}
		if nom <= 0 {
			continue
		}
		if canon != "" && !strings.EqualFold(CanonicalDaerahOrWilayah(rowDaerah), canon) {
			continue
		}
		lkCanon := CanonicalLK(rowLK)
		if lkCanon == "" && IsLKName(lbg) {
			lkCanon = CanonicalLK(lbg)
		}
		jenis := strings.TrimSpace(jenisRaw)
		if jenis == "" {
			jenis = "Infak Sedekah"
		}
		if _, cJenis, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenis); ok {
			jenis = cJenis
		}
		if !visibleSet[strings.ToLower(jenis)] {
			continue
		}

		globalPerJenis[jenis] += nom
		if lkCanon != "" {
			lkPerJenis[jenis] += nom
		}
		porsi := rewardSplit.PembagianAkad[jenis]
		hakDaerahNom := int64(math.Round((float64(nom) * float64(porsi.Daerah)) / 100.0))

		txItems = append(txItems, HakDaerahTxItem{
			Tanggal:          FormatDateDisplay(tgl),
			Lembaga:          strings.TrimSpace(lbg),
			Lk:               lkCanon,
			IdDuta:           strings.TrimSpace(idDuta),
			Jenis:            jenis,
			Donatur:          strings.TrimSpace(donatur),
			Nominal:          nom,
			PersenDaerah:     float64(porsi.Daerah),
			NominalHakDaerah: hakDaerahNom,
			BatchId:          strings.TrimSpace(batchId),
		})
	}

	pembagian := CalculatePembagianPerJenisListWithLK(visibleList, globalPerJenis, lkPerJenis, rewardSplit.PembagianAkad)
	akumulasi := map[string]any{
		"total_dana":       pembagian.Ringkasan.TotalDana,
		"total_laz":        pembagian.Ringkasan.TotalLaz,
		"total_hak_daerah": pembagian.Ringkasan.TotalDaerah,
		"total_wilayah":    pembagian.Ringkasan.TotalWilayah,
		"per_jenis":        pembagian.PerJenis,
	}
	return akumulasi, txItems, nil
}

// PushHakDaerahOutbound sends a JSON POST with action="receiveHakDaerah" to the configured outbound endpoint.
func (s *Service) PushHakDaerahOutbound(ctx context.Context, daerah string, detailRows []HakDaerahTxItem, force bool) model.OutboundSyncResult {
	canon := CanonicalDaerahOrWilayah(daerah)
	if canon == "" {
		return model.OutboundSyncResult{
			Attempted: false,
			Success:   false,
			Message:   "Daerah belum dipetakan; pengiriman Outbound API dilewati.",
		}
	}

	outUrl, outKey, autoPush := s.resolveOutboundEndpoint(ctx, canon)
	if outUrl == "" {
		return model.OutboundSyncResult{
			Attempted: false,
			Success:   false,
			Message:   fmt.Sprintf("URL Outbound API untuk %s belum diatur.", canon),
		}
	}
	if err := security.ValidateExternalURL(outUrl); err != nil {
		return model.OutboundSyncResult{
			Attempted: false,
			Success:   false,
			Message:   "URL Outbound ditolak: " + err.Error(),
		}
	}
	if !force && !autoPush {
		return model.OutboundSyncResult{
			Attempted: false,
			Success:   false,
			Message:   fmt.Sprintf("Auto-push Outbound API untuk %s sedang nonaktif.", canon),
		}
	}

	akumulasi, allActiveRows, err := s.BuildHakDaerahSummary(ctx, canon)
	if err != nil {
		return model.OutboundSyncResult{
			Attempted: true,
			Success:   false,
			Message:   "Gagal menghitung ringkasan Hak Daerah: " + err.Error(),
		}
	}

	rowsToSend := detailRows
	if len(rowsToSend) == 0 {
		rowsToSend = allActiveRows
	}

	var sumNominal, sumHakDaerah int64
	for _, r := range rowsToSend {
		sumNominal += r.Nominal
		sumHakDaerah += r.NominalHakDaerah
	}

	payload := map[string]any{
		"action":    "receiveHakDaerah",
		"sumber":    "KitaDutaZakat",
		"kab_kota":  canon,
		"daerah":    canon,
		"timestamp": time.Now().In(s.Timezone).Format(time.RFC3339),
		"ringkasan_data_dikirim": map[string]any{
			"total_nominal":    sumNominal,
			"total_hak_daerah": sumHakDaerah,
			"jumlah_transaksi": len(rowsToSend),
		},
		"detail_transaksi":           rowsToSend,
		"akumulasi_hak_daerah_aktif": akumulasi,
	}

	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, outUrl, bytes.NewReader(bodyBytes))
	if err != nil {
		return model.OutboundSyncResult{
			Attempted: true,
			Success:   false,
			Message:   "URL Outbound tidak valid: " + err.Error(),
		}
	}
	req.Header.Set("Content-Type", "application/json")
	if outKey != "" {
		req.Header.Set("Authorization", "Bearer "+outKey)
		req.Header.Set("X-API-Key", outKey)
	}

	resp, err := outboundHTTPClient.Do(req)
	if err != nil {
		return model.OutboundSyncResult{
			Attempted:       true,
			Success:         false,
			TotalHakDaerah:  sumHakDaerah,
			JumlahTransaksi: len(rowsToSend),
			Message:         "Gagal menghubungi API tujuan: " + err.Error(),
		}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	snippet := strings.TrimSpace(string(respBody))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return model.OutboundSyncResult{
			Attempted:       true,
			Success:         true,
			StatusCode:      resp.StatusCode,
			TotalHakDaerah:  sumHakDaerah,
			JumlahTransaksi: len(rowsToSend),
			Message:         fmt.Sprintf("Berhasil terkirim ke API tujuan (HTTP %d) • Hak Daerah: %s (%d transaksi).", resp.StatusCode, FormatRupiah(sumHakDaerah), len(rowsToSend)),
		}
	}

	return model.OutboundSyncResult{
		Attempted:       true,
		Success:         false,
		StatusCode:      resp.StatusCode,
		TotalHakDaerah:  sumHakDaerah,
		JumlahTransaksi: len(rowsToSend),
		Message:         fmt.Sprintf("API tujuan merespons HTTP %d: %s", resp.StatusCode, snippet),
	}
}

func (s *Service) TestOutboundApi(ctx context.Context, sessionToken, daerah string) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	canon := CanonicalDaerahOrWilayah(daerah)
	if canon == "" {
		return map[string]any{"success": false, "message": "Daerah / Kabupaten-Kota tidak valid."}, nil
	}
	if scope := sess.ScopedDaerah(); scope != "" && !strings.EqualFold(scope, canon) {
		return nil, fmt.Errorf("Akses ditolak: Admin Daerah hanya dapat menguji API untuk wilayah %s.", scope)
	}

	outUrl, outKey, _ := s.resolveOutboundEndpoint(ctx, canon)
	if outUrl == "" {
		return map[string]any{
			"success": false,
			"message": fmt.Sprintf("URL Outbound API untuk %s belum diisi. Simpan pengaturan terlebih dahulu.", canon),
		}, nil
	}
	if err := security.ValidateExternalURL(outUrl); err != nil {
		return map[string]any{
			"success": false,
			"message": "URL Outbound ditolak: " + err.Error(),
		}, nil
	}

	payload := map[string]any{
		"action":    "testConnection",
		"sumber":    "KitaDutaZakat",
		"kab_kota":  canon,
		"daerah":    canon,
		"timestamp": time.Now().In(s.Timezone).Format(time.RFC3339),
		"message":   "Tes koneksi Outbound REST API dari Portal Duta Zakat",
	}
	bodyBytes, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, outUrl, bytes.NewReader(bodyBytes))
	if err != nil {
		return map[string]any{"success": false, "message": "URL Outbound tidak valid: " + err.Error()}, nil
	}
	req.Header.Set("Content-Type", "application/json")
	if outKey != "" {
		req.Header.Set("Authorization", "Bearer "+outKey)
		req.Header.Set("X-API-Key", outKey)
	}

	resp, err := outboundHTTPClient.Do(req)
	if err != nil {
		return map[string]any{"success": false, "message": "Koneksi gagal: " + err.Error()}, nil
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 400))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return map[string]any{
			"success": true,
			"message": fmt.Sprintf("Koneksi ke API tujuan %s berhasil! (HTTP %d)", canon, resp.StatusCode),
		}, nil
	}
	return map[string]any{
		"success": false,
		"message": fmt.Sprintf("Server tujuan merespons HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody))),
	}, nil
}

func (s *Service) SyncHakDaerahNow(ctx context.Context, sessionToken, daerah string) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	canon := CanonicalDaerahOrWilayah(daerah)
	if canon == "" {
		return map[string]any{"success": false, "message": "Daerah / Kabupaten-Kota tidak valid."}, nil
	}
	if scope := sess.ScopedDaerah(); scope != "" && !strings.EqualFold(scope, canon) {
		return nil, fmt.Errorf("Akses ditolak: Admin Daerah hanya dapat menyinkronkan wilayah %s.", scope)
	}

	res := s.PushHakDaerahOutbound(ctx, canon, nil, true)
	return map[string]any{
		"success":      res.Success,
		"message":      res.Message,
		"outboundSync": res,
	}, nil
}

// APIGetHakDaerah serves inbound REST API GET ?action=getHakDaerah&kab_kota=...
func (s *Service) APIGetHakDaerah(ctx context.Context, daerah string) (map[string]any, error) {
	canon := CanonicalDaerahOrWilayah(daerah)
	akumulasi, txItems, err := s.BuildHakDaerahSummary(ctx, canon)
	if err != nil {
		return nil, err
	}
	scopeLabel := canon
	if scopeLabel == "" {
		scopeLabel = "ALL"
	}
	return map[string]any{
		"success":                    true,
		"kab_kota":                   scopeLabel,
		"daerah":                     scopeLabel,
		"timestamp":                  time.Now().In(s.Timezone).Format(time.RFC3339),
		"akumulasi_hak_daerah_aktif": akumulasi,
		"jumlah_transaksi":           len(txItems),
		"detail_transaksi":           txItems,
	}, nil
}
