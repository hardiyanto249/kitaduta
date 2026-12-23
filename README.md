# Portal Duta Zakat — Backend GoLang + PostgreSQL

Implementasi lokal **Portal Duta Zakat & Admin** (v2.0) yang dimigrasi dari Google Apps Script + Google Sheets + Google Drive menjadi aplikasi web mandiri dengan **GoLang (`net/http` + `pgx/v5`)** dan **PostgreSQL**.

## Fitur Utama
- **Autentikasi & Keamanan**: Login terpadu Admin & Member dengan normalisasi No. WA (`08...` → `628...`), hashing PIN `SHA256$` salted (`PDZ_SALT_2026_V2_`), sesi server-side PostgreSQL (TTL 4 jam sliding), rate limiting (login 5x/15m, lupa PIN 2x/15m, registrasi 3x/30m, REST API POST 60x/m), anti-enumerasi akun, isolasi API Key (K-03), dan proteksi XSS.
- **Peningkatan UX Backlog (K-04 & K-05)**: Form registrasi dilengkapi kolom *Konfirmasi PIN*, dan hasil *Reset PIN* ditampilkan melalui modal UI internal dengan salin clipboard otomatis.
- **Dashboard Member**: Capaian pribadi 6 akad, estimasi reward, grafik kolektif lembaga, dual leaderboard (Lintas & Internal Lembaga), tren mingguan, filter riwayat, ganti PIN, dan E-Piagam PNG 2000×1414 px (template bawaan & blangko kustom).
- **Portal Admin (5 Tab)**: Ringkasan eksekutif & pembagian hasil 6 akad, ekspor Excel `.xlsx`, impor rekap + arsip otomatis + rollback batch transaksional, CRUD & impor massal member, verifikasi pendaftar, CRUD mitra lembaga + upload blangko piagam lokal, pengaturan sistem (4 provider WA Gateway, REST API Key terpisah, reward, split akad, template WA, CRUD admin).
- **REST API Eksternal**: `GET /api?action=getStats`, `GET /api?action=getMember`, `POST /api` (`addPenghimpunan`, `addPenghimpunanBatch`) — juga mendukung path `/exec` dan `/?action=...` untuk kompatibilitas penuh.

## Prasyarat
- **Go 1.22+** (teruji pada Go 1.25.1)
- **PostgreSQL 14+** (lokal atau via `docker compose up -d`)

## Cara Menjalankan di Lokal

1. **Siapkan konfigurasi `.env`**:
   ```powershell
   Copy-Item .env.example .env
   ```
   Sesuaikan `DATABASE_URL` dengan kredensial PostgreSQL lokal Anda (contoh: `postgres://postgres:postgres@localhost:5432/kitadutazakat?sslmode=disable`).

2. **Pastikan database `kitadutazakat` tersedia di PostgreSQL**:
   - Jika menggunakan PostgreSQL lokal: buat database `kitadutazakat`.
   - Atau jika menggunakan Docker: `docker compose up -d`.

3. **Jalankan server Go**:
   ```powershell
   go run ./cmd/server
   ```
   Migrasi skema (`001_init.sql`) dan seed awal akan dijalankan otomatis saat startup:
   - **Admin Default**: No. WA `081234567890` | PIN `999999`
   - **Lembaga Default**: `BAZNAS` (Target Kolektif Rp 500.000.000)

4. **Buka di Browser**:
   - Web Portal: `http://localhost:8080`
   - Health Check: `http://localhost:8080/health`
   - REST API: `http://localhost:8080/api`

## Deployment & Operasional VPS
Lihat panduan lengkap setup PostgreSQL, build binary, konfigurasi `systemd`/`nginx`, backup harian (`pg_dump` + `uploads/`), serta troubleshooting pada [PANDUAN_DEPLOY_VPS_GO.md](PANDUAN_DEPLOY_VPS_GO.md).
