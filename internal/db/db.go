package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/001_init.sql
var initSQL string

func ConnectAndMigrate(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	if _, err := pool.Exec(ctx, initSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("run init migration: %w", err)
	}

	if err := seedDefaults(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("seed defaults: %w", err)
	}

	return pool, nil
}

func seedDefaults(ctx context.Context, pool *pgxpool.Pool) error {
	var lembagaCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM target_lembaga`).Scan(&lembagaCount); err != nil {
		return err
	}
	if lembagaCount == 0 {
		_, err := pool.Exec(ctx, `
			INSERT INTO target_lembaga (lembaga_zakat, target_kolektif, template_piagam_path)
			VALUES ('BAZNAS', 500000000, '-')
		`)
		if err != nil {
			return err
		}
		log.Println("[DB] Seeded default target_lembaga: BAZNAS (Rp 500.000.000)")
	}

	var adminCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_admin`).Scan(&adminCount); err != nil {
		return err
	}
	if adminCount == 0 {
		_, err := pool.Exec(ctx, `
			INSERT INTO data_admin (no_wa, no_wa_norm, pin_hash, nama_admin)
			VALUES ($1, $2, $3, $4)
		`, "081234567890", security.NormalizeWa("081234567890"), security.HashPin("999999"), "Admin Utama")
		if err != nil {
			return err
		}
		log.Println("[DB] Seeded default admin -> No_WA: 081234567890 | PIN: 999999")
	}

	// One-time sync of existing custom PEMBAGIAN_AKAD_JSON splits into jenis_penghimpunan
	var syncedFlag string
	_ = pool.QueryRow(ctx, `SELECT nilai FROM pengaturan_sistem WHERE parameter = 'JENIS_SPLIT_SYNCED'`).Scan(&syncedFlag)
	if syncedFlag == "" {
		var splitJSON string
		if err := pool.QueryRow(ctx, `SELECT nilai FROM pengaturan_sistem WHERE parameter = 'PEMBAGIAN_AKAD_JSON'`).Scan(&splitJSON); err == nil && splitJSON != "" {
			var parsed map[string]model.SplitAkad
			if err := json.Unmarshal([]byte(splitJSON), &parsed); err == nil {
				for nama, sp := range parsed {
					_, _ = pool.Exec(ctx, `
						UPDATE jenis_penghimpunan
						SET persen_laz = $1, persen_daerah = $2, persen_wilayah = $3, updated_at = NOW()
						WHERE LOWER(nama) = LOWER($4)
					`, float64(sp.Laz), float64(sp.Daerah), float64(sp.Wilayah), nama)
				}
			}
		}
		_, _ = pool.Exec(ctx, `
			INSERT INTO pengaturan_sistem (parameter, nilai, updated_at)
			VALUES ('JENIS_SPLIT_SYNCED', '1', NOW())
			ON CONFLICT (parameter) DO NOTHING
		`)
	}

	return nil
}
