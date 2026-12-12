package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

type ImportRekapRow struct {
	Tanggal string          `json:"tanggal"`
	IdDuta  string          `json:"idDuta"`
	Jenis   string          `json:"jenis"`
	Donatur string          `json:"donatur"`
	Nominal model.FlexFloat `json:"nominal"`
}

func (s *Service) ImportRekapBatch(ctx context.Context, sessionToken, lembaga string, rows []ImportRekapRow, sendWa bool) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	cleanLembaga := security.SanitizeText(lembaga, 80)
	if cleanLembaga == "" || len(rows) == 0 {
		return map[string]any{"success": false, "message": "Tidak ada baris data valid untuk diimpor."}, nil
	}

	now := time.Now().In(s.Timezone)
	tglArsip := now.Format("2006-01-02 15:04")
	today := now.Format("2006-01-02")
	batchId := fmt.Sprintf("BATCH-%s-%03d", now.Format("20060102-150405"), now.Nanosecond()/1e6)

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// 1. Archive existing rows for this lembaga (scoped to daerah if admin_daerah)
	var archivedCount int64
	if scopeDaerah != "" {
		tag, err := tx.Exec(ctx, `
			INSERT INTO riwayat_arsip (tanggal_arsip, tanggal_laporan, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_akumulasi, batch_id, daerah)
			SELECT $1, tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul,
			       CASE WHEN COALESCE(TRIM(batch_id), '') = '' THEN $2 ELSE batch_id END,
			       daerah
			FROM rekap_penghimpunan
			WHERE LOWER(lembaga_zakat) = LOWER($3) AND LOWER(daerah) = LOWER($4)
		`, tglArsip, "ARSIP-"+today, cleanLembaga, scopeDaerah)
		if err != nil {
			return nil, err
		}
		archivedCount = tag.RowsAffected()

		if _, err := tx.Exec(ctx, `DELETE FROM rekap_penghimpunan WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(daerah) = LOWER($2)`, cleanLembaga, scopeDaerah); err != nil {
			return nil, err
		}
	} else {
		tag, err := tx.Exec(ctx, `
			INSERT INTO riwayat_arsip (tanggal_arsip, tanggal_laporan, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_akumulasi, batch_id, daerah)
			SELECT $1, tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul,
			       CASE WHEN COALESCE(TRIM(batch_id), '') = '' THEN $2 ELSE batch_id END,
			       daerah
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

	// 3. Insert new rows
	jenisConfigs := s.ReadJenisConfigs(ctx)
	affectedIds := make(map[string]bool)
	for _, r := range rows {
		cleanId := security.SanitizeText(r.IdDuta, 40)
		affectedIds[strings.ToLower(cleanId)] = true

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
		nom := int64(r.Nominal)
		if nom < 0 {
			nom = 0
		}

		var memberDaerah string
		_ = tx.QueryRow(ctx, `
			SELECT daerah FROM data_member
			WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2)
			LIMIT 1
		`, cleanLembaga, cleanId).Scan(&memberDaerah)
		daerahFinal := CanonicalDaerah(memberDaerah)
		if scopeDaerah != "" {
			if daerahFinal != "" && !strings.EqualFold(daerahFinal, scopeDaerah) {
				// Skip rows belonging to another daerah when imported by admin_daerah
				continue
			}
			daerahFinal = scopeDaerah
		}
		if daerahFinal == "" {
			daerahFinal = DaerahBelumDipetakan
		}

		_, err := tx.Exec(ctx, `
			INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, tgl, cleanLembaga, cleanId, jenis, donatur, nom, batchId, daerahFinal)
		if err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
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
		waReport = BroadcastCapaianToMembers(s.ReadWaConfig(ctx), s.ReadWaGatewayDaerahMap(ctx), s.ReadRewardAndSplitConfig(ctx), s.Timezone, targetMembers, updatedAdminData.TotalGlobal)
	}

	return map[string]any{
		"success":       true,
		"batchId":       batchId,
		"importedCount": len(rows),
		"archivedCount": archivedCount,
		"waReport":      waReport,
		"adminData":     updatedAdminData,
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

	// Find latest archived batch for targetLembaga (scoped if admin_daerah)
	var latestArsipBatch string
	var restoredCount int64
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

	if err == nil && strings.TrimSpace(latestArsipBatch) != "" {
		if scopeDaerah != "" {
			insTag, err := tx.Exec(ctx, `
				INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah)
				SELECT tanggal_laporan, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_akumulasi, batch_id,
				       CASE WHEN COALESCE(TRIM(daerah), '') = '' THEN 'BELUM_DIPETAKAN' ELSE daerah END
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
				INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah)
				SELECT tanggal_laporan, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_akumulasi, batch_id,
				       CASE WHEN COALESCE(TRIM(daerah), '') = '' THEN 'BELUM_DIPETAKAN' ELSE daerah END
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
