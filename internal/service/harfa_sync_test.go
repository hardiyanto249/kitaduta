package service_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"kitadutazakat/internal/db"
	"kitadutazakat/internal/security"
	"kitadutazakat/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHarfaSyncEndToEnd(t *testing.T) {
	adminDSN := os.Getenv("UAT_PG_ADMIN_URL")
	if adminDSN == "" {
		t.Skip("Set UAT_PG_ADMIN_URL to run PostgreSQL end-to-end Harfa sync UAT")
	}

	ctx := context.Background()
	const uatDB = "kitadutazakat_uat_harfa"
	adminPool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect admin pg: %v", err)
	}
	defer adminPool.Close()

	_, _ = adminPool.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, uatDB)
	_, _ = adminPool.Exec(ctx, `DROP DATABASE IF EXISTS `+uatDB)
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE `+uatDB); err != nil {
		t.Fatalf("create db: %v", err)
	}
	defer func() {
		_, _ = adminPool.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, uatDB)
		_, _ = adminPool.Exec(ctx, `DROP DATABASE IF EXISTS `+uatDB)
	}()

	uatDSN := "postgres://postgres:postgres@127.0.0.1:5432/" + uatDB + "?sslmode=disable"
	pool, err := db.ConnectAndMigrate(ctx, uatDSN)
	if err != nil {
		t.Fatalf("migrate uat db: %v", err)
	}
	defer pool.Close()

	// Seed custom Wakaf Tunai (alias 'wakaf'), Tangerang member, manual rows, and simulated shared LAZMitra transaksi table
	_, err = pool.Exec(ctx, `
		INSERT INTO jenis_penghimpunan (program_id, nama, aliases, visible, is_default, persen_laz, persen_daerah, persen_wilayah, urutan)
		VALUES ('wakaf_tunai', 'Wakaf Tunai', 'wakaf,wakaf_tunai,wakaf tunai', true, false, 15, 50, 35, 7)
		ON CONFLICT (program_id) DO NOTHING;

		INSERT INTO data_member (id_organisasi, nama_lengkap, no_wa, no_wa_norm, pin_hash, lembaga_zakat, id_duta_lembaga, target_pribadi, daerah)
		VALUES ('ORG-1', 'Duta Harfa Tangerang', '081200001111', '6281200001111', 'x', 'HARFA', 'TG101', 5000000, 'Kota Tangerang');

		INSERT INTO transaksi_khusus (trx_hash, laz_id, periode_id, kode_wilayah, kode_mitra_raw, program_id, jenis_raw, jenis_kanonik, tanggal, nama_donatur, nominal, lk, catatan, sumber_data, status, daerah)
		VALUES ('MANUAL_KEEP_01', 'HARFA', 'RAMADHAN_1448H', 'BNTN01', 'BNTN01', 'zakat_fitrah', 'Zakat Fitrah', 'Zakat Fitrah', '2026-12-10', 'Donatur Manual', 500000, '', 'Manual', 'KONFIRMASI_MANUAL', 'VERIFIED', 'Wilayah Banten');

		INSERT INTO rekap_penghimpunan (tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, daerah)
		VALUES ('2026-12-10', 'HARFA', 'KOTSERA01', 'Infak Sedekah', 'Manual CSV', 750000, 'MANUAL-01', 'Kota Serang');

		CREATE TABLE IF NOT EXISTS transaksi (
			trx_hash TEXT PRIMARY KEY,
			nominal BIGINT NOT NULL,
			jenis_raw TEXT,
			tanggal DATE,
			catatan TEXT
		);
	`)
	if err != nil {
		t.Fatalf("seed uat fixtures: %v", err)
	}

	// Mock LAZMitra webhook receiver (tracks forwarded payloads & mirrors insert into shared `transaksi` table)
	var fwdMu sync.Mutex
	var forwarded []map[string]any
	mockLazmitra := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		fwdMu.Lock()
		forwarded = append(forwarded, payload)
		fwdMu.Unlock()
		_, _ = pool.Exec(ctx, `INSERT INTO transaksi (trx_hash, nominal, jenis_raw, tanggal, catatan) VALUES ($1,$2,$3,$4,$5) ON CONFLICT (trx_hash) DO NOTHING`,
			payload["trx_hash"], int64(payload["nominal"].(float64)), payload["jenis"], payload["tanggal"], payload["catatan"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"inserted":1,"skipped":0}`))
	}))
	defer mockLazmitra.Close()

	// Mock LAZ Harfa API server (supports /ping and multi-page /transaksi + phase 2 finance correction)
	const validKey = "HARFA_TEST_SECRET_KEY_2026"
	phase := 1
	mockHarfa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != validKey {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":"hk_portal_key","message":"Kunci API tidak valid."}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ping":
			_, _ = w.Write([]byte(`{"success":true,"lembaga":"HARFA","data_mulai":"2026-12-01","jenis":["Zakat Fitrah","Wakaf"],"waktu_server":"2026-12-20T09:00:00+07:00"}`))
		case "/transaksi":
			page := r.URL.Query().Get("page")
			if phase == 1 {
				if page == "1" {
					_, _ = w.Write([]byte(`{
						"success":true,"lembaga":"HARFA","dari":"2026-12-01","sampai":"2026-12-20","page":1,"per_page":500,"total_data":5,"total_page":2,
						"data":[
							{"trx_id":"ON-100","id_kode":"BNTN01","lembaga":"HARFA","jenis":"Zakat Fitrah","pos":"Zakat Fitrah","program":"Program Fitrah","nominal":250000,"tanggal":"2026-12-10","sumber":"online","daerah":"Wilayah Banten","status":"VERIFIED"},
							{"trx_id":"OFF-200","id_kode":"BNTN01","lembaga":"HARFA","jenis":"Wakaf","pos":"Wakaf","program":"Wakaf Sumur","nominal":400000,"tanggal":"2026-12-11","sumber":"offline","daerah":"Wilayah Banten","status":"VERIFIED"},
							{"trx_id":"ON-300","id_kode":"KOTSERA01","lembaga":"HARFA","jenis":"Infak Sedekah","pos":"Infak","program":"Sedekah","nominal":120000,"tanggal":"2026-12-12","sumber":"online","daerah":"Kota Serang","status":"VERIFIED"}
						]
					}`))
				} else {
					_, _ = w.Write([]byte(`{
						"success":true,"lembaga":"HARFA","dari":"2026-12-01","sampai":"2026-12-20","page":2,"per_page":500,"total_data":5,"total_page":2,
						"data":[
							{"trx_id":"ON-400","id_kode":"TG101","lembaga":"HARFA","jenis":"Infak Palestina","pos":"Palestina","program":"Bantu Gaza","nominal":350000,"tanggal":"2026-12-13","sumber":"online","daerah":null,"status":"VERIFIED"},
							{"trx_id":"ON-500","id_kode":"TG999","lembaga":"HARFA","jenis":"Fidyah","pos":"Fidyah","program":"Fidyah","nominal":75000,"tanggal":"2026-12-14","sumber":"online","daerah":null,"status":"VERIFIED"}
						]
					}`))
				}
			} else {
				// Phase 2: ON-100 nominal revised 250000->300000, OFF-200 cancelled by Harfa finance!
				_, _ = w.Write([]byte(`{
					"success":true,"lembaga":"HARFA","dari":"2026-12-01","sampai":"2026-12-20","page":1,"per_page":500,"total_data":2,"total_page":1,
					"data":[
						{"trx_id":"ON-100","id_kode":"BNTN01","lembaga":"HARFA","jenis":"Zakat Fitrah","pos":"Zakat Fitrah","program":"Program Fitrah Revisi","nominal":300000,"tanggal":"2026-12-10","sumber":"online","daerah":"Wilayah Banten","status":"VERIFIED"},
						{"trx_id":"ON-400","id_kode":"TG101","lembaga":"HARFA","jenis":"Infak Palestina","pos":"Palestina","program":"Bantu Gaza","nominal":350000,"tanggal":"2026-12-13","sumber":"online","daerah":null,"status":"VERIFIED"}
					]
				}`))
			}
		}
	}))
	defer mockHarfa.Close()

	loc := time.FixedZone("WIB", 7*3600)
	svc := service.New(pool, security.NewSessionStore(pool), security.NewRateLimiterWithPool(pool), service.NewLocalStorage(t.TempDir()), loc)
	svc.ConfigureLazmitraSync(true, mockLazmitra.URL, "")
	svc.ConfigureHarfaSync(true, mockHarfa.URL, validKey, 60)

	// S1: Resolve config from env
	cfg := svc.ResolveHarfaConfig(ctx)
	if !cfg.HasKey || cfg.KeySource != "env" || cfg.APIKeyMasked == validKey {
		t.Fatalf("unexpected resolved config: %+v", cfg)
	}

	// S2: Phase 1 sync (multi-page, special + regular + Tangerang lookup + Wakaf mapping + LAZMitra forward)
	s1 := svc.SyncHarfaTransactions(ctx, "2026-12-01", "2026-12-20")
	if !s1.Success {
		t.Fatalf("phase 1 sync failed: %+v", s1)
	}
	if s1.Fetched != 5 || s1.SpecialInserted != 2 || s1.RegularSynced != 3 || s1.LazmitraForwarded != 2 || s1.Skipped != 0 {
		t.Fatalf("unexpected phase 1 counts: %+v", s1)
	}

	// Verify Wakaf mapped to Wakaf Tunai in transaksi_khusus
	var wakafJenis string
	if err := pool.QueryRow(ctx, `SELECT jenis_kanonik FROM transaksi_khusus WHERE trx_hash = 'HARFA-OFF-200'`).Scan(&wakafJenis); err != nil || wakafJenis != "Wakaf Tunai" {
		t.Fatalf("expected Wakaf Tunai, got %q (err=%v)", wakafJenis, err)
	}

	// Verify Tangerang daerah resolution from data_member + fallback
	var tg101Daerah, tg999Daerah string
	_ = pool.QueryRow(ctx, `SELECT daerah FROM rekap_penghimpunan WHERE batch_id = 'HARFA-SYNC' AND id_duta_lembaga = 'TG101'`).Scan(&tg101Daerah)
	_ = pool.QueryRow(ctx, `SELECT daerah FROM rekap_penghimpunan WHERE batch_id = 'HARFA-SYNC' AND id_duta_lembaga = 'TG999'`).Scan(&tg999Daerah)
	if tg101Daerah != "Kota Tangerang" || tg999Daerah != "BELUM_DIPETAKAN" {
		t.Fatalf("unexpected Tangerang daerah resolution: TG101=%q TG999=%q", tg101Daerah, tg999Daerah)
	}

	// S3: Idempotent re-run of phase 1 -> 0 inserts, 0 updates, 0 deletes, no duplicate forward
	s1Repeat := svc.SyncHarfaTransactions(ctx, "2026-12-01", "2026-12-20")
	if !s1Repeat.Success || s1Repeat.SpecialInserted != 0 || s1Repeat.SpecialUpdated != 0 || s1Repeat.SpecialDeleted != 0 || s1Repeat.LazmitraForwarded != 0 {
		t.Fatalf("expected idempotent repeat, got %+v", s1Repeat)
	}

	// S4: Phase 2 reconcile (nominal update + cancellation + manual rows untouched)
	phase = 2
	s2 := svc.SyncHarfaTransactions(ctx, "2026-12-01", "2026-12-20")
	if !s2.Success || s2.SpecialUpdated != 1 || s2.SpecialDeleted != 1 || s2.RegularSynced != 1 {
		t.Fatalf("unexpected phase 2 reconcile counts: %+v", s2)
	}

	var updatedNom, sharedNom int64
	_ = pool.QueryRow(ctx, `SELECT nominal FROM transaksi_khusus WHERE trx_hash = 'HARFA-ON-100'`).Scan(&updatedNom)
	_ = pool.QueryRow(ctx, `SELECT nominal FROM transaksi WHERE trx_hash = 'HARFA-ON-100'`).Scan(&sharedNom)
	if updatedNom != 300000 || sharedNom != 300000 {
		t.Fatalf("expected updated nominal 300000 in both tables, got khusus=%d shared=%d", updatedNom, sharedNom)
	}

	var cancelledKhusus, cancelledShared int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM transaksi_khusus WHERE trx_hash = 'HARFA-OFF-200'`).Scan(&cancelledKhusus)
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM transaksi WHERE trx_hash = 'HARFA-OFF-200'`).Scan(&cancelledShared)
	if cancelledKhusus != 0 || cancelledShared != 0 {
		t.Fatalf("expected cancelled HARFA-OFF-200 deleted in both tables, got khusus=%d shared=%d", cancelledKhusus, cancelledShared)
	}

	// Verify manual rows completely untouched!
	var manualKhusus, manualRekap int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM transaksi_khusus WHERE trx_hash = 'MANUAL_KEEP_01'`).Scan(&manualKhusus)
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM rekap_penghimpunan WHERE batch_id = 'MANUAL-01'`).Scan(&manualRekap)
	if manualKhusus != 1 || manualRekap != 1 {
		t.Fatalf("manual rows were disturbed! manualKhusus=%d manualRekap=%d", manualKhusus, manualRekap)
	}
}
