package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"

	"github.com/jackc/pgx/v5"
)

type MemberForm struct {
	RowIndex model.FlexInt   `json:"rowIndex"`
	IdOrg    string          `json:"idOrg"`
	Nama     string          `json:"nama"`
	NoWa     string          `json:"noWa"`
	Pin      string          `json:"pin"`
	Lembaga  string          `json:"lembaga"`
	IdDuta   string          `json:"idDuta"`
	Daerah   string          `json:"daerah"`
	Target   model.FlexFloat `json:"target"`
}

func (s *Service) AddMember(ctx context.Context, sessionToken string, form MemberForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	idOrg := security.SanitizeText(form.IdOrg, 40)
	nama := security.SanitizeText(form.Nama, 80)
	rawWa := strings.TrimSpace(form.NoWa)
	cleanWa := security.NormalizeWa(rawWa)
	pin := strings.TrimSpace(form.Pin)
	lembaga := security.SanitizeText(form.Lembaga, 80)
	idDuta := security.SanitizeText(form.IdDuta, 40)
	daerah := CanonicalDaerah(form.Daerah)
	if scopeDaerah != "" {
		daerah = scopeDaerah
	}
	target := int64(form.Target)
	if target < 0 {
		target = 0
	}

	if len([]rune(nama)) < 2 {
		return map[string]any{"success": false, "message": "Nama lengkap duta wajib diisi (minimal 2 karakter)."}, nil
	}
	if idOrg == "" || lembaga == "" || idDuta == "" {
		return map[string]any{"success": false, "message": "ID Organisasi, Mitra Lembaga, dan ID Duta wajib diisi."}, nil
	}
	if !security.IsValidIndoWa(cleanWa) {
		return map[string]any{"success": false, "message": "Nomor WhatsApp tidak valid (10–15 digit, diawali 08 atau 628)."}, nil
	}
	if !security.IsValidPin(pin) {
		return map[string]any{"success": false, "message": "PIN akses wajib terdiri dari tepat 6 digit angka."}, nil
	}

	var exists int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_member WHERE no_wa_norm = $1`, cleanWa).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return map[string]any{"success": false, "message": "Nomor WhatsApp ini sudah terdaftar pada member lain."}, nil
	}

	// Ensure (lembaga_zakat, id_duta_lembaga) is unique (BUG-04)
	var dupDuta int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM data_member
		WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2)
	`, lembaga, idDuta).Scan(&dupDuta); err != nil {
		return nil, err
	}
	if dupDuta > 0 {
		return map[string]any{"success": false, "message": fmt.Sprintf(`ID Duta "%s" pada lembaga "%s" sudah terdaftar pada member lain.`, idDuta, lembaga)}, nil
	}

	_, err = s.Pool.Exec(ctx, `
		INSERT INTO data_member (id_organisasi, nama_lengkap, no_wa, no_wa_norm, pin_hash, lembaga_zakat, id_duta_lembaga, daerah, target_pribadi)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, idOrg, nama, rawWa, cleanWa, security.HashPin(pin), lembaga, idDuta, daerah, target)
	if err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}

func (s *Service) ImportMembersBatch(ctx context.Context, sessionToken, defaultLembaga string, rows []MemberForm, defaultDaerah string, autoCalcTargetOpt ...bool) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()
	reqDaerah := strings.TrimSpace(defaultDaerah)
	autoCalcTarget := true
	if len(autoCalcTargetOpt) > 0 {
		autoCalcTarget = autoCalcTargetOpt[0]
	}
	fallbackDaerah := ""
	if scopeDaerah != "" {
		if reqDaerah != "" && !strings.EqualFold(reqDaerah, "ALL") && !strings.EqualFold(CanonicalDaerah(reqDaerah), scopeDaerah) {
			return nil, fmt.Errorf("Akses ditolak: Admin Daerah hanya dapat mengimpor duta untuk wilayah %s.", scopeDaerah)
		}
		fallbackDaerah = scopeDaerah
	} else if reqDaerah != "" && !strings.EqualFold(reqDaerah, "ALL") {
		fallbackDaerah = CanonicalDaerah(reqDaerah)
	}

	if len(rows) == 0 {
		return map[string]any{"success": false, "message": "Tidak ada baris data duta valid untuk diimpor."}, nil
	}

	sysCfg := s.ReadWaConfig(ctx)
	daerahSettingsMap := s.ReadDaerahSettingsMap(ctx)
	_, targetDaerahMap := s.ReadTargetDaerahConfigs(ctx)
	fallbackLembaga := security.SanitizeText(defaultLembaga, 80)

	existingWa := make(map[string]bool)
	existingDutaKey := make(map[string]bool)
	memberCountByPair := make(map[string]int64)

	mRows, err := s.Pool.Query(ctx, `SELECT no_wa_norm, lembaga_zakat, id_duta_lembaga, COALESCE(daerah, '') FROM data_member`)
	if err != nil {
		return nil, err
	}
	for mRows.Next() {
		var wa, lbg, idDuta, rawDaerah string
		if err := mRows.Scan(&wa, &lbg, &idDuta, &rawDaerah); err == nil {
			if wa != "" {
				existingWa[wa] = true
			}
			lbgKey := strings.ToLower(strings.TrimSpace(lbg))
			if lbgKey != "" && idDuta != "" {
				existingDutaKey[lbgKey+"|"+strings.ToLower(strings.TrimSpace(idDuta))] = true
			}
			if lbgKey != "" {
				canonD := CanonicalDaerah(rawDaerah)
				pairKey := strings.ToLower(canonD) + "|" + lbgKey
				memberCountByPair[pairKey]++
			}
		}
	}
	mRows.Close()

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	type pairInfo struct {
		daerah  string
		lembaga string
	}
	affectedPairs := make(map[string]pairInfo)
	updatedTargets := make([]map[string]any, 0)
	importedCount := 0
	skippedDuplicate := 0

	for _, r := range rows {
		nama := security.SanitizeText(r.Nama, 80)
		rawWa := strings.TrimSpace(r.NoWa)
		cleanWa := security.NormalizeWa(rawWa)
		rawPin := strings.TrimSpace(r.Pin)
		pin := "123456"
		if security.IsValidPin(rawPin) {
			pin = rawPin
		}
		lembaga := security.SanitizeText(r.Lembaga, 80)
		if lembaga == "" {
			lembaga = fallbackLembaga
		}
		idDuta := security.SanitizeText(r.IdDuta, 40)
		daerah := CanonicalDaerah(r.Daerah)
		if scopeDaerah != "" {
			daerah = scopeDaerah
		} else if daerah == "" {
			daerah = fallbackDaerah
		}
		idOrg := security.SanitizeText(r.IdOrg, 40)
		if idOrg == "" {
			idOrg = ResolveOrgIdentityForDaerah(sysCfg, daerahSettingsMap, daerah).IdOrganisasiTetap
		}

		if nama == "" || !security.IsValidIndoWa(cleanWa) || lembaga == "" || idDuta == "" {
			continue
		}

		dutaKey := strings.ToLower(lembaga) + "|" + strings.ToLower(idDuta)
		if existingWa[cleanWa] || existingDutaKey[dutaKey] {
			skippedDuplicate++
			continue
		}

		existingWa[cleanWa] = true
		existingDutaKey[dutaKey] = true

		target := int64(r.Target)
		if target <= 0 {
			target = ResolveMemberTarget(targetDaerahMap, daerah, 7000000)
		}

		_, err := tx.Exec(ctx, `
			INSERT INTO data_member (id_organisasi, nama_lengkap, no_wa, no_wa_norm, pin_hash, lembaga_zakat, id_duta_lembaga, daerah, target_pribadi)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, idOrg, nama, rawWa, cleanWa, security.HashPin(pin), lembaga, idDuta, daerah, target)
		if err != nil {
			return nil, err
		}
		importedCount++

		pairKey := strings.ToLower(daerah) + "|" + strings.ToLower(lembaga)
		memberCountByPair[pairKey]++
		affectedPairs[pairKey] = pairInfo{daerah: daerah, lembaga: lembaga}
	}

	if autoCalcTarget && len(affectedPairs) > 0 {
		for pairKey, info := range affectedPairs {
			memberCount := memberCountByPair[pairKey]
			targetPerDuta := ResolveMemberTarget(targetDaerahMap, info.daerah, 7000000)
			targetKolektif := memberCount * targetPerDuta

			var existingID int64
			err := tx.QueryRow(ctx, `
				SELECT id FROM target_lembaga
				WHERE LOWER(COALESCE(daerah, '')) = LOWER($1) AND LOWER(lembaga_zakat) = LOWER($2)
				LIMIT 1
			`, info.daerah, info.lembaga).Scan(&existingID)
			if err == nil && existingID > 0 {
				if _, err := tx.Exec(ctx, `UPDATE target_lembaga SET target_kolektif = $1 WHERE id = $2`, targetKolektif, existingID); err != nil {
					return nil, err
				}
			} else {
				if _, err := tx.Exec(ctx, `
					INSERT INTO target_lembaga (lembaga_zakat, daerah, target_kolektif, template_piagam_path)
					VALUES ($1, $2, $3, $4)
				`, info.lembaga, info.daerah, targetKolektif, "-"); err != nil {
					return nil, err
				}
			}
			scopeLabel := info.daerah
			if scopeLabel == "" {
				scopeLabel = "Global"
			}
			updatedTargets = append(updatedTargets, map[string]any{
				"daerah":         scopeLabel,
				"lembaga":        info.lembaga,
				"memberCount":    memberCount,
				"targetPerDuta":  targetPerDuta,
				"targetKolektif": targetKolektif,
			})
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":          true,
		"importedCount":    importedCount,
		"skippedDuplicate": skippedDuplicate,
		"updatedTargets":   updatedTargets,
		"adminData":        adminData,
	}, nil
}

func (s *Service) UpdateMember(ctx context.Context, sessionToken string, form MemberForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	if form.RowIndex <= 0 {
		return map[string]any{"success": false, "message": "Baris data tidak valid."}, nil
	}

	idOrg := security.SanitizeText(form.IdOrg, 40)
	nama := security.SanitizeText(form.Nama, 80)
	rawWa := strings.TrimSpace(form.NoWa)
	cleanWa := security.NormalizeWa(rawWa)
	pin := strings.TrimSpace(form.Pin)
	lembaga := security.SanitizeText(form.Lembaga, 80)
	idDuta := security.SanitizeText(form.IdDuta, 40)
	target := int64(form.Target)
	if target < 0 {
		target = 0
	}

	if len([]rune(nama)) < 2 {
		return map[string]any{"success": false, "message": "Nama lengkap duta wajib diisi."}, nil
	}
	if idOrg == "" || lembaga == "" || idDuta == "" || !security.IsValidIndoWa(cleanWa) {
		return map[string]any{"success": false, "message": "Pastikan seluruh data dan nomor WhatsApp diisi dengan valid."}, nil
	}
	if pin != "" && !strings.Contains(pin, "••••") && !security.IsValidPin(pin) {
		return map[string]any{"success": false, "message": "PIN baru wajib terdiri dari 6 digit angka."}, nil
	}

	var existingPinHash, existingDaerah, existingLembaga, existingIdDuta, existingWaNorm string
	err = s.Pool.QueryRow(ctx, `
		SELECT pin_hash, COALESCE(daerah, ''), lembaga_zakat, id_duta_lembaga, no_wa_norm
		FROM data_member WHERE id = $1
	`, form.RowIndex).Scan(&existingPinHash, &existingDaerah, &existingLembaga, &existingIdDuta, &existingWaNorm)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Baris data tidak valid."}, nil
		}
		return nil, err
	}
	if scopeDaerah != "" && !strings.EqualFold(CanonicalDaerah(existingDaerah), scopeDaerah) {
		return map[string]any{"success": false, "message": "Akses ditolak: Duta ini berada di luar wilayah daerah " + scopeDaerah + "."}, nil
	}

	// Ensure no duplicate WA on another member
	var dupCount int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_member WHERE no_wa_norm = $1 AND id <> $2`, cleanWa, form.RowIndex).Scan(&dupCount); err != nil {
		return nil, err
	}
	if dupCount > 0 {
		return map[string]any{"success": false, "message": "Nomor WhatsApp ini sudah terdaftar pada member lain."}, nil
	}

	// Ensure no duplicate (lembaga_zakat, id_duta_lembaga) on another member (BUG-04)
	var dupDuta int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM data_member
		WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2) AND id <> $3
	`, lembaga, idDuta, form.RowIndex).Scan(&dupDuta); err != nil {
		return nil, err
	}
	if dupDuta > 0 {
		return map[string]any{"success": false, "message": fmt.Sprintf(`ID Duta "%s" pada lembaga "%s" sudah terdaftar pada member lain.`, idDuta, lembaga)}, nil
	}

	finalPinHash := existingPinHash
	pinChanged := false
	if pin != "" && !strings.Contains(pin, "••••") {
		finalPinHash = security.HashPin(pin)
		pinChanged = true
	}

	daerah := CanonicalDaerah(form.Daerah)
	if scopeDaerah != "" {
		daerah = scopeDaerah
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		UPDATE data_member
		SET id_organisasi = $1, nama_lengkap = $2, no_wa = $3, no_wa_norm = $4, pin_hash = $5,
		    lembaga_zakat = $6, id_duta_lembaga = $7, daerah = $8, target_pribadi = $9
		WHERE id = $10
	`, idOrg, nama, rawWa, cleanWa, finalPinHash, lembaga, idDuta, daerah, target, form.RowIndex)
	if err != nil {
		return nil, err
	}

	// Cascade lembaga_zakat / id_duta_lembaga rename to historical transactions so funds aren't orphaned (BUG-05)
	if !strings.EqualFold(strings.TrimSpace(existingLembaga), lembaga) || !strings.EqualFold(strings.TrimSpace(existingIdDuta), idDuta) {
		if _, err := tx.Exec(ctx, `
			UPDATE rekap_penghimpunan
			SET lembaga_zakat = $1, id_duta_lembaga = $2
			WHERE LOWER(lembaga_zakat) = LOWER($3) AND LOWER(id_duta_lembaga) = LOWER($4)
		`, lembaga, idDuta, existingLembaga, existingIdDuta); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE riwayat_arsip
			SET lembaga_zakat = $1, id_duta_lembaga = $2
			WHERE LOWER(lembaga_zakat) = LOWER($3) AND LOWER(id_duta_lembaga) = LOWER($4)
		`, lembaga, idDuta, existingLembaga, existingIdDuta); err != nil {
			return nil, err
		}
		// Also cascade LK rows referencing the old id_duta_lembaga if id_duta changed
		if !strings.EqualFold(strings.TrimSpace(existingIdDuta), idDuta) {
			if _, err := tx.Exec(ctx, `
				UPDATE rekap_penghimpunan
				SET id_duta_lembaga = $1
				WHERE LOWER(id_duta_lembaga) = LOWER($2) AND UPPER(TRIM(COALESCE(lk, ''))) IN ('SPM', 'ADARA', 'MDR')
			`, idDuta, existingIdDuta); err != nil {
				return nil, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	// Revoke active member sessions if WA or PIN was changed by admin (BUG-03)
	if pinChanged || existingWaNorm != cleanWa {
		_ = s.Sessions.DestroyByUser(ctx, "member", int64(form.RowIndex), existingWaNorm)
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}

func (s *Service) DeleteMember(ctx context.Context, sessionToken string, rowIndex int64) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()
	var targetDaerah, targetWaNorm string
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(daerah, ''), no_wa_norm FROM data_member WHERE id = $1`, rowIndex).Scan(&targetDaerah, &targetWaNorm); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Baris member tidak valid."}, nil
		}
		return nil, err
	}
	if scopeDaerah != "" && !strings.EqualFold(CanonicalDaerah(targetDaerah), scopeDaerah) {
		return map[string]any{"success": false, "message": "Akses ditolak: Duta ini berada di luar wilayah daerah " + scopeDaerah + "."}, nil
	}

	tag, err := s.Pool.Exec(ctx, `DELETE FROM data_member WHERE id = $1`, rowIndex)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return map[string]any{"success": false, "message": "Baris member tidak valid."}, nil
	}
	// Revoke all active sessions of the deleted member (BUG-03)
	_ = s.Sessions.DestroyByUser(ctx, "member", rowIndex, targetWaNorm)

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}

func (s *Service) ResetMemberPinByAdmin(ctx context.Context, sessionToken string, rowIndex int64) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	var nama, noWa, daerah string
	err = s.Pool.QueryRow(ctx, `SELECT nama_lengkap, no_wa, daerah FROM data_member WHERE id = $1`, rowIndex).Scan(&nama, &noWa, &daerah)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Baris member tidak valid."}, nil
		}
		return nil, err
	}
	if scopeDaerah != "" && !strings.EqualFold(CanonicalDaerah(daerah), scopeDaerah) {
		return map[string]any{"success": false, "message": "Akses ditolak: Duta ini berada di luar wilayah daerah " + scopeDaerah + "."}, nil
	}

	newPin := security.GenerateRandomPin()
	if _, err := s.Pool.Exec(ctx, `UPDATE data_member SET pin_hash = $1 WHERE id = $2`, security.HashPin(newPin), rowIndex); err != nil {
		return nil, err
	}

	baseCfg := s.ReadWaConfig(ctx)
	cfg := ResolveWaConfigForDaerah(baseCfg, s.ReadWaGatewayDaerahMap(ctx), daerah)
	waSent := false
	if strings.TrimSpace(cfg.ApiKey) != "" {
		orgIdentity := ResolveOrgIdentityForDaerah(baseCfg, s.ReadDaerahSettingsMap(ctx), daerah)
		urlPortal := orgIdentity.UrlPortal
		if urlPortal == "" {
			urlPortal = "-"
		}
		pesanReset := fmt.Sprintf(
			"Assalamu'alaikum *%s*,\n\nPIN akses Portal Duta Zakat Anda telah di-reset oleh Administrator.\n\n🔑 *PIN Baru Anda:* *%s*\n\nSilakan login menggunakan Nomor WhatsApp dan PIN baru tersebut, lalu segera ganti PIN Anda melalui menu *Ganti PIN* di dalam portal:\n%s",
			nama, newPin, urlPortal,
		)
		waSent = SendSingleWa(cfg, noWa, pesanReset)
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":   true,
		"nama":      nama,
		"newPin":    newPin,
		"waSent":    waSent,
		"adminData": adminData,
	}, nil
}

func (s *Service) SendSingleMemberCapaianWa(ctx context.Context, sessionToken string, rowIndex int64) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, sess.ScopedDaerah())
	if err != nil {
		return nil, err
	}

	var targetMember *model.AdminMemberItem
	for i := range adminData.Members {
		if adminData.Members[i].RowIndex == rowIndex {
			targetMember = &adminData.Members[i]
			break
		}
	}
	if targetMember == nil {
		return map[string]any{"success": false, "message": "Data member tidak ditemukan."}, nil
	}

	cfg := ResolveWaConfigForDaerah(s.ReadWaConfig(ctx), s.ReadWaGatewayDaerahMap(ctx), targetMember.Daerah)
	if strings.TrimSpace(cfg.ApiKey) == "" {
		return map[string]any{"success": false, "message": "API Key WhatsApp Gateway (Global maupun Daerah) belum diisi di Tab 5 (Pengaturan Sistem)."}, nil
	}

	sisa := targetMember.Target - targetMember.Terkumpul
	if sisa < 0 {
		sisa = 0
	}
	persen := fmt.Sprintf("%v", FormatPersenStr(targetMember.Terkumpul, targetMember.Target))
	tglUpdate := FormatTanggalShort(time.Now().In(s.Timezone))
	rincianAkad := BuildRincianAkadTextForList(adminData.JenisList, targetMember.PerJenis)

	daerahSettingsMap := s.ReadDaerahSettingsMap(ctx)
	tplCapaian := cfg.TplCapaian
	rewardMin := adminData.Settings.RewardMinNominal
	rewardPersen := adminData.Settings.RewardPersen
	if canonD := CanonicalDaerahOrWilayah(targetMember.Daerah); canonD != "" {
		if ds, ok := daerahSettingsMap[canonD]; ok {
			if strings.TrimSpace(ds.WaTplCapaian) != "" {
				tplCapaian = ds.WaTplCapaian
			}
			rewardMin = ds.RewardMinNominal
			rewardPersen = ds.RewardPersen
		}
	}

	var rewardLine string
	if targetMember.RewardEligible {
		rewardLine = fmt.Sprintf("🎁 *Estimasi Reward Duta:* *%s* (%g%%)\n", FormatRupiah(targetMember.EstimasiReward), rewardPersen)
	} else {
		rewardLine = fmt.Sprintf("🎁 *Reward Duta:* Belum mencapai syarat minimum (%s)\n", FormatRupiah(rewardMin))
	}

	orgIdentity := ResolveOrgIdentityForDaerah(cfg, daerahSettingsMap, targetMember.Daerah)
	urlPortal := orgIdentity.UrlPortal
	if urlPortal == "" {
		urlPortal = "-"
	}

	pesan := RenderWaTemplate(tplCapaian, map[string]string{
		"nama":            targetMember.Nama,
		"tanggal":         tglUpdate,
		"lembaga":         targetMember.Lembaga,
		"id_duta":         targetMember.IdDuta,
		"id_org":          targetMember.IdOrg,
		"terkumpul":       FormatRupiah(targetMember.Terkumpul),
		"target":          FormatRupiah(targetMember.Target),
		"persen":          persen,
		"sisa":            FormatRupiah(sisa),
		"info_reward":     rewardLine,
		"rincian_akad":    rincianAkad,
		"total_global":    FormatRupiah(adminData.TotalGlobal),
		"url_portal":      urlPortal,
		"nama_organisasi": orgIdentity.NamaOrganisasi,
	})

	if SendSingleWa(cfg, targetMember.NoWa, pesan) {
		return map[string]any{
			"success": true,
			"message": fmt.Sprintf("Laporan capaian berhasil dikirim ke WhatsApp %s (%s)!", targetMember.Nama, targetMember.NoWa),
		}, nil
	}
	return map[string]any{
		"success": false,
		"message": fmt.Sprintf("Gagal mengirim pesan WhatsApp ke %s. Periksa kembali koneksi gateway atau status perangkat WA.", targetMember.Nama),
	}, nil
}

func (s *Service) SendMemberAccountInfo(ctx context.Context, sessionToken string, rowIndex int64) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	var idOrg, nama, noWa, lembaga, idDuta, daerah string
	var target int64
	err = s.Pool.QueryRow(ctx, `
		SELECT id_organisasi, nama_lengkap, no_wa, lembaga_zakat, id_duta_lembaga, daerah, target_pribadi
		FROM data_member WHERE id = $1
	`, rowIndex).Scan(&idOrg, &nama, &noWa, &lembaga, &idDuta, &daerah, &target)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Data member tidak ditemukan."}, nil
		}
		return nil, err
	}
	if scopeDaerah != "" && !strings.EqualFold(CanonicalDaerah(daerah), scopeDaerah) {
		return map[string]any{"success": false, "message": "Akses ditolak: Duta ini berada di luar wilayah daerah " + scopeDaerah + "."}, nil
	}

	baseCfg := s.ReadWaConfig(ctx)
	cfg := ResolveWaConfigForDaerah(baseCfg, s.ReadWaGatewayDaerahMap(ctx), daerah)
	if strings.TrimSpace(cfg.ApiKey) == "" {
		return map[string]any{"success": false, "message": "API Key WhatsApp Gateway (Global maupun Daerah) belum diatur di Tab 5 (Pengaturan Sistem)."}, nil
	}

	daerahSettingsMap := s.ReadDaerahSettingsMap(ctx)
	orgIdentity := ResolveOrgIdentityForDaerah(baseCfg, daerahSettingsMap, daerah)
	urlPortal := orgIdentity.UrlPortal
	if urlPortal == "" {
		urlPortal = "-"
	}
	tplAkun := cfg.TplAkun
	if canonD := CanonicalDaerahOrWilayah(daerah); canonD != "" {
		if ds, ok := daerahSettingsMap[canonD]; ok && strings.TrimSpace(ds.WaTplAkun) != "" {
			tplAkun = ds.WaTplAkun
		}
	}

	pesan := RenderWaTemplate(tplAkun, map[string]string{
		"nama":            nama,
		"no_wa":           noWa,
		"pin":             "••••••",
		"lembaga":         lembaga,
		"id_duta":         idDuta,
		"id_org":          idOrg,
		"target":          FormatRupiah(target),
		"url_portal":      urlPortal,
		"nama_organisasi": orgIdentity.NamaOrganisasi,
	})

	if SendSingleWa(cfg, noWa, pesan) {
		return map[string]any{
			"success": true,
			"message": fmt.Sprintf("Info akun login berhasil dikirim ke WhatsApp %s (%s)!", nama, noWa),
		}, nil
	}
	return map[string]any{
		"success": false,
		"message": "Gagal mengirim pesan WhatsApp. Periksa koneksi gateway atau nomor tujuan.",
	}, nil
}

func (s *Service) SendManualBlastToAll(ctx context.Context, sessionToken string) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, sess.ScopedDaerah())
	if err != nil {
		return nil, err
	}
	waReport := BroadcastCapaianToMembersWithDaerahTpl(s.ReadWaConfig(ctx), s.ReadWaGatewayDaerahMap(ctx), s.ReadDaerahSettingsMap(ctx), s.ReadRewardAndSplitConfig(ctx), s.Timezone, adminData.Members, adminData.TotalGlobal)
	return map[string]any{
		"success":  true,
		"waReport": waReport,
	}, nil
}
