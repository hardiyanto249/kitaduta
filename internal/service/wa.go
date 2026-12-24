package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

var waHTTPClient = security.NewSafeHTTPClient(15 * time.Second)

func SendSingleWa(cfg model.WaConfig, targetWa, message string) bool {
	cleanPhone := security.NormalizeWa(targetWa)
	if cleanPhone == "" || strings.TrimSpace(cfg.ApiKey) == "" {
		return false
	}

	customURL := strings.TrimSpace(cfg.CustomEndpoint)
	if customURL != "" {
		if err := security.ValidateExternalURL(customURL); err != nil {
			log.Printf("[WA] Custom endpoint ditolak (SSRF): %v", err)
			return false
		}
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))

	var req *http.Request
	var err error

	switch provider {
	case "fonnte":
		endpoint := customURL
		if endpoint == "" {
			endpoint = "https://api.fonnte.com/send"
		}
		form := url.Values{}
		form.Set("target", cleanPhone)
		form.Set("message", message)
		req, err = http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Authorization", cfg.ApiKey)
		}

	case "onesender":
		endpoint := customURL
		if endpoint == "" {
			endpoint = "https://sender.api-wa.my.id/api/v1/messages"
		}
		payload, _ := json.Marshal(map[string]any{
			"recipient_type": "individual",
			"to":             cleanPhone,
			"type":           "text",
			"text":           map[string]string{"body": message},
		})
		req, err = http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+cfg.ApiKey)
		}

	case "wablas", "wablast":
		endpoint := customURL
		if endpoint == "" {
			endpoint = "https://pati.wablas.com/api/send-message"
		}
		payload, _ := json.Marshal(map[string]any{
			"phone":   cleanPhone,
			"message": message,
		})
		req, err = http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", cfg.ApiKey)
		}

	default: // starsender
		endpoint := customURL
		if endpoint == "" {
			endpoint = "https://api.starsender.online/api/send"
		}
		payload, _ := json.Marshal(map[string]any{
			"messageType": "text",
			"to":          cleanPhone,
			"body":        message,
		})
		req, err = http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", cfg.ApiKey)
		}
	}

	if err != nil {
		log.Printf("[WA] Failed building request (%s) to %s: %v", provider, cleanPhone, err)
		return false
	}

	resp, err := waHTTPClient.Do(req)
	if err != nil {
		log.Printf("[WA] Failed sending (%s) to %s: %v", provider, cleanPhone, err)
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func BroadcastCapaianToMembers(cfg model.WaConfig, daerahGwMap map[string]model.DaerahWaConfig, rewardCfg model.RewardSplitConfig, tz *time.Location, members []model.AdminMemberItem, totalGlobal int64) model.WaReport {
	return BroadcastCapaianToMembersWithDaerahTpl(cfg, daerahGwMap, nil, rewardCfg, tz, members, totalGlobal)
}

func BroadcastCapaianToMembersWithDaerahTpl(cfg model.WaConfig, daerahGwMap map[string]model.DaerahWaConfig, daerahSettings map[string]model.DaerahSettingInternal, rewardCfg model.RewardSplitConfig, tz *time.Location, members []model.AdminMemberItem, totalGlobal int64) model.WaReport {
	hasAnyDaerahKey := false
	for _, dg := range daerahGwMap {
		if dg.Aktif && strings.TrimSpace(dg.ApiKey) != "" {
			hasAnyDaerahKey = true
			break
		}
	}
	if strings.TrimSpace(cfg.ApiKey) == "" && !hasAnyDaerahKey {
		return model.WaReport{
			Sent:   0,
			Failed: len(members),
			Error:  "API Key WhatsApp belum diisi di Pengaturan Sistem maupun WA Gateway Daerah.",
		}
	}

	sent, failed := 0, 0
	tglUpdate := FormatTanggalShort(time.Now().In(tz))

	for i, m := range members {
		sisa := m.Target - m.Terkumpul
		if sisa < 0 {
			sisa = 0
		}
		persen := fmt.Sprintf("%v", FormatPersenStr(m.Terkumpul, m.Target))
		jenisForWa := rewardCfg.VisibleJenis
		if jenisForWa == nil {
			jenisForWa = DaftarJenisPenghimpunan
		}
		rincianAkad := BuildRincianAkadTextForList(jenisForWa, m.PerJenis)

		orgIdentity := ResolveOrgIdentityForDaerah(cfg, daerahSettings, m.Daerah)
		urlPortal := orgIdentity.UrlPortal
		if urlPortal == "" {
			urlPortal = "-"
		}

		tplCapaian := cfg.TplCapaian
		memberRewardMin := rewardCfg.RewardMinNominal
		memberRewardPersen := rewardCfg.RewardPersen
		if canonD := CanonicalDaerahOrWilayah(m.Daerah); canonD != "" && daerahSettings != nil {
			if ds, ok := daerahSettings[canonD]; ok {
				if strings.TrimSpace(ds.WaTplCapaian) != "" {
					tplCapaian = ds.WaTplCapaian
				}
				memberRewardMin = ds.RewardMinNominal
				memberRewardPersen = ds.RewardPersen
			}
		}

		var rewardLine string
		if m.RewardEligible {
			rewardLine = fmt.Sprintf("🎁 *Estimasi Reward Duta:* *%s* (%g%%)\n", FormatRupiah(m.EstimasiReward), memberRewardPersen)
		} else {
			rewardLine = fmt.Sprintf("🎁 *Reward Duta:* Belum mencapai syarat minimum (%s)\n", FormatRupiah(memberRewardMin))
		}

		pesan := RenderWaTemplate(tplCapaian, map[string]string{
			"nama":            m.Nama,
			"tanggal":         tglUpdate,
			"kab_kota":        m.Daerah,
			"daerah":          m.Daerah,
			"no_wa":           m.NoWa,
			"lembaga":         m.Lembaga,
			"id_duta":         m.IdDuta,
			"id_org":          m.IdOrg,
			"terkumpul":       FormatRupiah(m.Terkumpul),
			"target":          FormatRupiah(m.Target),
			"persen":          persen,
			"sisa":            FormatRupiah(sisa),
			"info_reward":     rewardLine,
			"rincian_akad":    rincianAkad,
			"total_global":    FormatRupiah(totalGlobal),
			"url_portal":      urlPortal,
			"nama_organisasi": orgIdentity.NamaOrganisasi,
		})

		memberCfg := ResolveWaConfigForDaerah(cfg, daerahGwMap, m.Daerah)
		if SendSingleWa(memberCfg, m.NoWa, pesan) {
			sent++
		} else {
			failed++
		}
		if i < len(members)-1 {
			time.Sleep(600 * time.Millisecond)
		}
	}

	return model.WaReport{Sent: sent, Failed: failed, Skipped: false}
}
