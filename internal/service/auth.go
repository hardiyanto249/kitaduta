package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"kitadutazakat/internal/security"

	"github.com/jackc/pgx/v5"
)

func (s *Service) GetPublicInitData(ctx context.Context) (map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT lembaga_zakat FROM target_lembaga ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]string, 0)
	seen := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil && strings.TrimSpace(name) != "" {
			clean := strings.TrimSpace(name)
			key := strings.ToLower(clean)
			if !seen[key] {
				seen[key] = true
				list = append(list, clean)
			}
		}
	}
	return map[string]any{"lembagaList": list}, nil
}

func (s *Service) RequestForgotPin(ctx context.Context, noWa string) (map[string]any, error) {
	cleanWa := security.NormalizeWa(noWa)
	if !security.IsValidIndoWa(cleanWa) {
		return map[string]any{
			"success": false,
			"message": "Masukkan nomor WhatsApp Indonesia yang valid (contoh: 081234567890).",
		}, nil
	}

	// Rate limit: max 2 requests per 15 minutes
	if !s.RateLimiter.Allow("FORGOT_PIN", cleanWa, 2, 15*time.Minute) {
		return map[string]any{
			"success": false,
			"message": "Terlalu banyak permintaan pemulihan PIN. Silakan tunggu 15 menit sebelum mencoba kembali.",
		}, nil
	}

	genericResp := map[string]any{
		"success": true,
		"message": "Jika nomor WhatsApp terdaftar pada sistem, PIN sementara 6 digit telah dikirimkan ke WhatsApp Anda. Silakan periksa pesan masuk.",
	}

	cfg := s.ReadWaConfig(ctx)
	waDaerahMap := s.ReadWaGatewayDaerahMap(ctx)
	hasAnyDaerahKey := false
	for _, dg := range waDaerahMap {
		if dg.Aktif && strings.TrimSpace(dg.ApiKey) != "" {
			hasAnyDaerahKey = true
			break
		}
	}
	if strings.TrimSpace(cfg.ApiKey) == "" && !hasAnyDaerahKey {
		return map[string]any{
			"success": false,
			"message": "Layanan WhatsApp Gateway belum aktif. Silakan hubungi Administrator untuk bantuan pemulihan PIN.",
		}, nil
	}

	daerahSettingsMap := s.ReadDaerahSettingsMap(ctx)

	// Check member first
	var memberID int64
	var memberNama, memberDaerah string
	err := s.Pool.QueryRow(ctx, `SELECT id, nama_lengkap, daerah FROM data_member WHERE no_wa_norm = $1 LIMIT 1`, cleanWa).Scan(&memberID, &memberNama, &memberDaerah)
	if err == nil {
		tempPin := security.GenerateRandomPin()
		memberOrg := ResolveOrgIdentityForDaerah(cfg, daerahSettingsMap, memberDaerah)
		memberUrlPortal := memberOrg.UrlPortal
		if memberUrlPortal == "" {
			memberUrlPortal = "-"
		}
		pesan := fmt.Sprintf(
			"Assalamu'alaikum *%s*,\n\nKami menerima permintaan pemulihan akses akun Portal Duta Zakat Anda.\n\n🔑 *PIN Sementara Anda:* *%s*\n\nGunakan PIN di atas untuk masuk, lalu segera perbarui PIN Anda melalui tombol *Ganti PIN* di bagian atas dashboard:\n%s\n\n_Abaikan pesan ini jika Anda tidak merasa meminta reset PIN._",
			security.SanitizeText(memberNama, 80), tempPin, memberUrlPortal,
		)
		memberCfg := ResolveWaConfigForDaerah(cfg, waDaerahMap, memberDaerah)
		if strings.TrimSpace(memberCfg.ApiKey) != "" && SendSingleWa(memberCfg, cleanWa, pesan) {
			_, _ = s.Pool.Exec(ctx, `UPDATE data_member SET pin_hash = $1 WHERE id = $2`, security.HashPin(tempPin), memberID)
		} else {
			log.Printf("[ForgotPin] Gagal kirim WA reset PIN member ke: %s", cleanWa)
		}
		return genericResp, nil
	}

	// Check admin
	var adminID int64
	var adminNama, adminDaerah string
	err = s.Pool.QueryRow(ctx, `SELECT id, nama_admin, COALESCE(daerah, '') FROM data_admin WHERE no_wa_norm = $1 LIMIT 1`, cleanWa).Scan(&adminID, &adminNama, &adminDaerah)
	if err == nil {
		if strings.TrimSpace(adminNama) == "" {
			adminNama = "Administrator"
		}
		tempPin := security.GenerateRandomPin()
		adminOrg := ResolveOrgIdentityForDaerah(cfg, daerahSettingsMap, adminDaerah)
		adminUrlPortal := adminOrg.UrlPortal
		if adminUrlPortal == "" {
			adminUrlPortal = "-"
		}
		pesanAdmin := fmt.Sprintf(
			"Assalamu'alaikum *%s*,\n\nBerikut PIN sementara untuk akses *Portal Admin Duta Zakat*:\n\n🔑 *PIN Baru:* *%s*\n\nSilakan login kembali melalui:\n%s",
			security.SanitizeText(adminNama, 80), tempPin, adminUrlPortal,
		)
		adminCfg := ResolveWaConfigForDaerah(cfg, waDaerahMap, adminDaerah)
		if strings.TrimSpace(adminCfg.ApiKey) != "" && SendSingleWa(adminCfg, cleanWa, pesanAdmin) {
			_, _ = s.Pool.Exec(ctx, `UPDATE data_admin SET pin_hash = $1 WHERE id = $2`, security.HashPin(tempPin), adminID)
		} else {
			log.Printf("[ForgotPin] Gagal kirim WA reset PIN admin ke: %s", cleanWa)
		}
		return genericResp, nil
	}

	// Neutral response to prevent account enumeration
	return genericResp, nil
}

type RegisterForm struct {
	Nama       string `json:"nama"`
	NoWa       string `json:"noWa"`
	Pin        string `json:"pin"`
	Lembaga    string `json:"lembaga"`
	Keterangan string `json:"keterangan"`
	FileName   string `json:"fileName"`
	FileData   string `json:"fileData"`
}

func (s *Service) SubmitPendaftaranDuta(ctx context.Context, form RegisterForm) (map[string]any, error) {
	nama := security.SanitizeText(form.Nama, 80)
	rawWa := strings.TrimSpace(form.NoWa)
	cleanWa := security.NormalizeWa(rawWa)
	pin := strings.TrimSpace(form.Pin)
	lembaga := security.SanitizeText(form.Lembaga, 80)
	keterangan := security.SanitizeText(form.Keterangan, 160)

	if len([]rune(nama)) < 3 {
		return map[string]any{"success": false, "message": "Nama lengkap wajib diisi (minimal 3 karakter)."}, nil
	}
	if !security.IsValidIndoWa(cleanWa) {
		return map[string]any{"success": false, "message": "Nomor WhatsApp harus valid (10–15 digit, diawali 08 atau 628)."}, nil
	}
	if !security.IsValidPin(pin) {
		return map[string]any{"success": false, "message": "PIN login wajib terdiri dari tepat 6 digit angka."}, nil
	}
	if lembaga == "" {
		return map[string]any{"success": false, "message": "Silakan pilih mitra lembaga zakat."}, nil
	}
	if len([]rune(keterangan)) < 3 {
		return map[string]any{"success": false, "message": "Domisili / keterangan singkat wajib diisi."}, nil
	}

	// Rate limit: max 3 attempts per 30 minutes
	if !s.RateLimiter.Allow("REGISTER_DUTA", cleanWa, 3, 30*time.Minute) {
		return map[string]any{"success": false, "message": "Terlalu banyak percobaan pendaftaran. Silakan coba lagi nanti."}, nil
	}

	// Verify lembaga exists
	var canonicalLembaga string
	err := s.Pool.QueryRow(ctx, `SELECT lembaga_zakat FROM target_lembaga WHERE LOWER(lembaga_zakat) = LOWER($1) LIMIT 1`, lembaga).Scan(&canonicalLembaga)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Mitra lembaga zakat tidak terdaftar."}, nil
		}
		return nil, err
	}

	// Check already active member
	var exists int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_member WHERE no_wa_norm = $1`, cleanWa).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return map[string]any{"success": false, "message": "Nomor WhatsApp ini sudah terdaftar sebagai member aktif. Silakan langsung masuk."}, nil
	}

	// Check pending registration
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM pendaftaran_duta WHERE no_wa_norm = $1 AND status = 'Pending'`, cleanWa).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return map[string]any{"success": false, "message": "Pengajuan dengan nomor WhatsApp ini masih dalam antrean verifikasi admin."}, nil
	}

	fileURL := "-"
	if strings.TrimSpace(form.FileData) != "" && strings.TrimSpace(form.FileName) != "" {
		relPath, err := s.Storage.SaveDataURI("berkas_pendaftaran", nama, form.FileName, form.FileData)
		if err != nil {
			return map[string]any{"success": false, "message": "Gagal menyimpan berkas pendaftaran: " + err.Error()}, nil
		}
		fileURL = "/uploads/" + relPath
	}

	ts := time.Now().In(s.Timezone).Format("2006-01-02 15:04")
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO pendaftaran_duta (timestamp_str, nama_lengkap, no_wa, no_wa_norm, pin_pilihan, lembaga_pilihan, domisili_keterangan, link_dokumen, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'Pending')
	`, ts, nama, rawWa, cleanWa, security.HashPin(pin), canonicalLembaga, keterangan, fileURL)
	if err != nil {
		return nil, err
	}

	return map[string]any{"success": true}, nil
}

func (s *Service) LoginUser(ctx context.Context, noWa, pin string) (map[string]any, error) {
	cleanWa := security.NormalizeWa(noWa)
	cleanPin := strings.TrimSpace(pin)

	if cleanWa == "" || cleanPin == "" {
		return map[string]any{"success": false, "message": "Nomor WhatsApp dan PIN wajib diisi."}, nil
	}

	const maxAttempts = 5
	const window = 15 * time.Minute

	if s.RateLimiter.Count("LOGIN_FAIL", cleanWa) >= maxAttempts {
		return map[string]any{
			"success": false,
			"message": "Terlalu banyak percobaan login gagal. Akun sementara dikunci. Silakan tunggu 15 menit dan coba lagi.",
		}, nil
	}

	// 1. Check Administrator
	var adminID int64
	var adminRawWa, adminPinHash, adminNama, adminRole, adminDaerah string
	err := s.Pool.QueryRow(ctx, `
		SELECT id, no_wa, pin_hash, nama_admin, COALESCE(admin_role, 'super_admin'), COALESCE(daerah, '')
		FROM data_admin
		WHERE no_wa_norm = $1
		LIMIT 1
	`, cleanWa).Scan(&adminID, &adminRawWa, &adminPinHash, &adminNama, &adminRole, &adminDaerah)

	if err == nil && security.VerifyPinMatch(adminPinHash, cleanPin) {
		s.RateLimiter.Reset("LOGIN_FAIL", cleanWa)

		// Auto-migrate legacy plaintext or SHA256 PIN to strong PBKDF2 hash
		if !security.IsStrongPinHash(adminPinHash) {
			_, _ = s.Pool.Exec(ctx, `UPDATE data_admin SET pin_hash = $1 WHERE id = $2`, security.HashPin(cleanPin), adminID)
		}

		nama := security.SanitizeText(adminNama, 80)
		if nama == "" {
			nama = "Administrator"
		}
		adminRole = strings.ToLower(strings.TrimSpace(adminRole))
		adminDaerah = CanonicalDaerah(adminDaerah)
		if adminRole != "admin_daerah" || adminDaerah == "" {
			adminRole = "super_admin"
			adminDaerah = ""
		}

		sessPayload := security.SessionPayload{
			Role:      "admin",
			AdminRole: adminRole,
			Daerah:    adminDaerah,
			NoWa:      cleanWa,
			RawWa:     adminRawWa,
			Nama:      nama,
			RowIndex:  adminID,
		}
		token, err := s.Sessions.Create(ctx, sessPayload)
		if err != nil {
			return nil, err
		}

		adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, sessPayload.ScopedDaerah())
		if err != nil {
			return nil, err
		}

		return map[string]any{
			"success":      true,
			"role":         "admin",
			"adminRole":    adminRole,
			"adminDaerah":  adminDaerah,
			"sessionToken": token,
			"adminName":    nama,
			"adminWa":      adminRawWa,
			"adminData":    adminData,
		}, nil
	}

	// 2. Check Member
	var memberID int64
	var memberRawWa, memberPinHash string
	err = s.Pool.QueryRow(ctx, `
		SELECT id, no_wa, pin_hash
		FROM data_member
		WHERE no_wa_norm = $1
		LIMIT 1
	`, cleanWa).Scan(&memberID, &memberRawWa, &memberPinHash)

	if err == nil && security.VerifyPinMatch(memberPinHash, cleanPin) {
		s.RateLimiter.Reset("LOGIN_FAIL", cleanWa)

		if !security.IsStrongPinHash(memberPinHash) {
			_, _ = s.Pool.Exec(ctx, `UPDATE data_member SET pin_hash = $1 WHERE id = $2`, security.HashPin(cleanPin), memberID)
		}

		token, err := s.Sessions.Create(ctx, security.SessionPayload{
			Role:     "member",
			NoWa:     cleanWa,
			RawWa:    memberRawWa,
			RowIndex: memberID,
		})
		if err != nil {
			return nil, err
		}

		payload, err := s.BuildMemberDashboardData(ctx, cleanWa)
		if err != nil {
			return nil, err
		}
		payload.SessionToken = token
		return map[string]any{
			"success":      payload.Success,
			"message":      payload.Message,
			"role":         payload.Role,
			"sessionToken": payload.SessionToken,
			"orgInfo":      payload.OrgInfo,
			"pribadi":      payload.Pribadi,
			"global":       payload.Global,
		}, nil
	}

	// Anti-enumeration generic failure message (K-02)
	s.RateLimiter.Increment("LOGIN_FAIL", cleanWa, window)
	return map[string]any{
		"success": false,
		"message": "Nomor WhatsApp atau PIN tidak terdaftar.",
	}, nil
}

func (s *Service) DestroySessionToken(ctx context.Context, token string) (map[string]any, error) {
	_ = s.Sessions.Destroy(ctx, token)
	return map[string]any{"success": true}, nil
}

func (s *Service) RestoreSession(ctx context.Context, sessionToken string) (map[string]any, error) {
	sess, err := s.Sessions.Get(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return map[string]any{"authenticated": false}, nil
	}

	if sess.Role == "admin" {
		adminData, err := s.BuildAdminDashboardDataForDaerah(ctx, sess.ScopedDaerah())
		if err != nil {
			return nil, err
		}
		nama := security.SanitizeText(sess.Nama, 80)
		if nama == "" {
			nama = "Administrator"
		}
		return map[string]any{
			"authenticated": true,
			"success":       true,
			"role":          "admin",
			"adminRole":     sess.AdminRole,
			"adminDaerah":   sess.Daerah,
			"adminName":     nama,
			"adminWa":       sess.RawWa,
			"adminData":     adminData,
		}, nil
	}

	if sess.Role == "member" {
		payload, err := s.BuildMemberDashboardData(ctx, sess.NoWa)
		if err != nil {
			return nil, err
		}
		if payload == nil || !payload.Success {
			_ = s.Sessions.Destroy(ctx, sessionToken)
			return map[string]any{"authenticated": false}, nil
		}
		return map[string]any{
			"authenticated": true,
			"success":       payload.Success,
			"message":       payload.Message,
			"role":          payload.Role,
			"orgInfo":       payload.OrgInfo,
			"pribadi":       payload.Pribadi,
			"global":        payload.Global,
		}, nil
	}

	return map[string]any{"authenticated": false}, nil
}

func (s *Service) GetMemberSessionData(ctx context.Context, sessionToken string) (any, error) {
	sess, err := s.Sessions.RequireMember(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	return s.BuildMemberDashboardData(ctx, sess.NoWa)
}

func (s *Service) ChangeMemberPin(ctx context.Context, sessionToken, oldPin, newPin string) (map[string]any, error) {
	sess, err := s.Sessions.RequireMember(ctx, sessionToken)
	if err != nil {
		return nil, err
	}

	cleanOld := strings.TrimSpace(oldPin)
	cleanNew := strings.TrimSpace(newPin)

	if !security.IsValidPin(cleanNew) {
		return map[string]any{"success": false, "message": "PIN baru wajib terdiri dari tepat 6 digit angka."}, nil
	}
	if cleanOld == cleanNew {
		return map[string]any{"success": false, "message": "PIN baru tidak boleh sama dengan PIN lama."}, nil
	}

	var memberID int64
	var storedHash string
	err = s.Pool.QueryRow(ctx, `SELECT id, pin_hash FROM data_member WHERE no_wa_norm = $1 LIMIT 1`, sess.NoWa).Scan(&memberID, &storedHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{"success": false, "message": "Data member tidak ditemukan."}, nil
		}
		return nil, err
	}

	if !security.VerifyPinMatch(storedHash, cleanOld) {
		return map[string]any{"success": false, "message": "PIN lama yang Anda masukkan tidak sesuai."}, nil
	}

	if _, err := s.Pool.Exec(ctx, `UPDATE data_member SET pin_hash = $1 WHERE id = $2`, security.HashPin(cleanNew), memberID); err != nil {
		return nil, err
	}

	return map[string]any{"success": true, "message": "PIN keamanan Anda berhasil diperbarui!"}, nil
}
