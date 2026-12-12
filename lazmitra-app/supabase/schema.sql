-- ============================================================================
-- SKEMA DATABASE PRODUKSI SUPABASE (POSTGRESQL)
-- Sistem Penghimpunan & Agregasi ZISWAF Wilayah - lazmitra.my.id
-- Jalankan file ini di Supabase Dashboard -> SQL Editor -> New Query
-- ============================================================================

-- 0. Tabel Konfigurasi Global Aplikasi
CREATE TABLE IF NOT EXISTS app_config (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 1. Tabel Lembaga Mitra (LAZ, LK, LM — mendukung CRUD dinamis)
CREATE TABLE IF NOT EXISTS laz (
  laz_id TEXT PRIMARY KEY, -- HARFA, IZI, RUMAHZAKAT, YAKESMA, ADARA, SPM, MDR, dll
  kode TEXT NOT NULL DEFAULT '', -- LAZ-01, LAZ-02, LAZ-03, LAZ-04, LK-01, LK-02, LM-01
  nama TEXT NOT NULL,
  singkatan TEXT NOT NULL,
  platform_nama TEXT NOT NULL DEFAULT '',
  warna_hex TEXT NOT NULL DEFAULT '#059669',
  badge_bg TEXT NOT NULL DEFAULT 'bg-slate-50 border-slate-200',
  badge_text TEXT NOT NULL DEFAULT 'text-slate-800',
  url_dashboard TEXT NOT NULL DEFAULT '',
  contoh_kode TEXT NOT NULL DEFAULT '',
  catatan_teknis TEXT NOT NULL DEFAULT '',
  aktif BOOLEAN NOT NULL DEFAULT TRUE,
  hitung_target_user BOOLEAN NOT NULL DEFAULT TRUE,
  hitung_hak_salur BOOLEAN NOT NULL DEFAULT TRUE,
  urutan INT NOT NULL DEFAULT 99,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Pastikan kolom baru tersedia jika tabel laz sudah ada sebelumnya
ALTER TABLE laz ADD COLUMN IF NOT EXISTS kode TEXT NOT NULL DEFAULT '';
ALTER TABLE laz ADD COLUMN IF NOT EXISTS badge_bg TEXT NOT NULL DEFAULT 'bg-slate-50 border-slate-200';
ALTER TABLE laz ADD COLUMN IF NOT EXISTS badge_text TEXT NOT NULL DEFAULT 'text-slate-800';
ALTER TABLE laz ADD COLUMN IF NOT EXISTS contoh_kode TEXT NOT NULL DEFAULT '';
ALTER TABLE laz ADD COLUMN IF NOT EXISTS catatan_teknis TEXT NOT NULL DEFAULT '';
ALTER TABLE laz ADD COLUMN IF NOT EXISTS hitung_target_user BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE laz ADD COLUMN IF NOT EXISTS hitung_hak_salur BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE laz ADD COLUMN IF NOT EXISTS urutan INT NOT NULL DEFAULT 99;

-- 2. Tabel Periode (Mendukung Ramadhan 1448 H & Keberlanjutan Sepanjang Tahun)
CREATE TABLE IF NOT EXISTS periode (
  periode_id TEXT PRIMARY KEY, -- RAMADHAN_1448H, QURBAN_1448H, REGULER_2027
  nama TEXT NOT NULL,
  deskripsi TEXT,
  tgl_mulai DATE,
  tgl_selesai DATE,
  aktif BOOLEAN NOT NULL DEFAULT TRUE,
  urutan INT NOT NULL DEFAULT 1
);

-- 3. Tabel Kelas Wilayah
CREATE TABLE IF NOT EXISTS kelas (
  kelas TEXT PRIMARY KEY,
  jumlah_siswa INT NOT NULL DEFAULT 0,
  target_per_siswa BIGINT NOT NULL DEFAULT 10000000
);

-- 4. Tabel Master Mapping Anggota Wilayah (1 Relawan = Maksimal 1 LAZ)
CREATE TABLE IF NOT EXISTS anggota_wilayah (
  kode_wilayah TEXT PRIMARY KEY, -- cth: B0K1250101
  kelas TEXT REFERENCES kelas(kelas) ON UPDATE CASCADE,
  inisial TEXT,
  nama TEXT NOT NULL,
  display_name TEXT,
  slug TEXT UNIQUE NOT NULL, -- cth: muthmainah -> lazmitra.my.id/p/muthmainah
  pin TEXT NOT NULL DEFAULT '1448',
  laz_id TEXT REFERENCES laz(laz_id) ON UPDATE CASCADE ON DELETE SET NULL, -- Maksimal 1 Lembaga Mitra (NULL jika belum memilih)
  kode_mitra TEXT, -- BNTN48 / Banten_012 / 9032436000001 / BTWL10045
  auth_user TEXT,
  auth_pass TEXT,
  affiliate_links JSONB NOT NULL DEFAULT '{}'::jsonb,
  kode_unik INT DEFAULT 0, -- 3 digit unik transfer manual
  no_wa TEXT,
  group_name TEXT NOT NULL DEFAULT '',
  daerah TEXT NOT NULL DEFAULT 'Wilayah Banten',
  is_ketua BOOLEAN NOT NULL DEFAULT FALSE,
  aktif BOOLEAN NOT NULL DEFAULT TRUE,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS display_name TEXT;
ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS auth_user TEXT;
ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS auth_pass TEXT;
ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS affiliate_links JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS group_name TEXT NOT NULL DEFAULT '';
ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS daerah TEXT NOT NULL DEFAULT 'Wilayah Banten';
ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS is_ketua BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_anggota_slug ON anggota_wilayah(slug);
CREATE INDEX IF NOT EXISTS idx_anggota_laz_kode ON anggota_wilayah(laz_id, kode_mitra);

-- 5. Tabel Program ZISWAF (7 Modul Utama + Program Sepanjang Tahun)
CREATE TABLE IF NOT EXISTS program (
  program_id TEXT PRIMARY KEY, -- fitrah, maal, profesi, fidyah, infak_terikat, sedekah, dunia_islam, qurban, beasiswa
  periode_id TEXT REFERENCES periode(periode_id),
  nama TEXT NOT NULL,
  deskripsi TEXT NOT NULL,
  ikon TEXT NOT NULL DEFAULT 'heart',
  template_wa TEXT NOT NULL,
  template_ig TEXT NOT NULL,
  pct_mitra NUMERIC(4,2) NOT NULL DEFAULT 0.25,
  pct_wilayah NUMERIC(4,2) NOT NULL DEFAULT 0.75,
  hanya_ramadhan BOOLEAN NOT NULL DEFAULT FALSE,
  aktif BOOLEAN NOT NULL DEFAULT TRUE,
  urutan INT NOT NULL DEFAULT 1
);

-- 6. Tabel Template URL Affiliate per Program x per LAZ
CREATE TABLE IF NOT EXISTS link_program_laz (
  id TEXT PRIMARY KEY, -- {program_id}_{laz_id}
  program_id TEXT NOT NULL REFERENCES program(program_id) ON DELETE CASCADE,
  laz_id TEXT NOT NULL REFERENCES laz(laz_id) ON DELETE CASCADE,
  url_template TEXT NOT NULL, -- gunakan placeholder {kode_mitra}
  catatan TEXT,
  UNIQUE(program_id, laz_id)
);

-- 7. Tabel Log Klik Smart Redirector (Analytics Penyebaran WA/IG)
CREATE TABLE IF NOT EXISTS click_log (
  id TEXT PRIMARY KEY,
  kode_wilayah TEXT REFERENCES anggota_wilayah(kode_wilayah) ON DELETE SET NULL,
  laz_id TEXT REFERENCES laz(laz_id) ON UPDATE CASCADE ON DELETE SET NULL,
  program_id TEXT REFERENCES program(program_id) ON DELETE SET NULL,
  channel TEXT DEFAULT 'web', -- wa, ig, bio, direct
  user_agent TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_click_relawan ON click_log(kode_wilayah, created_at DESC);

-- 8. Tabel Transaksi Agregasi dari 4 LAZ + Konfirmasi Manual
CREATE TABLE IF NOT EXISTS transaksi (
  trx_hash TEXT PRIMARY KEY, -- Sidik jari unik untuk anti-duplikat saat upload ulang CSV/Excel
  laz_id TEXT NOT NULL REFERENCES laz(laz_id),
  periode_id TEXT NOT NULL REFERENCES periode(periode_id),
  kode_wilayah TEXT REFERENCES anggota_wilayah(kode_wilayah), -- NULL = masuk antrean No Name
  kode_mitra_raw TEXT, -- Kode mentah dari file LAZ
  program_id TEXT NOT NULL REFERENCES program(program_id),
  jenis_raw TEXT, -- Label jenis dana asli dari file LAZ
  tanggal DATE NOT NULL,
  nama_donatur TEXT NOT NULL,
  nominal BIGINT NOT NULL CHECK (nominal > 0),
  lk TEXT NOT NULL DEFAULT '', -- Lembaga Kemanusiaan tujuan non-LAZ (SPM, ADARA, MANDIRI)
  daerah TEXT NOT NULL DEFAULT 'Wilayah Banten',
  catatan TEXT,
  sumber_data TEXT NOT NULL DEFAULT 'CSV_LAZ', -- CSV_LAZ, WEBHOOK, KONFIRMASI_MANUAL
  status TEXT NOT NULL DEFAULT 'VERIFIED', -- VERIFIED, PERLU_CEK
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE transaksi ADD COLUMN IF NOT EXISTS lk TEXT NOT NULL DEFAULT '';
ALTER TABLE transaksi ADD COLUMN IF NOT EXISTS daerah TEXT NOT NULL DEFAULT 'Wilayah Banten';

-- Sinkronisasi ke Portal Duta Zakat (KitaDuta): hanya untuk transaksi VERIFIED
ALTER TABLE transaksi ADD COLUMN IF NOT EXISTS kitaduta_sync_status TEXT;
ALTER TABLE transaksi ADD COLUMN IF NOT EXISTS kitaduta_sync_target TEXT;
ALTER TABLE transaksi ADD COLUMN IF NOT EXISTS kitaduta_sync_ref TEXT;
ALTER TABLE transaksi ADD COLUMN IF NOT EXISTS kitaduta_sync_error TEXT;
ALTER TABLE transaksi ADD COLUMN IF NOT EXISTS kitaduta_synced_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_trx_relawan ON transaksi(kode_wilayah, periode_id);
CREATE INDEX IF NOT EXISTS idx_trx_laz ON transaksi(laz_id, status);

-- 9. View Rekap Perorangan Wilayah (Realtime Aggregation — menghormati flag hitung_target_user & hitung_hak_salur)
DROP VIEW IF EXISTS v_rekap_perorangan;
CREATE VIEW v_rekap_perorangan AS
SELECT
  a.kode_wilayah,
  a.kelas,
  a.inisial,
  a.nama,
  a.slug,
  a.laz_id,
  a.kode_mitra,
  COALESCE(SUM(CASE WHEN t.status = 'VERIFIED' AND COALESCE(l.hitung_target_user, TRUE) THEN t.nominal ELSE 0 END), 0) AS total_perolehan,
  COALESCE(SUM(CASE WHEN t.status = 'VERIFIED' AND COALESCE(l.hitung_hak_salur, TRUE) THEN t.nominal ELSE 0 END), 0) AS total_basis_hak_salur,
  COALESCE(SUM(CASE WHEN t.status = 'VERIFIED' AND COALESCE(l.hitung_hak_salur, TRUE) THEN ROUND(t.nominal * p.pct_mitra) ELSE 0 END), 0) AS hak_mitra,
  COALESCE(SUM(CASE WHEN t.status = 'VERIFIED' AND COALESCE(l.hitung_hak_salur, TRUE) THEN ROUND(t.nominal * p.pct_wilayah) ELSE 0 END), 0) AS hak_wilayah,
  COUNT(CASE WHEN t.status = 'VERIFIED' THEN 1 END) AS jumlah_transaksi
FROM anggota_wilayah a
LEFT JOIN transaksi t ON t.kode_wilayah = a.kode_wilayah
LEFT JOIN laz l ON l.laz_id = t.laz_id
LEFT JOIN program p ON p.program_id = t.program_id
GROUP BY a.kode_wilayah, a.kelas, a.inisial, a.nama, a.slug, a.laz_id, a.kode_mitra;

-- 10. Row Level Security (Opsional untuk Supabase — aman dijalankan berulang di PostgreSQL lokal)
ALTER TABLE anggota_wilayah ENABLE ROW LEVEL SECURITY;
ALTER TABLE program ENABLE ROW LEVEL SECURITY;
ALTER TABLE link_program_laz ENABLE ROW LEVEL SECURITY;
ALTER TABLE transaksi ENABLE ROW LEVEL SECURITY;
ALTER TABLE click_log ENABLE ROW LEVEL SECURITY;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'program' AND policyname = 'Public read active programs'
  ) THEN
    CREATE POLICY "Public read active programs" ON program FOR SELECT USING (true);
  END IF;
  IF NOT EXISTS (
    SELECT 1 FROM pg_policies WHERE schemaname = 'public' AND tablename = 'laz' AND policyname = 'Public read laz'
  ) THEN
    CREATE POLICY "Public read laz" ON laz FOR SELECT USING (true);
  END IF;
END $$;
