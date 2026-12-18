package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

// DefaultJenisConfigs returns the 6 built-in canonical jenis aligned with API_DOCUMENTATION.html.
func DefaultJenisConfigs() []model.JenisPenghimpunanItem {
	return []model.JenisPenghimpunanItem{
		{ProgramId: "zakat_fitrah", Nama: "Zakat Fitrah", Aliases: "fitrah,zakat_fitrah", Visible: true, IsDefault: true, PersenLaz: 12.5, PersenDaerah: 50, PersenWilayah: 37.5, Urutan: 1},
		{ProgramId: "zakat_maal", Nama: "Zakat Maal/Zakat Profesi", Aliases: "maal,profesi,zakat_maal,zakat maal,zakat profesi", Visible: true, IsDefault: true, PersenLaz: 12.5, PersenDaerah: 50, PersenWilayah: 37.5, Urutan: 2},
		{ProgramId: "fidyah", Nama: "Fidyah", Aliases: "fidyah", Visible: true, IsDefault: true, PersenLaz: 12.5, PersenDaerah: 50, PersenWilayah: 37.5, Urutan: 3},
		{ProgramId: "infak_sedekah", Nama: "Infak Sedekah", Aliases: "sedekah,infak_sedekah,infak", Visible: true, IsDefault: true, PersenLaz: 20, PersenDaerah: 50, PersenWilayah: 30, Urutan: 4},
		{ProgramId: "infak_terikat_daerah", Nama: "Infak Terikat Daerah", Aliases: "infak_terikat,infak_terikat_daerah,infak terikat", Visible: true, IsDefault: true, PersenLaz: 10, PersenDaerah: 70, PersenWilayah: 20, Urutan: 5},
		{ProgramId: "infak_palestina", Nama: "Infak Palestina", Aliases: "infak_palestina,palestina,dunia_islam,bantuan dunia islam", Visible: true, IsDefault: true, PersenLaz: 15, PersenDaerah: 35, PersenWilayah: 50, Urutan: 6},
	}
}

func SlugifyProgramId(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = nonSlugRe.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	if len(s) > 60 {
		s = strings.TrimRight(s[:60], "_")
	}
	return s
}

func (s *Service) ReadJenisConfigs(ctx context.Context) []model.JenisPenghimpunanItem {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, program_id, nama, aliases, visible, is_default,
		       persen_laz, persen_daerah, persen_wilayah, urutan
		FROM jenis_penghimpunan
		ORDER BY urutan ASC, id ASC
	`)
	if err != nil {
		return DefaultJenisConfigs()
	}
	defer rows.Close()

	list := make([]model.JenisPenghimpunanItem, 0)
	for rows.Next() {
		var item model.JenisPenghimpunanItem
		var pLaz, pDaerah, pWilayah float64
		if err := rows.Scan(
			&item.ID, &item.ProgramId, &item.Nama, &item.Aliases,
			&item.Visible, &item.IsDefault,
			&pLaz, &pDaerah, &pWilayah, &item.Urutan,
		); err != nil {
			continue
		}
		item.ProgramId = strings.TrimSpace(item.ProgramId)
		item.Nama = strings.TrimSpace(item.Nama)
		item.Aliases = strings.TrimSpace(item.Aliases)
		item.PersenLaz = model.FlexFloat(pLaz)
		item.PersenDaerah = model.FlexFloat(pDaerah)
		item.PersenWilayah = model.FlexFloat(pWilayah)
		list = append(list, item)
	}
	if len(list) == 0 {
		return DefaultJenisConfigs()
	}
	return list
}

func VisibleJenisNames(configs []model.JenisPenghimpunanItem) []string {
	out := make([]string, 0, len(configs))
	for _, c := range configs {
		if c.Visible {
			out = append(out, c.Nama)
		}
	}
	return out
}

func AllJenisNames(configs []model.JenisPenghimpunanItem) []string {
	out := make([]string, 0, len(configs))
	for _, c := range configs {
		out = append(out, c.Nama)
	}
	return out
}

func VisibleJenisSet(configs []model.JenisPenghimpunanItem) map[string]bool {
	m := make(map[string]bool, len(configs))
	for _, c := range configs {
		if c.Visible {
			m[strings.ToLower(c.Nama)] = true
		}
	}
	return m
}

func NewZeroPerJenisFromList(jenisList []string) map[string]int64 {
	m := make(map[string]int64, len(jenisList))
	for _, j := range jenisList {
		m[j] = 0
	}
	return m
}

// ResolveJenisFromConfigs matches input against nama, program_id, or aliases in configs.
// Returns (programID, canonicalNama, visible, ok).
func ResolveJenisFromConfigs(configs []model.JenisPenghimpunanItem, input string) (string, string, bool, bool) {
	in := strings.ToLower(strings.TrimSpace(input))
	if in == "" {
		return "", "", false, false
	}
	for _, c := range configs {
		if strings.ToLower(c.Nama) == in || strings.ToLower(c.ProgramId) == in {
			return c.ProgramId, c.Nama, c.Visible, true
		}
		if c.Aliases != "" {
			for _, part := range strings.Split(c.Aliases, ",") {
				if strings.ToLower(strings.TrimSpace(part)) == in {
					return c.ProgramId, c.Nama, c.Visible, true
				}
			}
		}
	}
	// Fallback to built-in normalizer for legacy aliases
	if pid, nama, ok := NormalizeJenisFromProgram(input); ok {
		for _, c := range configs {
			if strings.EqualFold(c.ProgramId, pid) || strings.EqualFold(c.Nama, nama) {
				return c.ProgramId, c.Nama, c.Visible, true
			}
		}
		return pid, nama, true, true
	}
	return "", "", false, false
}

// syncPembagianAkadJSON keeps pengaturan_sistem.PEMBAGIAN_AKAD_JSON in sync for backward compatibility.
func (s *Service) syncPembagianAkadJSON(ctx context.Context) {
	configs := s.ReadJenisConfigs(ctx)
	m := make(map[string]model.SplitAkad, len(configs))
	for _, c := range configs {
		m[c.Nama] = model.SplitAkad{
			Laz:     c.PersenLaz,
			Daerah:  c.PersenDaerah,
			Wilayah: c.PersenWilayah,
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO pengaturan_sistem (parameter, nilai, updated_at)
		VALUES ('PEMBAGIAN_AKAD_JSON', $1, NOW())
		ON CONFLICT (parameter) DO UPDATE SET nilai = EXCLUDED.nilai, updated_at = NOW()
	`, string(b))
}

type JenisForm struct {
	ID            model.FlexInt   `json:"id"`
	ProgramId     string          `json:"programId"`
	Nama          string          `json:"nama"`
	Aliases       string          `json:"aliases"`
	Visible       bool            `json:"visible"`
	PersenLaz     model.FlexFloat `json:"persenLaz"`
	PersenDaerah  model.FlexFloat `json:"persenDaerah"`
	PersenWilayah model.FlexFloat `json:"persenWilayah"`
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func (s *Service) AddJenisPenghimpunan(ctx context.Context, sessionToken string, form JenisForm) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}

	nama := security.SanitizeText(form.Nama, 80)
	if nama == "" {
		return map[string]any{"success": false, "message": "Nama jenis penghimpunan wajib diisi."}, nil
	}

	programId := SlugifyProgramId(form.ProgramId)
	if programId == "" {
		programId = SlugifyProgramId(nama)
	}
	if programId == "" {
		return map[string]any{"success": false, "message": "Kode/program_id tidak valid."}, nil
	}

	aliases := security.SanitizeText(form.Aliases, 250)
	pLaz := clampPct(float64(form.PersenLaz))
	pDaerah := clampPct(float64(form.PersenDaerah))
	pWilayah := clampPct(float64(form.PersenWilayah))
	if pLaz == 0 && pDaerah == 0 && pWilayah == 0 {
		pLaz, pDaerah, pWilayah = 15, 50, 35
	}
	if sum := pLaz + pDaerah + pWilayah; math.Abs(sum-100.0) > 0.01 {
		return map[string]any{
			"success": false,
			"message": fmt.Sprintf("Total persentase pembagian (LAZ + Daerah + Wilayah) harus tepat 100%% (saat ini %.2f%%).", sum),
		}, nil
	}

	var exists int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM jenis_penghimpunan
		WHERE LOWER(program_id) = LOWER($1) OR LOWER(nama) = LOWER($2)
	`, programId, nama).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return map[string]any{"success": false, "message": "Nama jenis atau kode program_id sudah terdaftar."}, nil
	}

	var maxUrutan int
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(MAX(urutan), 6) FROM jenis_penghimpunan`).Scan(&maxUrutan)

	_, err := s.Pool.Exec(ctx, `
		INSERT INTO jenis_penghimpunan (program_id, nama, aliases, visible, is_default, persen_laz, persen_daerah, persen_wilayah, urutan)
		VALUES ($1, $2, $3, $4, FALSE, $5, $6, $7, $8)
	`, programId, nama, aliases, form.Visible, pLaz, pDaerah, pWilayah, maxUrutan+1)
	if err != nil {
		return nil, err
	}

	s.syncPembagianAkadJSON(ctx)
	adminData, err := s.BuildAdminDashboardData(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":   true,
		"message":   "Jenis penghimpunan baru berhasil ditambahkan.",
		"adminData": adminData,
	}, nil
}

func (s *Service) UpdateJenisPenghimpunan(ctx context.Context, sessionToken string, form JenisForm) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}
	id := int64(form.ID)
	if id <= 0 {
		return map[string]any{"success": false, "message": "ID jenis tidak valid."}, nil
	}

	var isDefault bool
	var curNama, curProgramId string
	if err := s.Pool.QueryRow(ctx, `SELECT is_default, nama, program_id FROM jenis_penghimpunan WHERE id = $1`, id).Scan(&isDefault, &curNama, &curProgramId); err != nil {
		return map[string]any{"success": false, "message": "Jenis penghimpunan tidak ditemukan."}, nil
	}

	pLaz := clampPct(float64(form.PersenLaz))
	pDaerah := clampPct(float64(form.PersenDaerah))
	pWilayah := clampPct(float64(form.PersenWilayah))
	if sum := pLaz + pDaerah + pWilayah; math.Abs(sum-100.0) > 0.01 {
		return map[string]any{
			"success": false,
			"message": fmt.Sprintf("Total persentase pembagian (LAZ + Daerah + Wilayah) harus tepat 100%% (saat ini %.2f%%).", sum),
		}, nil
	}
	aliases := security.SanitizeText(form.Aliases, 250)

	if isDefault {
		// 6 jenis bawaan: nama & program_id dikunci demi kompatibilitas API 3rd party; visible, split, aliases boleh diubah
		_, err := s.Pool.Exec(ctx, `
			UPDATE jenis_penghimpunan
			SET visible = $1, persen_laz = $2, persen_daerah = $3, persen_wilayah = $4, aliases = $5, updated_at = NOW()
			WHERE id = $6
		`, form.Visible, pLaz, pDaerah, pWilayah, aliases, id)
		if err != nil {
			return nil, err
		}
	} else {
		nama := security.SanitizeText(form.Nama, 80)
		if nama == "" {
			nama = curNama
		}
		programId := SlugifyProgramId(form.ProgramId)
		if programId == "" {
			programId = curProgramId
		}
		var dup int
		if err := s.Pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM jenis_penghimpunan
			WHERE id <> $1 AND (LOWER(program_id) = LOWER($2) OR LOWER(nama) = LOWER($3))
		`, id, programId, nama).Scan(&dup); err != nil {
			return nil, err
		}
		if dup > 0 {
			return map[string]any{"success": false, "message": "Nama jenis atau kode program_id sudah digunakan jenis lain."}, nil
		}
		_, err := s.Pool.Exec(ctx, `
			UPDATE jenis_penghimpunan
			SET program_id = $1, nama = $2, aliases = $3, visible = $4,
			    persen_laz = $5, persen_daerah = $6, persen_wilayah = $7, updated_at = NOW()
			WHERE id = $8
		`, programId, nama, aliases, form.Visible, pLaz, pDaerah, pWilayah, id)
		if err != nil {
			return nil, err
		}
		// Keep existing transactions aligned if custom jenis was renamed
		if !strings.EqualFold(curNama, nama) {
			_, _ = s.Pool.Exec(ctx, `UPDATE rekap_penghimpunan SET jenis_penghimpunan = $1 WHERE LOWER(jenis_penghimpunan) = LOWER($2)`, nama, curNama)
			_, _ = s.Pool.Exec(ctx, `UPDATE transaksi_khusus SET jenis_kanonik = $1, program_id = $2 WHERE LOWER(jenis_kanonik) = LOWER($3) OR LOWER(program_id) = LOWER($4)`, nama, programId, curNama, curProgramId)
		}
	}

	s.syncPembagianAkadJSON(ctx)
	adminData, err := s.BuildAdminDashboardData(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":   true,
		"message":   "Pengaturan jenis penghimpunan berhasil diperbarui.",
		"adminData": adminData,
	}, nil
}

func (s *Service) ToggleJenisVisible(ctx context.Context, sessionToken string, id int64, visible bool) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}
	if id <= 0 {
		return map[string]any{"success": false, "message": "ID jenis tidak valid."}, nil
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE jenis_penghimpunan SET visible = $1, updated_at = NOW() WHERE id = $2
	`, visible, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return map[string]any{"success": false, "message": "Jenis penghimpunan tidak ditemukan."}, nil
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

func (s *Service) DeleteJenisPenghimpunan(ctx context.Context, sessionToken string, id int64) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}
	if id <= 0 {
		return map[string]any{"success": false, "message": "ID jenis tidak valid."}, nil
	}

	var isDefault bool
	var nama string
	if err := s.Pool.QueryRow(ctx, `SELECT is_default, nama FROM jenis_penghimpunan WHERE id = $1`, id).Scan(&isDefault, &nama); err != nil {
		return map[string]any{"success": false, "message": "Jenis penghimpunan tidak ditemukan."}, nil
	}
	if isDefault {
		return map[string]any{
			"success": false,
			"message": "6 jenis bawaan (" + nama + ") tidak boleh dihapus. Gunakan centang Visible untuk menyembunyikannya dari tampilan & perhitungan target.",
		}, nil
	}

	if _, err := s.Pool.Exec(ctx, `DELETE FROM jenis_penghimpunan WHERE id = $1 AND is_default = FALSE`, id); err != nil {
		return nil, err
	}

	s.syncPembagianAkadJSON(ctx)
	adminData, err := s.BuildAdminDashboardData(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":   true,
		"message":   "Jenis penghimpunan '" + nama + "' berhasil dihapus.",
		"adminData": adminData,
	}, nil
}
