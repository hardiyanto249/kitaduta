//go:build uat

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"kitadutazakat/internal/db"
	"kitadutazakat/internal/security"
	"kitadutazakat/internal/service"
)

func rpcCall(t *testing.T, client *http.Client, baseURL, method string, args ...any) (int, map[string]any) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"args": args})
	if err != nil {
		t.Fatalf("marshal rpc %s: %v", method, err)
	}
	resp, err := client.Post(baseURL+"/rpc/"+method, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post rpc %s: %v", method, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode rpc %s (status %d): %v | raw=%s", method, resp.StatusCode, err, string(raw))
	}
	if resMap, ok := out["result"].(map[string]any); ok {
		return resp.StatusCode, resMap
	}
	return resp.StatusCode, out
}

func newCookieClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return &http.Client{Jar: jar, Timeout: 15 * time.Second}
}

func TestUAT_IdentitasOrganisasiPerDaerah(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(dsn) == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/kitadutazakat?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := db.ConnectAndMigrate(ctx, dsn)
	if err != nil {
		t.Fatalf("Gagal konek/migrasi PostgreSQL lokal: %v", err)
	}
	defer pool.Close()

	tz, _ := time.LoadLocation("Asia/Jakarta")
	sessions := security.NewSessionStore(pool)
	rateLimiter := security.NewRateLimiterWithPool(pool)
	storage := service.NewLocalStorage("../../uploads")
	svc := service.New(pool, sessions, rateLimiter, storage, tz)
	h := New(svc, "../../web", "../../uploads")
	ts := httptest.NewServer(h.Routes())
	defer ts.Close()

	// Backup existing daerah_settings for Kota Tangerang & Cilegon
	type dsBackup struct {
		daerah            string
		rewardMin         int64
		rewardPersen      float64
		rewardJenisJSON   string
		outboundUrl       string
		outboundKey       string
		outboundAutoPush  bool
		waTplCapaian      string
		waTplAkun         string
		namaOrganisasi    string
		namaKetua         string
		idOrganisasiTetap string
		urlPortal         string
	}
	backups := make([]dsBackup, 0, 2)
	for _, d := range []string{"Kota Tangerang", "Cilegon"} {
		var b dsBackup
		b.daerah = d
		err := pool.QueryRow(ctx, `
			SELECT reward_min_nominal, reward_persen, reward_jenis_json,
			       outbound_api_url, outbound_api_key, outbound_auto_push,
			       wa_tpl_capaian, wa_tpl_akun,
			       COALESCE(nama_organisasi, ''), COALESCE(nama_ketua, ''),
			       COALESCE(id_organisasi_tetap, ''), COALESCE(url_portal, '')
			FROM daerah_settings WHERE daerah = $1
		`, d).Scan(
			&b.rewardMin, &b.rewardPersen, &b.rewardJenisJSON,
			&b.outboundUrl, &b.outboundKey, &b.outboundAutoPush,
			&b.waTplCapaian, &b.waTplAkun,
			&b.namaOrganisasi, &b.namaKetua, &b.idOrganisasiTetap, &b.urlPortal,
		)
		if err != nil {
			t.Fatalf("backup daerah_settings %s: %v", d, err)
		}
		backups = append(backups, b)
	}

	// Backup existing data_member.id_organisasi for Kota Tangerang & Cilegon
	type memBackup struct {
		id    int64
		idOrg string
	}
	memBackups := make([]memBackup, 0)
	mRows, err := pool.Query(ctx, `SELECT id, id_organisasi FROM data_member WHERE LOWER(TRIM(daerah)) IN ('kota tangerang', 'cilegon')`)
	if err == nil {
		for mRows.Next() {
			var mb memBackup
			if err := mRows.Scan(&mb.id, &mb.idOrg); err == nil {
				memBackups = append(memBackups, mb)
			}
		}
		mRows.Close()
	}

	// Create temporary UAT accounts
	const (
		pinUAT      = "123456"
		waSuper     = "089999900001"
		waAdminTng  = "089999900002"
		waAdminClg  = "089999900003"
		waMemberTng = "089999900004"
		waMemberClg = "089999900005"
	)
	pinHash := security.HashPin(pinUAT)

	// Cleanup everything on exit
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM user_sessions WHERE no_wa_norm IN ($1,$2,$3,$4,$5)`,
			security.NormalizeWa(waSuper), security.NormalizeWa(waAdminTng), security.NormalizeWa(waAdminClg),
			security.NormalizeWa(waMemberTng), security.NormalizeWa(waMemberClg))
		_, _ = pool.Exec(ctx, `DELETE FROM data_admin WHERE no_wa_norm IN ($1,$2,$3)`,
			security.NormalizeWa(waSuper), security.NormalizeWa(waAdminTng), security.NormalizeWa(waAdminClg))
		_, _ = pool.Exec(ctx, `DELETE FROM data_member WHERE no_wa_norm IN ($1,$2)`,
			security.NormalizeWa(waMemberTng), security.NormalizeWa(waMemberClg))
		for _, b := range backups {
			_, _ = pool.Exec(ctx, `
				UPDATE daerah_settings SET
					reward_min_nominal=$2, reward_persen=$3, reward_jenis_json=$4,
					outbound_api_url=$5, outbound_api_key=$6, outbound_auto_push=$7,
					wa_tpl_capaian=$8, wa_tpl_akun=$9,
					nama_organisasi=$10, nama_ketua=$11, id_organisasi_tetap=$12, url_portal=$13,
					updated_at=NOW()
				WHERE daerah=$1
			`, b.daerah, b.rewardMin, b.rewardPersen, b.rewardJenisJSON,
				b.outboundUrl, b.outboundKey, b.outboundAutoPush,
				b.waTplCapaian, b.waTplAkun,
				b.namaOrganisasi, b.namaKetua, b.idOrganisasiTetap, b.urlPortal)
		}
		for _, mb := range memBackups {
			_, _ = pool.Exec(ctx, `UPDATE data_member SET id_organisasi=$1 WHERE id=$2`, mb.idOrg, mb.id)
		}
		fmt.Println("[CLEANUP] Semua data UAT sementara dihapus & data asli DB berhasil di-restore.")
	}()

	// Seed temporary UAT admins & members
	for _, a := range []struct{ wa, nama, role, daerah string }{
		{waSuper, "UAT Super Admin", "super_admin", ""},
		{waAdminTng, "UAT Admin Kota Tangerang", "admin_daerah", "Kota Tangerang"},
		{waAdminClg, "UAT Admin Cilegon", "admin_daerah", "Cilegon"},
	} {
		_, err := pool.Exec(ctx, `
			INSERT INTO data_admin (no_wa, no_wa_norm, pin_hash, nama_admin, admin_role, daerah)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (no_wa_norm) DO UPDATE SET pin_hash=EXCLUDED.pin_hash, admin_role=EXCLUDED.admin_role, daerah=EXCLUDED.daerah
		`, a.wa, security.NormalizeWa(a.wa), pinHash, a.nama, a.role, a.daerah)
		if err != nil {
			t.Fatalf("seed admin %s: %v", a.nama, err)
		}
	}
	for _, m := range []struct{ wa, nama, idDuta, daerah string }{
		{waMemberTng, "UAT Duta Tangerang", "UAT-TNG-001", "Kota Tangerang"},
		{waMemberClg, "UAT Duta Cilegon", "UAT-CLG-001", "Cilegon"},
	} {
		_, err := pool.Exec(ctx, `
			INSERT INTO data_member (id_organisasi, nama_lengkap, no_wa, no_wa_norm, pin_hash, lembaga_zakat, id_duta_lembaga, daerah, target_pribadi)
			VALUES ('ORG-AWAL', $1, $2, $3, $4, 'BAZNAS', $5, $6, 10000000)
			ON CONFLICT (no_wa_norm) DO UPDATE SET id_organisasi='ORG-AWAL', daerah=EXCLUDED.daerah
		`, m.nama, m.wa, security.NormalizeWa(m.wa), pinHash, m.idDuta, m.daerah)
		if err != nil {
			t.Fatalf("seed member %s: %v", m.nama, err)
		}
	}

	// =========================================================================
	// UAT 1: ROLE ADMIN DAERAH — SIMPAN IDENTITAS ORGANISASI KE DATABASE
	// =========================================================================
	clientTng := newCookieClient(t)
	st, res := rpcCall(t, clientTng, ts.URL, "loginUser", waAdminTng, pinUAT)
	if st != 200 || res["success"] != true {
		t.Fatalf("UAT 1.1 Login Admin Daerah Kota Tangerang gagal: status=%d res=%v", st, res)
	}
	fmt.Println("[PASS] UAT 1.1: Login Admin Daerah Kota Tangerang berhasil.")

	// Save Identitas Organisasi as Admin Daerah Kota Tangerang
	st, res = rpcCall(t, clientTng, ts.URL, "saveDaerahSettings", "__cookie__", map[string]any{
		"daerah":            "Kota Tangerang",
		"kabKota":           "Kota Tangerang",
		"activeScope":       "Kota Tangerang",
		"rewardMinNominal":  5000000,
		"rewardPersen":      5,
		"rewardJenisList":   []string{"Zakat Fitrah", "Infak Sedekah"},
		"outboundAutoPush":  true,
		"waProvider":        "starsender",
		"waAktif":           true,
		"namaOrganisasi":    "LAZ UAT KOTA TANGERANG",
		"namaKetua":         "H. Ketua Tangerang UAT",
		"idOrganisasiTetap": "ORG-TNG-UAT",
		"urlPortal":         "https://tng-uat.lazmitra.my.id",
	})
	if st != 200 || res["success"] != true {
		t.Fatalf("UAT 1.2 SaveDaerahSettings Admin Daerah Kota Tangerang gagal: status=%d res=%v", st, res)
	}

	// Verify directly in PostgreSQL daerah_settings
	var dbOrg, dbKetua, dbIdOrg, dbUrl string
	err = pool.QueryRow(ctx, `
		SELECT nama_organisasi, nama_ketua, id_organisasi_tetap, url_portal
		FROM daerah_settings WHERE daerah = 'Kota Tangerang'
	`).Scan(&dbOrg, &dbKetua, &dbIdOrg, &dbUrl)
	if err != nil {
		t.Fatalf("UAT 1.2 Query DB daerah_settings Kota Tangerang gagal: %v", err)
	}
	if dbOrg != "LAZ UAT KOTA TANGERANG" || dbKetua != "H. Ketua Tangerang UAT" || dbIdOrg != "ORG-TNG-UAT" || dbUrl != "https://tng-uat.lazmitra.my.id" {
		t.Fatalf("UAT 1.2 Data DB Kota Tangerang tidak sesuai: org=%q ketua=%q idOrg=%q url=%q", dbOrg, dbKetua, dbIdOrg, dbUrl)
	}

	// Verify existing member in Kota Tangerang updated, Cilegon untouched
	var tngMemOrg, clgMemOrg string
	_ = pool.QueryRow(ctx, `SELECT id_organisasi FROM data_member WHERE no_wa_norm=$1`, security.NormalizeWa(waMemberTng)).Scan(&tngMemOrg)
	_ = pool.QueryRow(ctx, `SELECT id_organisasi FROM data_member WHERE no_wa_norm=$1`, security.NormalizeWa(waMemberClg)).Scan(&clgMemOrg)
	if tngMemOrg != "ORG-TNG-UAT" {
		t.Fatalf("UAT 1.2 Member Kota Tangerang harus ikut terupdate menjadi ORG-TNG-UAT, dapat: %q", tngMemOrg)
	}
	if clgMemOrg != "ORG-AWAL" {
		t.Fatalf("UAT 1.2 Member Cilegon tidak boleh terpengaruh, dapat: %q", clgMemOrg)
	}
	fmt.Printf("[PASS] UAT 1.2: Admin Daerah Kota Tangerang berhasil simpan ke DB (updatedMembersCount=%v), member Tangerang ikut terupdate -> %s, Cilegon tetap -> %s.\n",
		res["updatedMembersCount"], tngMemOrg, clgMemOrg)

	// Admin Daerah Cilegon saves its own org identity
	clientClg := newCookieClient(t)
	st, res = rpcCall(t, clientClg, ts.URL, "loginUser", waAdminClg, pinUAT)
	if st != 200 || res["success"] != true {
		t.Fatalf("UAT 1.3 Login Admin Daerah Cilegon gagal: %v", res)
	}
	st, res = rpcCall(t, clientClg, ts.URL, "saveDaerahSettings", "__cookie__", map[string]any{
		"daerah":            "Cilegon",
		"kabKota":           "Cilegon",
		"activeScope":       "Cilegon",
		"rewardMinNominal":  6000000,
		"rewardPersen":      7.5,
		"rewardJenisList":   []string{"Zakat Fitrah"},
		"outboundAutoPush":  true,
		"waProvider":        "starsender",
		"waAktif":           true,
		"namaOrganisasi":    "LAZ UAT CILEGON",
		"namaKetua":         "Ust. Ketua Cilegon UAT",
		"idOrganisasiTetap": "ORG-CLG-UAT",
		"urlPortal":         "https://clg-uat.lazmitra.my.id",
	})
	if st != 200 || res["success"] != true {
		t.Fatalf("UAT 1.3 SaveDaerahSettings Admin Daerah Cilegon gagal: %v", res)
	}
	_ = pool.QueryRow(ctx, `SELECT id_organisasi FROM data_member WHERE no_wa_norm=$1`, security.NormalizeWa(waMemberClg)).Scan(&clgMemOrg)
	if clgMemOrg != "ORG-CLG-UAT" {
		t.Fatalf("UAT 1.3 Member Cilegon harus ikut terupdate menjadi ORG-CLG-UAT, dapat: %q", clgMemOrg)
	}
	fmt.Println("[PASS] UAT 1.3: Admin Daerah Cilegon berhasil simpan Identitas Organisasi ke DB & sinkronisasi member Cilegon.")

	// Security check: Admin Daerah Cilegon tries to overwrite Kota Tangerang -> MUST FAIL
	st, res = rpcCall(t, clientClg, ts.URL, "saveDaerahSettings", "__cookie__", map[string]any{
		"daerah":            "Kota Tangerang",
		"rewardMinNominal":  5000000,
		"rewardPersen":      5,
		"rewardJenisList":   []string{"Zakat Fitrah"},
		"namaOrganisasi":    "HACKED",
		"namaKetua":         "HACKED",
		"idOrganisasiTetap": "ORG-HACK",
		"urlPortal":         "https://hacked.example.com",
	})
	if st == 200 && res["success"] == true {
		t.Fatalf("UAT 1.4 Security gagal: Admin Cilegon seharusnya ditolak saat mengubah Kota Tangerang!")
	}
	fmt.Printf("[PASS] UAT 1.4: Isolasi akses terjaga — Admin Cilegon ditolak mengubah Kota Tangerang (status=%d, err=%v).\n", st, res["error"])

	// Verify Member E-Piagam reads Kota Tangerang org identity
	clientMemTng := newCookieClient(t)
	st, res = rpcCall(t, clientMemTng, ts.URL, "loginUser", waMemberTng, pinUAT)
	if st != 200 || res["success"] != true {
		t.Fatalf("UAT 1.5 Login Member Kota Tangerang gagal: %v", res)
	}
	st, memData := rpcCall(t, clientMemTng, ts.URL, "getMemberSessionData", "__cookie__")
	orgInfo, _ := memData["orgInfo"].(map[string]any)
	if orgInfo["namaOrganisasi"] != "LAZ UAT KOTA TANGERANG" || orgInfo["namaKetua"] != "H. Ketua Tangerang UAT" {
		t.Fatalf("UAT 1.5 E-Piagam Member Tangerang tidak sesuai: %+v", orgInfo)
	}
	fmt.Println("[PASS] UAT 1.5: Dashboard / E-Piagam Member Kota Tangerang menampilkan Identitas Organisasi daerahnya.")

	// =========================================================================
	// UAT 2: ROLE SUPER ADMIN — LIHAT, EDIT, SIMPAN & CEK DAMPAK KE DAERAH
	// =========================================================================
	clientSuper := newCookieClient(t)
	st, res = rpcCall(t, clientSuper, ts.URL, "loginUser", waSuper, pinUAT)
	if st != 200 || res["success"] != true {
		t.Fatalf("UAT 2.1 Login Super Admin gagal: %v", res)
	}
	st, dashSuper := rpcCall(t, clientSuper, ts.URL, "getAdminDashboardData", "__cookie__", "ALL")
	if st != 200 {
		t.Fatalf("UAT 2.1 getAdminDashboardData Super Admin gagal: status=%d", st)
	}
	daerahCfgs, _ := dashSuper["daerahConfigs"].(map[string]any)
	tngCfg, _ := daerahCfgs["Kota Tangerang"].(map[string]any)
	clgCfg, _ := daerahCfgs["Cilegon"].(map[string]any)
	if tngCfg["namaOrganisasi"] != "LAZ UAT KOTA TANGERANG" || tngCfg["idOrganisasiTetap"] != "ORG-TNG-UAT" {
		t.Fatalf("UAT 2.1 Super Admin tidak melihat Identitas Organisasi Kota Tangerang: %+v", tngCfg)
	}
	if clgCfg["namaOrganisasi"] != "LAZ UAT CILEGON" || clgCfg["idOrganisasiTetap"] != "ORG-CLG-UAT" {
		t.Fatalf("UAT 2.1 Super Admin tidak melihat Identitas Organisasi Cilegon: %+v", clgCfg)
	}
	fmt.Printf("[PASS] UAT 2.1: Super Admin dapat melihat Identitas Organisasi tiap daerah (%d entri daerahConfigs; Tangerang=%q, Cilegon=%q).\n",
		len(daerahCfgs), tngCfg["namaOrganisasi"], clgCfg["namaOrganisasi"])

	// Super Admin edits Kota Tangerang Identitas Organisasi & saves
	st, res = rpcCall(t, clientSuper, ts.URL, "saveDaerahSettings", "__cookie__", map[string]any{
		"daerah":            "Kota Tangerang",
		"kabKota":           "Kota Tangerang",
		"activeScope":       "ALL",
		"rewardMinNominal":  5000000,
		"rewardPersen":      5,
		"rewardJenisList":   []string{"Zakat Fitrah", "Infak Sedekah"},
		"outboundAutoPush":  true,
		"waProvider":        "starsender",
		"waAktif":           true,
		"namaOrganisasi":    "LAZ TANGERANG (EDITED BY SUPERADMIN)",
		"namaKetua":         "H. Pimpinan Baru SuperAdmin",
		"idOrganisasiTetap": "ORG-TNG-SA",
		"urlPortal":         "https://tng-sa.lazmitra.my.id",
	})
	if st != 200 || res["success"] != true {
		t.Fatalf("UAT 2.2 Super Admin gagal edit & simpan Kota Tangerang: status=%d res=%v", st, res)
	}
	fmt.Printf("[PASS] UAT 2.2: Super Admin berhasil mengedit & menyimpan Identitas Organisasi Kota Tangerang (updatedMembersCount=%v).\n",
		res["updatedMembersCount"])

	// Verify changes propagate immediately to:
	// (a) PostgreSQL daerah_settings & data_member
	_ = pool.QueryRow(ctx, `SELECT nama_organisasi, nama_ketua, id_organisasi_tetap, url_portal FROM daerah_settings WHERE daerah='Kota Tangerang'`).
		Scan(&dbOrg, &dbKetua, &dbIdOrg, &dbUrl)
	_ = pool.QueryRow(ctx, `SELECT id_organisasi FROM data_member WHERE no_wa_norm=$1`, security.NormalizeWa(waMemberTng)).Scan(&tngMemOrg)
	if dbOrg != "LAZ TANGERANG (EDITED BY SUPERADMIN)" || dbIdOrg != "ORG-TNG-SA" || tngMemOrg != "ORG-TNG-SA" {
		t.Fatalf("UAT 2.3a DB tidak terupdate oleh Super Admin: dbOrg=%q dbIdOrg=%q memOrg=%q", dbOrg, dbIdOrg, tngMemOrg)
	}

	// (b) Admin Daerah Kota Tangerang dashboard immediately sees Super Admin's edits
	st, dashTng := rpcCall(t, clientTng, ts.URL, "getAdminDashboardData", "__cookie__", "Kota Tangerang")
	if st != 200 {
		t.Fatalf("UAT 2.3b getAdminDashboardData Admin Daerah Tangerang gagal: %d", st)
	}
	tngDaerahCfgs, _ := dashTng["daerahConfigs"].(map[string]any)
	tngAfter, _ := tngDaerahCfgs["Kota Tangerang"].(map[string]any)
	if tngAfter["namaOrganisasi"] != "LAZ TANGERANG (EDITED BY SUPERADMIN)" ||
		tngAfter["namaKetua"] != "H. Pimpinan Baru SuperAdmin" ||
		tngAfter["idOrganisasiTetap"] != "ORG-TNG-SA" ||
		tngAfter["urlPortal"] != "https://tng-sa.lazmitra.my.id" {
		t.Fatalf("UAT 2.3b Admin Daerah Tangerang tidak melihat perubahan dari Super Admin: %+v", tngAfter)
	}

	// (c) Member Kota Tangerang E-Piagam immediately reflects Super Admin's edits
	st, memDataAfter := rpcCall(t, clientMemTng, ts.URL, "getMemberSessionData", "__cookie__")
	orgInfoAfter, _ := memDataAfter["orgInfo"].(map[string]any)
	if orgInfoAfter["namaOrganisasi"] != "LAZ TANGERANG (EDITED BY SUPERADMIN)" || orgInfoAfter["namaKetua"] != "H. Pimpinan Baru SuperAdmin" {
		t.Fatalf("UAT 2.3c E-Piagam Member Tangerang tidak ikut berubah: %+v", orgInfoAfter)
	}
	fmt.Println("[PASS] UAT 2.3: Perubahan Super Admin langsung masuk DB, langsung terbaca di dashboard Admin Daerah, member data_member terupdate, dan E-Piagam Member langsung berubah.")

	// (d) Verify UI HTML serves all new form inputs & buttons
	respHTML, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("UAT 2.4 GET / gagal: %v", err)
	}
	defer respHTML.Body.Close()
	htmlBytes, _ := io.ReadAll(respHTML.Body)
	htmlStr := string(htmlBytes)
	for _, token := range []string{
		"daerah-namaOrganisasi",
		"daerah-namaKetua",
		"daerah-idOrganisasiTetap",
		"daerah-urlPortal",
		"btn-save-daerah-org-identity",
		"btn-save-org-settings",
		"getOrgIdentityForDaerah",
	} {
		if !strings.Contains(htmlStr, token) {
			t.Fatalf("UAT 2.4 HTML tidak memuat elemen wajib: %s", token)
		}
	}
	fmt.Println("[PASS] UAT 2.4: UI HTML (GET /) memuat seluruh input & tombol Identitas Organisasi Daerah dan Global.")
}
