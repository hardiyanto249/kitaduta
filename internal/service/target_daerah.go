package service

import (
	"context"
	"strings"

	"kitadutazakat/internal/model"
)

func DefaultTargetDaerahItems() []model.TargetDaerahItem {
	items := make([]model.TargetDaerahItem, 0, len(DaftarDaerah)+1)
	items = append(items, model.TargetDaerahItem{
		Daerah:        DaerahWilayahBanten,
		Kategori:      "khusus",
		TargetPerDuta: 8000000,
		Urutan:        0,
	})
	for idx, d := range DaftarDaerah {
		items = append(items, model.TargetDaerahItem{
			Daerah:        d,
			Kategori:      "non_khusus",
			TargetPerDuta: 7000000,
			Urutan:        idx + 1,
		})
	}
	return items
}

func (s *Service) ReadTargetDaerahConfigs(ctx context.Context) ([]model.TargetDaerahItem, map[string]int64) {
	defaults := DefaultTargetDaerahItems()
	byLower := make(map[string]*model.TargetDaerahItem, len(defaults))
	out := make([]model.TargetDaerahItem, len(defaults))
	copy(out, defaults)
	for i := range out {
		byLower[strings.ToLower(out[i].Daerah)] = &out[i]
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT daerah, kategori, target_per_duta, urutan
		FROM target_daerah
		ORDER BY urutan ASC, daerah ASC
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var d, kat string
			var tpd int64
			var ur int
			if err := rows.Scan(&d, &kat, &tpd, &ur); err != nil {
				continue
			}
			dTrim := strings.TrimSpace(d)
			if item, ok := byLower[strings.ToLower(dTrim)]; ok {
				if tpd >= 0 {
					item.TargetPerDuta = tpd
				}
				if kat != "" {
					item.Kategori = kat
				}
			}
		}
	}

	tMap := make(map[string]int64, len(out))
	for _, item := range out {
		tMap[strings.ToLower(item.Daerah)] = item.TargetPerDuta
	}
	return out, tMap
}

// ResolveMemberTarget implements Opsi A: member target follows their daerah's configured target_per_duta dynamically.
func ResolveMemberTarget(targetMap map[string]int64, daerah string, fallback int64) int64 {
	canon := CanonicalDaerah(daerah)
	if canon != "" && targetMap != nil {
		if t, ok := targetMap[strings.ToLower(canon)]; ok && t > 0 {
			return t
		}
	}
	return fallback
}

type TargetDaerahFormItem struct {
	Daerah        string          `json:"daerah"`
	TargetPerDuta model.FlexFloat `json:"targetPerDuta"`
}

func (s *Service) SaveTargetDaerahConfig(ctx context.Context, sessionToken string, items []TargetDaerahFormItem) (map[string]any, error) {
	if _, err := s.Sessions.RequireSuperAdmin(ctx, sessionToken); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return map[string]any{"success": false, "message": "Daftar target daerah kosong."}, nil
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	updatedCount := 0
	for _, it := range items {
		rawD := strings.TrimSpace(it.Daerah)
		if rawD == "" {
			continue
		}
		targetVal := int64(it.TargetPerDuta)
		if targetVal < 0 {
			targetVal = 0
		}

		var finalDaerah, kategori string
		var urutan int
		if IsWilayahBantenAlias(rawD) || strings.EqualFold(rawD, DaerahWilayahBanten) {
			finalDaerah = DaerahWilayahBanten
			kategori = "khusus"
			urutan = 0
		} else {
			canon := CanonicalDaerah(rawD)
			if canon == "" {
				continue
			}
			finalDaerah = canon
			kategori = "non_khusus"
			urutan = 10
			for idx, d := range DaftarDaerah {
				if strings.EqualFold(d, canon) {
					urutan = idx + 1
					break
				}
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO target_daerah (daerah, kategori, target_per_duta, urutan, updated_at)
			VALUES ($1, $2, $3, $4, NOW())
			ON CONFLICT (daerah) DO UPDATE
			SET target_per_duta = EXCLUDED.target_per_duta,
			    kategori = EXCLUDED.kategori,
			    updated_at = NOW()
		`, finalDaerah, kategori, targetVal, urutan); err != nil {
			return nil, err
		}

		// Sync data_member.target_pribadi for non_khusus members in this daerah (Opsi A)
		if kategori == "non_khusus" && targetVal > 0 {
			_, _ = tx.Exec(ctx, `
				UPDATE data_member
				SET target_pribadi = $1
				WHERE LOWER(daerah) = LOWER($2)
			`, targetVal, finalDaerah)
		}
		updatedCount++
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	adminData, err := s.BuildAdminDashboardData(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"success":      true,
		"updatedCount": updatedCount,
		"message":      "Pengaturan target Duta Daerah & Duta Wilayah berhasil disimpan dan langsung diterapkan!",
		"adminData":    adminData,
	}, nil
}
