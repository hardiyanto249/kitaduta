package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

type SinglePenghimpunanForm struct {
	KabKota     string          `json:"kabKota"`
	Daerah      string          `json:"daerah"`
	Lembaga     string          `json:"lembaga"`
	Lk          string          `json:"lk"`
	IdDuta      string          `json:"idDuta"`
	Jenis       string          `json:"jenis"`
	Nominal     model.FlexFloat `json:"nominal"`
	Tanggal     string          `json:"tanggal"`
	Donatur     string          `json:"donatur"`
	SendWa      bool            `json:"sendWa"`
	ActiveScope string          `json:"activeScope"`
}

func (s *Service) AddSinglePenghimpunan(ctx context.Context, sessionToken string, form SinglePenghimpunanForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	lockedDaerah := sess.ScopedDaerah()

	cleanLembaga := security.SanitizeText(form.Lembaga, 80)
	cleanIdDuta := security.SanitizeText(form.IdDuta, 40)
	nom := int64(form.Nominal)
	if cleanLembaga == "" || cleanIdDuta == "" || nom <= 0 {
		return map[string]any{"success": false, "message": "Lembaga, ID Duta, dan Nominal (> 0) wajib diisi."}, nil
	}

	lkCanon := CanonicalLK(form.Lk)
	if lkCanon == "" && IsLKName(cleanLembaga) {
		lkCanon = CanonicalLK(cleanLembaga)
	}

	rawDaerah := strings.TrimSpace(form.Daerah)
	if rawDaerah == "" {
		rawDaerah = strings.TrimSpace(form.KabKota)
	}
	daerahFinal := CanonicalDaerahOrWilayah(rawDaerah)
	if daerahFinal == "" {
		var memberDaerah string
		_ = s.Pool.QueryRow(ctx, `
			SELECT daerah FROM data_member
			WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2)
			LIMIT 1
		`, cleanLembaga, cleanIdDuta).Scan(&memberDaerah)
		if strings.TrimSpace(memberDaerah) == "" && (lkCanon != "" || IsLKName(cleanLembaga)) {
			_ = s.Pool.QueryRow(ctx, `
				SELECT daerah FROM data_member
				WHERE LOWER(id_duta_lembaga) = LOWER($1)
				LIMIT 1
			`, cleanIdDuta).Scan(&memberDaerah)
		}
		daerahFinal = CanonicalDaerahOrWilayah(memberDaerah)
	}
	if lockedDaerah != "" {
		if daerahFinal != "" && !strings.EqualFold(daerahFinal, lockedDaerah) {
			return nil, fmt.Errorf("Akses ditolak: Admin Daerah hanya dapat menginput untuk wilayah %s.", lockedDaerah)
		}
		daerahFinal = lockedDaerah
	}
	if daerahFinal == "" {
		daerahFinal = DaerahBelumDipetakan
	}

	now := time.Now().In(s.Timezone)
	tgl := security.SanitizeText(form.Tanggal, 30)
	if tgl == "" {
		tgl = now.Format("2006-01-02")
	}
	jenisConfigs := s.ReadJenisConfigs(ctx)
	jenis := security.SanitizeText(form.Jenis, 60)
	if jenis == "" {
		jenis = "Infak Sedekah"
	} else if _, canon, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenis); ok {
		jenis = canon
	}
	donatur := security.SanitizeText(form.Donatur, 100)
	if donatur == "" {
		donatur = "Input Manual Admin"
	}
	batchId := fmt.Sprintf("MANUAL-%s-%03d", now.Format("20060102-150405"), now.Nanosecond()/1e6)

	_, err = s.Pool.Exec(ctx, `
		INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah, lk)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, tgl, cleanLembaga, cleanIdDuta, jenis, donatur, nom, batchId, daerahFinal, lkCanon)
	if err != nil {
		return nil, err
	}

	// Outbound REST API Auto-Push Hak Daerah
	rewardSplit := s.ReadRewardAndSplitConfig(ctx)
	porsi := rewardSplit.PembagianAkad[jenis]
	hakDaerahNom := int64(math.Round((float64(nom) * float64(porsi.Daerah)) / 100.0))
	outboundRes := s.PushHakDaerahOutbound(ctx, daerahFinal, []HakDaerahTxItem{{
		Tanggal:          FormatDateDisplay(tgl),
		Lembaga:          cleanLembaga,
		Lk:               lkCanon,
		IdDuta:           cleanIdDuta,
		Jenis:            jenis,
		Donatur:          donatur,
		Nominal:          nom,
		PersenDaerah:     float64(porsi.Daerah),
		NominalHakDaerah: hakDaerahNom,
		BatchId:          batchId,
	}}, false)

	effectiveScope := s.ResolveEffectiveAdminScope(sess, form.ActiveScope)
	updatedAdminData, err := s.BuildAdminDashboardDataForScope(ctx, sess, effectiveScope)
	if err != nil {
		return nil, err
	}

	waReport := model.WaReport{Sent: 0, Failed: 0, Skipped: !form.SendWa}
	if form.SendWa {
		targetMembers := make([]model.AdminMemberItem, 0, 1)
		for _, m := range updatedAdminData.Members {
			if strings.EqualFold(m.Lembaga, cleanLembaga) && strings.EqualFold(m.IdDuta, cleanIdDuta) {
				targetMembers = append(targetMembers, m)
				break
			}
		}
		if len(targetMembers) > 0 {
			waReport = BroadcastCapaianToMembersWithDaerahTpl(
				s.ReadWaConfig(ctx),
				s.ReadWaGatewayDaerahMap(ctx),
				s.ReadDaerahSettingsMap(ctx),
				rewardSplit,
				s.Timezone,
				targetMembers,
				updatedAdminData.TotalGlobal,
			)
		}
	}

	return map[string]any{
		"success":      true,
		"batchId":      batchId,
		"outboundSync": outboundRes,
		"waReport":     waReport,
		"adminData":    updatedAdminData,
	}, nil
}

type ImportRekapRow struct {
	Tanggal string          `json:"tanggal"`
	IdDuta  string          `json:"idDuta"`
	Jenis   string          `json:"jenis"`
	Donatur string          `json:"donatur"`
	Lk      string          `json:"lk"`
	Nominal model.FlexFloat `json:"nominal"`
}

func (s *Service) ImportRekapBatch(ctx context.Context, sessionToken, lembaga string, rows []ImportRekapRow, sendWa bool, optionalDaerah ...string) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	reqDaerah := ""
	if len(optionalDaerah) > 0 {
		reqDaerah = strings.TrimSpace(optionalDaerah[0])
	}
	importMode := "replace"
	if len(optionalDaerah) > 1 && strings.EqualFold(strings.TrimSpace(optionalDaerah[1]), "append") {
		importMode = "append"
	}
	targetDaerah := ""
	if scopeDaerah != "" {
		if reqDaerah != "" && !strings.EqualFold(reqDaerah, "ALL") && !strings.EqualFold(CanonicalDaerah(reqDaerah), scopeDaerah) {
			return nil, fmt.Errorf("Akses ditolak: Admin Daerah hanya dapat mengimpor rekap untuk wilayah %s.", scopeDaerah)
		}
		targetDaerah = scopeDaerah
	} else if reqDaerah != "" && !strings.EqualFold(reqDaerah, "ALL") {
		targetDaerah = CanonicalDaerah(reqDaerah)
	}

	cleanLembaga := security.SanitizeText(lembaga, 80)
	if cleanLembaga == "" || len(rows) == 0 {
		return map[string]any{"success": false, "message": "Tidak ada baris data valid untuk diimpor."}, nil
	}

	now := time.Now().In(s.Timezone)
	tglArsip := now.Format("2006-01-02 15:04")
	today := now.Format("2006-01-02")
	batchPrefix := "BATCH"
	if importMode == "append" {
		batchPrefix = "APPEND"
	}
	batchId := fmt.Sprintf("%s-%s-%03d", batchPrefix, now.Format("20060102-150405"), now.Nanosecond()/1e6)

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// 1. Archive existing rows for this lembaga ONLY in "replace" mode (skipped in "append" mode)
	var archivedCount int64
	if importMode != "append" {
		if targetDaerah != "" {
			tag, err := tx.Exec(ctx, `
				INSERT INTO riwayat_arsip (tanggal_arsip, tanggal_laporan, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_akumulasi, batch_id, daerah, lk)
				SELECT $1, tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul,
				       CASE WHEN COALESCE(TRIM(batch_id), '') = '' THEN $2 ELSE batch_id END,
				       daerah, COALESCE(lk, '')
				FROM rekap_penghimpunan
				WHERE LOWER(lembaga_zakat) = LOWER($3) AND LOWER(daerah) = LOWER($4)
			`, tglArsip, "ARSIP-"+today, cleanLembaga, targetDaerah)
			if err != nil {
				return nil, err
			}
			archivedCount = tag.RowsAffected()

			if _, err := tx.Exec(ctx, `DELETE FROM rekap_penghimpunan WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(daerah) = LOWER($2)`, cleanLembaga, targetDaerah); err != nil {
				return nil, err
			}
		} else {
			tag, err := tx.Exec(ctx, `
				INSERT INTO riwayat_arsip (tanggal_arsip, tanggal_laporan, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_akumulasi, batch_id, daerah, lk)
				SELECT $1, tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul,
				       CASE WHEN COALESCE(TRIM(batch_id), '') = '' THEN $2 ELSE batch_id END,
				       daerah, COALESCE(lk, '')
				FROM rekap_penghimpunan
				WHERE LOWER(lembaga_zakat) = LOWER($3)
			`, tglArsip, "ARSIP-"+today, cleanLembaga)
			if err != nil {
				return nil, err
			}
			archivedCount = tag.RowsAffected()

			if _, err := tx.Exec(ctx, `DELETE FROM rekap_penghimpunan WHERE LOWER(lembaga_zakat) = LOWER($1)`, cleanLembaga); err != nil {
				return nil, err
			}
		}
	}

	// 3. Insert new rows
	jenisConfigs := s.ReadJenisConfigs(ctx)
	rewardSplitCfg := s.ReadRewardAndSplitConfig(ctx)
	affectedIds := make(map[string]bool)
	insertedByDaerah := make(map[string][]HakDaerahTxItem)
	importedCount := 0
	skippedCount := 0
	for _, r := range rows {
		cleanId := security.SanitizeText(r.IdDuta, 40)
		nom := int64(r.Nominal)
		if cleanId == "" || nom <= 0 {
			skippedCount++
			continue
		}

		tgl := security.SanitizeText(r.Tanggal, 30)
		if tgl == "" {
			tgl = today
		}
		jenis := security.SanitizeText(r.Jenis, 60)
		if jenis == "" {
			jenis = "Infak Sedekah"
		} else if _, canon, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenis); ok {
			jenis = canon
		}
		donatur := security.SanitizeText(r.Donatur, 100)
		if donatur == "" {
			donatur = "Akumulasi Lembaga"
		}

		lkCanon := CanonicalLK(r.Lk)
		if lkCanon == "" && IsLKName(cleanLembaga) {
			lkCanon = CanonicalLK(cleanLembaga)
		}

		var memberDaerah string
		_ = tx.QueryRow(ctx, `
			SELECT daerah FROM data_member
			WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2)
			LIMIT 1
		`, cleanLembaga, cleanId).Scan(&memberDaerah)
		if strings.TrimSpace(memberDaerah) == "" && (lkCanon != "" || IsLKName(cleanLembaga)) {
			_ = tx.QueryRow(ctx, `
				SELECT daerah FROM data_member
				WHERE LOWER(id_duta_lembaga) = LOWER($1)
				LIMIT 1
			`, cleanId).Scan(&memberDaerah)
		}
		daerahFinal := CanonicalDaerah(memberDaerah)
		if scopeDaerah != "" {
			if daerahFinal != "" && !strings.EqualFold(daerahFinal, scopeDaerah) {
				// Skip rows belonging to another daerah when imported by admin_daerah
				skippedCount++
				continue
			}
			daerahFinal = scopeDaerah
		} else if targetDaerah != "" {
			daerahFinal = targetDaerah
		}
		if daerahFinal == "" {
			daerahFinal = DaerahBelumDipetakan
		}

		_, err := tx.Exec(ctx, `
			INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah, lk)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, tgl, cleanLembaga, cleanId, jenis, donatur, nom, batchId, daerahFinal, lkCanon)
		if err != nil {
			return nil, err
		}
		affectedIds[strings.ToLower(cleanId)] = true
		importedCount++
		if canonOut := CanonicalDaerahOrWilayah(daerahFinal); canonOut != "" && nom > 0 {
			porsi := rewardSplitCfg.PembagianAkad[jenis]
			hakNom := int64(math.Round((float64(nom) * float64(porsi.Daerah)) / 100.0))
			insertedByDaerah[canonOut] = append(insertedByDaerah[canonOut], HakDaerahTxItem{
				Tanggal:          FormatDateDisplay(tgl),
				Lembaga:          cleanLembaga,
				IdDuta:           cleanId,
				Jenis:            jenis,
				Donatur:          donatur,
				Nominal:          nom,
				PersenDaerah:     float64(porsi.Daerah),
				NominalHakDaerah: hakNom,
				BatchId:          batchId,
			})
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	// Auto-push Outbound REST API Hak Daerah for each affected daerah
	outboundReports := make(map[string]model.OutboundSyncResult)
	for dName, txList := range insertedByDaerah {
		res := s.PushHakDaerahOutbound(ctx, dName, txList, false)
		if res.Attempted {
			outboundReports[dName] = res
		}
	}

	updatedAdminData, err := s.BuildAdminDashboardDataForDaerah(ctx, scopeDaerah)
	if err != nil {
		return nil, err
	}

	waReport := model.WaReport{Sent: 0, Failed: 0, Skipped: false}
	if sendWa {
		targetMembers := make([]model.AdminMemberItem, 0)
		for _, m := range updatedAdminData.Members {
			if strings.EqualFold(m.Lembaga, cleanLembaga) && affectedIds[strings.ToLower(m.IdDuta)] {
				targetMembers = append(targetMembers, m)
			}
		}
		waReport = BroadcastCapaianToMembersWithDaerahTpl(s.ReadWaConfig(ctx), s.ReadWaGatewayDaerahMap(ctx), s.ReadDaerahSettingsMap(ctx), rewardSplitCfg, s.Timezone, targetMembers, updatedAdminData.TotalGlobal)
	}

	return map[string]any{
		"success":         true,
		"batchId":         batchId,
		"importMode":      importMode,
		"importedCount":   importedCount,
		"skippedCount":    skippedCount,
		"archivedCount":   archivedCount,
		"waReport":        waReport,
		"outboundReports": outboundReports,
		"adminData":       updatedAdminData,
	}, nil
}

func (s *Service) RollbackImportBatch(ctx context.Context, sessionToken, batchId string) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	cleanBatch := strings.TrimSpace(batchId)
	if cleanBatch == "" {
		return map[string]any{"success": false, "message": "Batch ID tidak valid."}, nil
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Find target lembaga for this active batch
	var targetLembaga string
	if scopeDaerah != "" {
		err = tx.QueryRow(ctx, `SELECT lembaga_zakat FROM rekap_penghimpunan WHERE batch_id = $1 AND LOWER(daerah) = LOWER($2) LIMIT 1`, cleanBatch, scopeDaerah).Scan(&targetLembaga)
	} else {
		err = tx.QueryRow(ctx, `SELECT lembaga_zakat FROM rekap_penghimpunan WHERE batch_id = $1 LIMIT 1`, cleanBatch).Scan(&targetLembaga)
	}
	if err != nil {
		return map[string]any{"success": false, "message": "Hanya batch aktif pada wilayah Anda yang dapat dibatalkan."}, nil
	}

	// Delete active batch rows
	var deletedCount int64
	if scopeDaerah != "" {
		delTag, err := tx.Exec(ctx, `DELETE FROM rekap_penghimpunan WHERE batch_id = $1 AND LOWER(daerah) = LOWER($2)`, cleanBatch, scopeDaerah)
		if err != nil {
			return nil, err
		}
		deletedCount = delTag.RowsAffected()
	} else {
		delTag, err := tx.Exec(ctx, `DELETE FROM rekap_penghimpunan WHERE batch_id = $1`, cleanBatch)
		if err != nil {
			return nil, err
		}
		deletedCount = delTag.RowsAffected()
	}

	// Find latest archived batch for targetLembaga ONLY when rolling back a Replace batch (prefix "BATCH-").
	// Batches created by Append ("APPEND-"), single manual input ("MANUAL-"), or REST API ("API-" / "APIBATCH-")
	// never archived previous active rows, so restoring archives on rollback would duplicate active funds.
	var latestArsipBatch string
	var restoredCount int64
	if strings.HasPrefix(strings.ToUpper(cleanBatch), "BATCH-") {
		if scopeDaerah != "" {
			err = tx.QueryRow(ctx, `
				SELECT batch_id FROM riwayat_arsip
				WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(daerah) = LOWER($2)
				ORDER BY id DESC
				LIMIT 1
			`, targetLembaga, scopeDaerah).Scan(&latestArsipBatch)
		} else {
			err = tx.QueryRow(ctx, `
				SELECT batch_id FROM riwayat_arsip
				WHERE LOWER(lembaga_zakat) = LOWER($1)
				ORDER BY id DESC
				LIMIT 1
			`, targetLembaga).Scan(&latestArsipBatch)
		}
	} else {
		err = fmt.Errorf("skip restore for non-replace batch")
	}

	if err == nil && strings.TrimSpace(latestArsipBatch) != "" {
		if scopeDaerah != "" {
			insTag, err := tx.Exec(ctx, `
				INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah, lk)
				SELECT tanggal_laporan, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_akumulasi, batch_id,
				       CASE WHEN COALESCE(TRIM(daerah), '') = '' THEN 'BELUM_DIPETAKAN' ELSE daerah END,
				       COALESCE(lk, '')
				FROM riwayat_arsip
				WHERE LOWER(lembaga_zakat) = LOWER($1) AND batch_id = $2 AND LOWER(daerah) = LOWER($3)
				ORDER BY id ASC
			`, targetLembaga, latestArsipBatch, scopeDaerah)
			if err != nil {
				return nil, err
			}
			restoredCount = insTag.RowsAffected()
			if _, err := tx.Exec(ctx, `DELETE FROM riwayat_arsip WHERE LOWER(lembaga_zakat) = LOWER($1) AND batch_id = $2 AND LOWER(daerah) = LOWER($3)`, targetLembaga, latestArsipBatch, scopeDaerah); err != nil {
				return nil, err
			}
		} else {
			insTag, err := tx.Exec(ctx, `
				INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah, lk)
				SELECT tanggal_laporan, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_akumulasi, batch_id,
				       CASE WHEN COALESCE(TRIM(daerah), '') = '' THEN 'BELUM_DIPETAKAN' ELSE daerah END,
				       COALESCE(lk, '')
				FROM riwayat_arsip
				WHERE LOWER(lembaga_zakat) = LOWER($1) AND batch_id = $2
				ORDER BY id ASC
			`, targetLembaga, latestArsipBatch)
			if err != nil {
				return nil, err
			}
			restoredCount = insTag.RowsAffected()
			if _, err := tx.Exec(ctx, `DELETE FROM riwayat_arsip WHERE LOWER(lembaga_zakat) = LOWER($1) AND batch_id = $2`, targetLembaga, latestArsipBatch); err != nil {
				return nil, err
			}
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
		"success":       true,
		"deletedCount":  deletedCount,
		"restoredCount": restoredCount,
		"adminData":     adminData,
	}, nil
}
