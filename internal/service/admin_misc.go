package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"

	"github.com/jackc/pgx/v5"
)

type ApproveApplicantPayload struct {
	RowIndex model.FlexInt   `json:"rowIndex"`
	IdOrg    string          `json:"idOrg"`
	IdDuta   string          `json:"idDuta"`
	Target   model.FlexFloat `json:"target"`
}

func (s *Service) ApproveApplicant(ctx context.Context, sessionToken string, payload ApproveApplicantPayload) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	idOrg := security.SanitizeText(payload.IdOrg, 40)
	idDuta := security.SanitizeText(payload.IdDuta, 40)
	target := int64(payload.Target)
	if target < 0 {
		target = 0
	}

	if idOrg == "" || idDuta == "" {
		return map[string]any{"success": false, "message": "ID Organisasi dan ID Duta Lembaga wajib diisi."}, nil
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var nama, noWa, noWaNorm, storedPin, lembaga, status, appDaerah, domisili string
	err = tx.QueryRow(ctx, `
		SELECT nama_lengkap, no_wa, no_wa_norm, pin_pilihan, lembaga_pilihan, status, COALESCE(daerah, ''), COALESCE(domisili_keterangan, '')
		FROM pendaftaran_duta
		WHERE id = $1
		FOR UPDATE
	`, payload.RowIndex).Scan(&nama, &noWa, &noWaNorm, &storedPin, &lembaga, &status, &appDaerah, &domisili)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Data pendaftar tidak ditemukan."}, nil
		}
		return nil, err
	}
	if strings.TrimSpace(status) != "Pending" {
		return map[string]any{"success": false, "message": "Pendaftar ini sudah diproses sebelumnya."}, nil
	}
	resolvedDaerah := CanonicalDaerah(appDaerah)
	if resolvedDaerah == "" {
		resolvedDaerah = CanonicalDaerah(domisili)
	}
	if scopeDaerah != "" {
		if !strings.EqualFold(resolvedDaerah, scopeDaerah) {
			return map[string]any{"success": false, "message": "Akses ditolak: Pendaftar ini berada di luar wilayah daerah " + scopeDaerah + "."}, nil
		}
		resolvedDaerah = scopeDaerah
	}

	pinHash := strings.TrimSpace(storedPin)
	if !security.IsStrongPinHash(pinHash) && !strings.HasPrefix(pinHash, "SHA256$") {
		pinHash = security.HashPin(pinHash)
	}

	// Ensure WA not already in data_member
	var dup int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM data_member WHERE no_wa_norm = $1`, noWaNorm).Scan(&dup); err != nil {
		return nil, err
	}
	if dup > 0 {
		return map[string]any{"success": false, "message": "Nomor WhatsApp pendaftar sudah terdaftar sebagai member aktif."}, nil
	}

	// Ensure (lembaga_zakat, id_duta_lembaga) is unique (BUG-04)
	var dupDuta int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM data_member
		WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2)
	`, lembaga, idDuta).Scan(&dupDuta); err != nil {
		return nil, err
	}
	if dupDuta > 0 {
		return map[string]any{"success": false, "message": fmt.Sprintf(`ID Duta "%s" pada lembaga "%s" sudah terdaftar pada member lain.`, idDuta, lembaga)}, nil
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO data_member (id_organisasi, nama_lengkap, no_wa, no_wa_norm, pin_hash, lembaga_zakat, id_duta_lembaga, daerah, target_pribadi)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, idOrg, nama, noWa, noWaNorm, pinHash, lembaga, idDuta, resolvedDaerah, target); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `UPDATE pendaftaran_duta SET status = 'Disetujui' WHERE id = $1`, payload.RowIndex); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	baseCfg := s.ReadWaConfig(ctx)
	cfg := ResolveWaConfigForDaerah(baseCfg, s.ReadWaGatewayDaerahMap(ctx), resolvedDaerah)
	waSent := false
	if strings.TrimSpace(cfg.ApiKey) != "" {
		orgIdentity := ResolveOrgIdentityForDaerah(baseCfg, s.ReadDaerahSettingsMap(ctx), resolvedDaerah)
		urlPortal := orgIdentity.UrlPortal
		if urlPortal == "" {
			urlPortal = "-"
		}
		pesanAktivasi := RenderWaTemplate(cfg.TplAktivasi, map[string]string{
			"nama":            nama,
			"id_org":          idOrg,
			"lembaga":         lembaga,
			"id_duta":         idDuta,
			"target":          FormatRupiah(target),
			"no_wa":           noWa,
			"pin":             "••••••",
			"url_portal":      urlPortal,
			"nama_organisasi": orgIdentity.NamaOrganisasi,
		})
		waSent = SendSingleWa(cfg, noWa, pesanAktivasi)
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":   true,
		"waSent":    waSent,
		"adminData": adminData,
	}, nil
}

func (s *Service) RejectApplicant(ctx context.Context, sessionToken string, rowIndex int64) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()
	if scopeDaerah != "" {
		var appDaerah, domisili string
		if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(daerah, ''), COALESCE(domisili_keterangan, '') FROM pendaftaran_duta WHERE id = $1`, rowIndex).Scan(&appDaerah, &domisili); err != nil {
			return map[string]any{"success": false, "message": "Baris pendaftar tidak valid."}, nil
		}
		resolved := CanonicalDaerah(appDaerah)
		if resolved == "" {
			resolved = CanonicalDaerah(domisili)
		}
		if !strings.EqualFold(resolved, scopeDaerah) {
			return map[string]any{"success": false, "message": "Akses ditolak: Pendaftar ini berada di luar wilayah daerah " + scopeDaerah + "."}, nil
		}
	}

	tag, err := s.Pool.Exec(ctx, `UPDATE pendaftaran_duta SET status = 'Ditolak' WHERE id = $1`, rowIndex)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return map[string]any{"success": false, "message": "Baris pendaftar tidak valid."}, nil
	}

	adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}

type LembagaForm struct {
	RowIndex         model.FlexInt   `json:"rowIndex"`
	Nama             string          `json:"nama"`
	Daerah           string          `json:"daerah"`
	Target           model.FlexFloat `json:"target"`
	CertImageData    string          `json:"certImageData"`
	CertFileName     string          `json:"certFileName"`
	RemoveCustomCert bool            `json:"removeCustomCert"`
}

func (s *Service) AddLembaga(ctx context.Context, sessionToken string, form LembagaForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	namaBaru := security.SanitizeText(form.Nama, 80)
	targetBaru := int64(form.Target)
	if targetBaru < 0 {
		targetBaru = 0
	}
	if namaBaru == "" {
		return map[string]any{"success": false, "message": "Nama lembaga wajib diisi."}, nil
	}

	daerahTarget := ""
	if scopeDaerah != "" {
		if strings.TrimSpace(form.Daerah) != "" && !strings.EqualFold(CanonicalDaerah(form.Daerah), scopeDaerah) {
			return nil, errors.New("Akses ditolak: Admin Daerah hanya dapat menambahkan Mitra Lembaga untuk wilayah " + scopeDaerah + ".")
		}
		daerahTarget = scopeDaerah
	} else if strings.TrimSpace(form.Daerah) != "" && !strings.EqualFold(strings.TrimSpace(form.Daerah), "ALL") && !strings.EqualFold(strings.TrimSpace(form.Daerah), "GLOBAL") {
		daerahTarget = CanonicalDaerah(form.Daerah)
		if daerahTarget == "" {
			return map[string]any{"success": false, "message": "Wilayah daerah mitra lembaga tidak valid."}, nil
		}
	}

	var exists int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM target_lembaga
		WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(COALESCE(daerah, '')) = LOWER($2)
	`, namaBaru, daerahTarget).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		scopeLabel := "Global"
		if daerahTarget != "" {
			scopeLabel = daerahTarget
		}
		return map[string]any{"success": false, "message": fmt.Sprintf(`Lembaga zakat "%s" (%s) sudah terdaftar.`, namaBaru, scopeLabel)}, nil
	}

	templatePath := "-"
	if strings.TrimSpace(form.CertImageData) != "" && strings.TrimSpace(form.CertFileName) != "" {
		relPath, err := s.Storage.SaveDataURI("template_piagam", "Piagam_"+namaBaru, form.CertFileName, form.CertImageData)
		if err != nil {
			return map[string]any{"success": false, "message": "Gagal mengunggah desain piagam: " + err.Error()}, nil
		}
		templatePath = relPath
	}

	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO target_lembaga (lembaga_zakat, daerah, target_kolektif, template_piagam_path)
		VALUES ($1, $2, $3, $4)
	`, namaBaru, daerahTarget, targetBaru, templatePath); err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForScope(ctx, sess, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}

func (s *Service) UpdateLembaga(ctx context.Context, sessionToken string, form LembagaForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	namaBaru := security.SanitizeText(form.Nama, 80)
	targetBaru := int64(form.Target)
	if targetBaru < 0 {
		targetBaru = 0
	}
	if form.RowIndex <= 0 || namaBaru == "" {
		return map[string]any{"success": false, "message": "Data lembaga tidak valid."}, nil
	}

	var namaLama, daerahLama, templatePath string
	err = s.Pool.QueryRow(ctx, `SELECT lembaga_zakat, COALESCE(daerah, ''), template_piagam_path FROM target_lembaga WHERE id = $1`, form.RowIndex).Scan(&namaLama, &daerahLama, &templatePath)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Data lembaga tidak valid."}, nil
		}
		return nil, err
	}

	daerahTarget := strings.TrimSpace(daerahLama)
	if scopeDaerah != "" {
		if !strings.EqualFold(CanonicalDaerah(daerahLama), scopeDaerah) {
			return nil, errors.New("Akses ditolak: Anda hanya dapat mengubah Mitra Lembaga milik daerah " + scopeDaerah + ".")
		}
		daerahTarget = scopeDaerah
	} else {
		// Consistent with AddLembaga: empty, "ALL", or "GLOBAL" means Global (BUG-13)
		reqD := strings.TrimSpace(form.Daerah)
		if reqD == "" || strings.EqualFold(reqD, "ALL") || strings.EqualFold(reqD, "GLOBAL") {
			daerahTarget = ""
		} else {
			daerahTarget = CanonicalDaerah(reqD)
			if daerahTarget == "" {
				return map[string]any{"success": false, "message": "Wilayah daerah mitra lembaga tidak valid."}, nil
			}
		}
	}

	var dup int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM target_lembaga
		WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(COALESCE(daerah, '')) = LOWER($2) AND id <> $3
	`, namaBaru, daerahTarget, form.RowIndex).Scan(&dup); err != nil {
		return nil, err
	}
	if dup > 0 {
		return map[string]any{"success": false, "message": fmt.Sprintf(`Lembaga zakat "%s" sudah terdaftar pada wilayah tersebut.`, namaBaru)}, nil
	}

	if form.RemoveCustomCert {
		templatePath = "-"
	} else if strings.TrimSpace(form.CertImageData) != "" && strings.TrimSpace(form.CertFileName) != "" {
		relPath, err := s.Storage.SaveDataURI("template_piagam", "Piagam_"+namaBaru, form.CertFileName, form.CertImageData)
		if err != nil {
			return map[string]any{"success": false, "message": "Gagal mengunggah desain piagam baru: " + err.Error()}, nil
		}
		templatePath = relPath
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE target_lembaga
		SET lembaga_zakat = $1, daerah = $2, target_kolektif = $3, template_piagam_path = $4
		WHERE id = $5
	`, namaBaru, daerahTarget, targetBaru, templatePath, form.RowIndex); err != nil {
		return nil, err
	}

	if namaLama != "" && namaLama != namaBaru {
		if daerahTarget != "" {
			if _, err := tx.Exec(ctx, `UPDATE data_member SET lembaga_zakat = $1 WHERE LOWER(lembaga_zakat) = LOWER($2) AND LOWER(COALESCE(daerah, '')) = LOWER($3)`, namaBaru, namaLama, daerahTarget); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE rekap_penghimpunan SET lembaga_zakat = $1 WHERE LOWER(lembaga_zakat) = LOWER($2) AND LOWER(COALESCE(daerah, '')) = LOWER($3)`, namaBaru, namaLama, daerahTarget); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE riwayat_arsip SET lembaga_zakat = $1 WHERE LOWER(lembaga_zakat) = LOWER($2) AND LOWER(COALESCE(daerah, '')) = LOWER($3)`, namaBaru, namaLama, daerahTarget); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE pendaftaran_duta SET lembaga_pilihan = $1 WHERE LOWER(lembaga_pilihan) = LOWER($2) AND LOWER(COALESCE(daerah, '')) = LOWER($3)`, namaBaru, namaLama, daerahTarget); err != nil {
				return nil, err
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE data_member SET lembaga_zakat = $1 WHERE LOWER(lembaga_zakat) = LOWER($2)`, namaBaru, namaLama); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE rekap_penghimpunan SET lembaga_zakat = $1 WHERE LOWER(lembaga_zakat) = LOWER($2)`, namaBaru, namaLama); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE riwayat_arsip SET lembaga_zakat = $1 WHERE LOWER(lembaga_zakat) = LOWER($2)`, namaBaru, namaLama); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE pendaftaran_duta SET lembaga_pilihan = $1 WHERE LOWER(lembaga_pilihan) = LOWER($2)`, namaBaru, namaLama); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE whitelist_duta_khusus SET lembaga_zakat = $1 WHERE LOWER(lembaga_zakat) = LOWER($2)`, namaBaru, namaLama); err != nil {
				return nil, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForScope(ctx, sess, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}

func (s *Service) DeleteLembaga(ctx context.Context, sessionToken string, rowIndex int64) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	var namaLbg, rowDaerah string
	err = s.Pool.QueryRow(ctx, `SELECT lembaga_zakat, COALESCE(daerah, '') FROM target_lembaga WHERE id = $1`, rowIndex).Scan(&namaLbg, &rowDaerah)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Baris lembaga tidak valid."}, nil
		}
		return nil, err
	}

	if scopeDaerah != "" && !strings.EqualFold(CanonicalDaerah(rowDaerah), scopeDaerah) {
		return nil, errors.New("Akses ditolak: Anda hanya dapat menghapus Mitra Lembaga milik daerah " + scopeDaerah + ".")
	}

	var usedCount int
	if strings.TrimSpace(rowDaerah) != "" {
		if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_member WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(COALESCE(daerah, '')) = LOWER($2)`, namaLbg, rowDaerah).Scan(&usedCount); err != nil {
			return nil, err
		}
	} else {
		if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_member WHERE LOWER(lembaga_zakat) = LOWER($1)`, namaLbg).Scan(&usedCount); err != nil {
			return nil, err
		}
	}
	if usedCount > 0 {
		return map[string]any{
			"success": false,
			"message": fmt.Sprintf(`Tidak dapat menghapus "%s" karena masih terdapat %d member aktif yang terdaftar di lembaga ini.`, namaLbg, usedCount),
		}, nil
	}

	var rekapCount int
	if strings.TrimSpace(rowDaerah) != "" {
		if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM rekap_penghimpunan WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(COALESCE(daerah, '')) = LOWER($2)`, namaLbg, rowDaerah).Scan(&rekapCount); err != nil {
			return nil, err
		}
	} else {
		if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM rekap_penghimpunan WHERE LOWER(lembaga_zakat) = LOWER($1)`, namaLbg).Scan(&rekapCount); err != nil {
			return nil, err
		}
	}
	if rekapCount > 0 {
		return map[string]any{
			"success": false,
			"message": fmt.Sprintf(`Tidak dapat menghapus "%s" karena masih terdapat %d baris transaksi penghimpunan aktif pada lembaga ini.`, namaLbg, rekapCount),
		}, nil
	}

	if _, err := s.Pool.Exec(ctx, `DELETE FROM target_lembaga WHERE id = $1`, rowIndex); err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForScope(ctx, sess, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}

func (s *Service) TestSendWa(ctx context.Context, sessionToken, targetPhone string) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}

	cfg := s.ReadWaConfig(ctx)
	if strings.TrimSpace(cfg.ApiKey) == "" {
		return map[string]any{"success": false, "message": "API Key / Token WhatsApp masih kosong. Silakan simpan pengaturan terlebih dahulu."}, nil
	}

	urlPortal := cfg.UrlPortal
	if urlPortal == "" {
		urlPortal = "-"
	}
	pesanTes := fmt.Sprintf(
		"✅ *Tes Koneksi Portal Duta Zakat Berhasil!*\n\n• Provider Gateway: *%s*\n• Organisasi: *%s*\n• Tautan Portal: %s",
		strings.ToUpper(cfg.Provider), cfg.NamaOrganisasi, urlPortal,
	)

	if SendSingleWa(cfg, targetPhone, pesanTes) {
		return map[string]any{"success": true, "message": "Pesan tes berhasil dikirim ke " + targetPhone + "!"}, nil
	}
	return map[string]any{"success": false, "message": "Gagal mengirim pesan. Periksa kembali API Key, Provider, Endpoint URL, atau status perangkat WhatsApp Anda."}, nil
}

type AdminForm struct {
	RowIndex  model.FlexInt `json:"rowIndex"`
	Nama      string        `json:"nama"`
	NoWa      string        `json:"noWa"`
	Pin       string        `json:"pin"`
	AdminRole string        `json:"adminRole"`
	Daerah    string        `json:"daerah"`
}

func normalizeAdminRoleAndDaerah(roleInput, daerahInput string) (string, string, string) {
	r := strings.ToLower(strings.TrimSpace(roleInput))
	if r == "" || r == "super_admin" {
		return "super_admin", "", ""
	}
	if r == "admin_daerah" {
		d := CanonicalDaerah(daerahInput)
		if d == "" {
			return "", "", "Untuk role Admin Daerah, wajib memilih salah satu dari 8 daerah resmi."
		}
		return "admin_daerah", d, ""
	}
	return "", "", "Role administrator tidak valid (pilih super_admin atau admin_daerah)."
}

func (s *Service) AddAdmin(ctx context.Context, sessionToken string, form AdminForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	rawWa := strings.TrimSpace(form.NoWa)
	cleanWa := security.NormalizeWa(rawWa)
	nama := security.SanitizeText(form.Nama, 80)
	pin := strings.TrimSpace(form.Pin)

	var adminRole, adminDaerah, roleErr string
	if scopeDaerah != "" {
		reqRole := strings.ToLower(strings.TrimSpace(form.AdminRole))
		if reqRole == "super_admin" {
			return nil, errors.New("Akses ditolak: Admin Daerah tidak dapat membuat akun Super Admin.")
		}
		if strings.TrimSpace(form.Daerah) != "" && !strings.EqualFold(CanonicalDaerah(form.Daerah), scopeDaerah) {
			return nil, errors.New("Akses ditolak: Admin Daerah hanya dapat menambahkan admin untuk wilayah " + scopeDaerah + ".")
		}
		adminRole = "admin_daerah"
		adminDaerah = scopeDaerah
	} else {
		adminRole, adminDaerah, roleErr = normalizeAdminRoleAndDaerah(form.AdminRole, form.Daerah)
		if roleErr != "" {
			return map[string]any{"success": false, "message": roleErr}, nil
		}
	}

	if len([]rune(nama)) < 2 {
		return map[string]any{"success": false, "message": "Nama administrator minimal 2 karakter."}, nil
	}
	if !security.IsValidIndoWa(cleanWa) {
		return map[string]any{"success": false, "message": "Nomor WhatsApp administrator tidak valid (10–15 digit, diawali 08 atau 628)."}, nil
	}
	if !security.IsValidPin(pin) {
		return map[string]any{"success": false, "message": "PIN akses admin wajib terdiri dari 6 digit angka."}, nil
	}

	var exists int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_admin WHERE no_wa_norm = $1`, cleanWa).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return map[string]any{"success": false, "message": "Nomor WhatsApp ini sudah terdaftar sebagai administrator."}, nil
	}

	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO data_admin (no_wa, no_wa_norm, pin_hash, nama_admin, admin_role, daerah)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, rawWa, cleanWa, security.HashPin(pin), nama, adminRole, adminDaerah); err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardDataForScope(ctx, sess, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}

func (s *Service) UpdateAdmin(ctx context.Context, sessionToken string, form AdminForm) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	rawWa := strings.TrimSpace(form.NoWa)
	cleanWa := security.NormalizeWa(rawWa)
	nama := security.SanitizeText(form.Nama, 80)
	pin := strings.TrimSpace(form.Pin)

	if form.RowIndex <= 0 || len([]rune(nama)) < 2 || !security.IsValidIndoWa(cleanWa) {
		return map[string]any{"success": false, "message": "Nama dan nomor WhatsApp administrator wajib diisi dengan valid."}, nil
	}
	if pin != "" && !security.IsValidPin(pin) {
		return map[string]any{"success": false, "message": "PIN baru administrator wajib terdiri dari tepat 6 digit angka."}, nil
	}

	var oldNoWa, oldNoWaNorm, oldPinHash, oldRole, oldDaerah string
	err = s.Pool.QueryRow(ctx, `SELECT no_wa, no_wa_norm, pin_hash, COALESCE(admin_role, 'super_admin'), COALESCE(daerah, '') FROM data_admin WHERE id = $1`, form.RowIndex).Scan(&oldNoWa, &oldNoWaNorm, &oldPinHash, &oldRole, &oldDaerah)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Baris administrator tidak valid."}, nil
		}
		return nil, err
	}

	var adminRole, adminDaerah, roleErr string
	if scopeDaerah != "" {
		if !strings.EqualFold(strings.TrimSpace(oldRole), "admin_daerah") || !strings.EqualFold(CanonicalDaerah(oldDaerah), scopeDaerah) {
			return nil, errors.New("Akses ditolak: Anda hanya dapat mengubah akun Admin Daerah milik wilayah " + scopeDaerah + ".")
		}
		reqRole := strings.ToLower(strings.TrimSpace(form.AdminRole))
		if reqRole == "super_admin" {
			return nil, errors.New("Akses ditolak: Admin Daerah tidak dapat mengubah role menjadi Super Admin.")
		}
		if strings.TrimSpace(form.Daerah) != "" && !strings.EqualFold(CanonicalDaerah(form.Daerah), scopeDaerah) {
			return nil, errors.New("Akses ditolak: Admin Daerah tidak dapat memindahkan admin ke wilayah lain.")
		}
		adminRole = "admin_daerah"
		adminDaerah = scopeDaerah
	} else {
		adminRole, adminDaerah, roleErr = normalizeAdminRoleAndDaerah(form.AdminRole, form.Daerah)
		if roleErr != "" {
			return map[string]any{"success": false, "message": roleErr}, nil
		}
		if sess.NoWa == oldNoWaNorm && adminRole != "super_admin" {
			return map[string]any{"success": false, "message": "Anda tidak dapat menurunkan role akun Super Admin Anda sendiri yang sedang aktif."}, nil
		}
	}

	var dup int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_admin WHERE no_wa_norm = $1 AND id <> $2`, cleanWa, form.RowIndex).Scan(&dup); err != nil {
		return nil, err
	}
	if dup > 0 {
		return map[string]any{"success": false, "message": "Nomor WhatsApp tersebut sudah digunakan oleh administrator lain."}, nil
	}

	finalPinHash := oldPinHash
	if pin != "" {
		finalPinHash = security.HashPin(pin)
	}

	if _, err := s.Pool.Exec(ctx, `
		UPDATE data_admin SET no_wa = $1, no_wa_norm = $2, pin_hash = $3, nama_admin = $4, admin_role = $5, daerah = $6
		WHERE id = $7
	`, rawWa, cleanWa, finalPinHash, nama, adminRole, adminDaerah, form.RowIndex); err != nil {
		return nil, err
	}

	// Notify admin via WA if credentials changed
	cfg := ResolveWaConfigForDaerah(s.ReadWaConfig(ctx), s.ReadWaGatewayDaerahMap(ctx), adminDaerah)
	if strings.TrimSpace(cfg.ApiKey) != "" && (pin != "" || oldNoWaNorm != cleanWa) {
		pinLine := ""
		if pin != "" {
			pinLine = "• Status PIN: *PIN telah diperbarui*\n"
		}
		pesanNotif := fmt.Sprintf(
			"Assalamu'alaikum *%s*,\n\nInformasi akun *Administrator Portal Duta Zakat* Anda baru saja diperbarui.\n• Nama: *%s*\n• Nomor WA Login: %s\n%s\nJika Anda tidak merasa melakukan perubahan ini, segera hubungi koordinator utama.",
			nama, nama, rawWa, pinLine,
		)
		SendSingleWa(cfg, rawWa, pesanNotif)
	}

	// Update active session if editing self; otherwise revoke target admin's sessions if role/daerah/PIN/WA changed (BUG-03)
	if sess.NoWa == oldNoWaNorm {
		sess.NoWa = cleanWa
		sess.RawWa = rawWa
		sess.Nama = nama
		sess.AdminRole = adminRole
		sess.Daerah = adminDaerah
		_ = s.Sessions.Update(ctx, sessionToken, *sess)
	} else if pin != "" || oldNoWaNorm != cleanWa || !strings.EqualFold(oldRole, adminRole) || !strings.EqualFold(oldDaerah, adminDaerah) {
		_ = s.Sessions.DestroyByUser(ctx, "admin", int64(form.RowIndex), oldNoWaNorm)
	}

	adminData, err := s.BuildAdminDashboardDataForScope(ctx, sess, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":      true,
		"updatedAdmin": map[string]any{"nama": nama, "noWa": rawWa, "adminRole": adminRole, "daerah": adminDaerah},
		"adminData":    adminData,
	}, nil
}

func (s *Service) DeleteAdmin(ctx context.Context, sessionToken string, rowIndex int64) (map[string]any, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	scopeDaerah := sess.ScopedDaerah()

	var targetWaNorm, targetRole, targetDaerah string
	err = s.Pool.QueryRow(ctx, `SELECT no_wa_norm, COALESCE(admin_role, 'super_admin'), COALESCE(daerah, '') FROM data_admin WHERE id = $1`, rowIndex).Scan(&targetWaNorm, &targetRole, &targetDaerah)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Baris administrator tidak valid."}, nil
		}
		return nil, err
	}

	if scopeDaerah != "" {
		if !strings.EqualFold(strings.TrimSpace(targetRole), "admin_daerah") || !strings.EqualFold(CanonicalDaerah(targetDaerah), scopeDaerah) {
			return nil, errors.New("Akses ditolak: Anda hanya dapat menghapus akun Admin Daerah milik wilayah " + scopeDaerah + ".")
		}
	}

	if targetWaNorm == sess.NoWa {
		return map[string]any{"success": false, "message": "Anda tidak dapat menghapus akun administrator Anda sendiri yang sedang aktif."}, nil
	}

	var count int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_admin`).Scan(&count); err != nil {
		return nil, err
	}
	if count <= 1 {
		return map[string]any{"success": false, "message": "Tidak dapat menghapus satu-satunya akun administrator yang tersisa."}, nil
	}

	if _, err := s.Pool.Exec(ctx, `DELETE FROM data_admin WHERE id = $1`, rowIndex); err != nil {
		return nil, err
	}
	// Revoke all active sessions of the deleted admin (BUG-03)
	_ = s.Sessions.DestroyByUser(ctx, "admin", rowIndex, targetWaNorm)

	adminData, err := s.BuildAdminDashboardDataForScope(ctx, sess, scopeDaerah)
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "adminData": adminData}, nil
}
