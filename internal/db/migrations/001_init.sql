-- Portal Duta Zakat — PostgreSQL Schema (v2.0)
-- Migrated from 7 Google Sheets tabs + CacheService sessions

CREATE TABLE IF NOT EXISTS target_lembaga (
    id BIGSERIAL PRIMARY KEY,
    lembaga_zakat VARCHAR(80) NOT NULL,
    target_kolektif BIGINT NOT NULL DEFAULT 0,
    template_piagam_path TEXT NOT NULL DEFAULT '-',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE target_lembaga ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT '';
DROP INDEX IF EXISTS idx_target_lembaga_name_lower;
CREATE UNIQUE INDEX IF NOT EXISTS idx_target_lembaga_name_daerah_lower ON target_lembaga (LOWER(lembaga_zakat), LOWER(COALESCE(daerah, '')));
CREATE INDEX IF NOT EXISTS idx_target_lembaga_daerah ON target_lembaga (daerah);

CREATE TABLE IF NOT EXISTS data_admin (
    id BIGSERIAL PRIMARY KEY,
    no_wa VARCHAR(30) NOT NULL,
    no_wa_norm VARCHAR(20) NOT NULL UNIQUE,
    pin_hash TEXT NOT NULL,
    nama_admin VARCHAR(80) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE data_admin ADD COLUMN IF NOT EXISTS admin_role VARCHAR(30) NOT NULL DEFAULT 'super_admin';
ALTER TABLE data_admin ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS data_member (
    id BIGSERIAL PRIMARY KEY,
    id_organisasi VARCHAR(40) NOT NULL,
    nama_lengkap VARCHAR(80) NOT NULL,
    no_wa VARCHAR(30) NOT NULL,
    no_wa_norm VARCHAR(20) NOT NULL UNIQUE,
    pin_hash TEXT NOT NULL,
    lembaga_zakat VARCHAR(80) NOT NULL,
    id_duta_lembaga VARCHAR(40) NOT NULL,
    target_pribadi BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_data_member_lembaga_duta ON data_member (LOWER(lembaga_zakat), LOWER(id_duta_lembaga));
ALTER TABLE data_member ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_data_member_daerah ON data_member (daerah);

CREATE TABLE IF NOT EXISTS rekap_penghimpunan (
    id BIGSERIAL PRIMARY KEY,
    tanggal_update VARCHAR(30) NOT NULL,
    lembaga_zakat VARCHAR(80) NOT NULL,
    id_duta_lembaga VARCHAR(40) NOT NULL,
    jenis_penghimpunan VARCHAR(60) NOT NULL,
    nama_donatur VARCHAR(100) NOT NULL DEFAULT 'Akumulasi Lembaga',
    nominal_terkumpul BIGINT NOT NULL,
    batch_id VARCHAR(60) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_rekap_lembaga_lower ON rekap_penghimpunan (LOWER(lembaga_zakat));
CREATE INDEX IF NOT EXISTS idx_rekap_batch_id ON rekap_penghimpunan (batch_id);
CREATE INDEX IF NOT EXISTS idx_rekap_lembaga_duta ON rekap_penghimpunan (LOWER(lembaga_zakat), LOWER(id_duta_lembaga));
ALTER TABLE rekap_penghimpunan ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_rekap_daerah ON rekap_penghimpunan (daerah);
ALTER TABLE rekap_penghimpunan ADD COLUMN IF NOT EXISTS lk VARCHAR(40) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_rekap_lk ON rekap_penghimpunan (lk);

CREATE TABLE IF NOT EXISTS riwayat_arsip (
    id BIGSERIAL PRIMARY KEY,
    tanggal_arsip VARCHAR(30) NOT NULL,
    tanggal_laporan VARCHAR(30) NOT NULL,
    lembaga_zakat VARCHAR(80) NOT NULL,
    id_duta_lembaga VARCHAR(40) NOT NULL,
    jenis_penghimpunan VARCHAR(60) NOT NULL,
    nama_donatur VARCHAR(100) NOT NULL DEFAULT '',
    nominal_akumulasi BIGINT NOT NULL,
    batch_id VARCHAR(60) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_arsip_lembaga_batch ON riwayat_arsip (LOWER(lembaga_zakat), batch_id);
CREATE INDEX IF NOT EXISTS idx_arsip_lembaga_duta ON riwayat_arsip (LOWER(lembaga_zakat), LOWER(id_duta_lembaga));
ALTER TABLE riwayat_arsip ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT '';
ALTER TABLE riwayat_arsip ADD COLUMN IF NOT EXISTS lk VARCHAR(40) NOT NULL DEFAULT '';

-- Backfill kolom daerah pada rekap_penghimpunan & riwayat_arsip dari data_member (hanya untuk baris lama yang masih kosong)
UPDATE rekap_penghimpunan r
SET daerah = COALESCE(NULLIF(TRIM(m.daerah), ''), 'BELUM_DIPETAKAN')
FROM data_member m
WHERE TRIM(r.daerah) = ''
  AND LOWER(r.lembaga_zakat) = LOWER(m.lembaga_zakat)
  AND LOWER(r.id_duta_lembaga) = LOWER(m.id_duta_lembaga);

UPDATE rekap_penghimpunan
SET daerah = 'BELUM_DIPETAKAN'
WHERE TRIM(daerah) = '';

UPDATE riwayat_arsip a
SET daerah = COALESCE(NULLIF(TRIM(m.daerah), ''), 'BELUM_DIPETAKAN')
FROM data_member m
WHERE TRIM(a.daerah) = ''
  AND LOWER(a.lembaga_zakat) = LOWER(m.lembaga_zakat)
  AND LOWER(a.id_duta_lembaga) = LOWER(m.id_duta_lembaga);

CREATE TABLE IF NOT EXISTS pendaftaran_duta (
    id BIGSERIAL PRIMARY KEY,
    timestamp_str VARCHAR(30) NOT NULL,
    nama_lengkap VARCHAR(80) NOT NULL,
    no_wa VARCHAR(30) NOT NULL,
    no_wa_norm VARCHAR(20) NOT NULL,
    pin_pilihan TEXT NOT NULL,
    lembaga_pilihan VARCHAR(80) NOT NULL,
    domisili_keterangan VARCHAR(160) NOT NULL,
    link_dokumen TEXT NOT NULL DEFAULT '-',
    status VARCHAR(20) NOT NULL DEFAULT 'Pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pendaftaran_status ON pendaftaran_duta (status);
CREATE INDEX IF NOT EXISTS idx_pendaftaran_wa_status ON pendaftaran_duta (no_wa_norm, status);
ALTER TABLE pendaftaran_duta ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT '';

-- WhatsApp Gateway Per Daerah (8 Daerah Banten)
CREATE TABLE IF NOT EXISTS wa_gateway_daerah (
    daerah VARCHAR(60) PRIMARY KEY,
    provider VARCHAR(30) NOT NULL DEFAULT 'starsender',
    api_key TEXT NOT NULL DEFAULT '',
    custom_endpoint VARCHAR(250) NOT NULL DEFAULT '',
    aktif BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO wa_gateway_daerah (daerah, provider, api_key, custom_endpoint, aktif)
VALUES
    ('Kota Tangerang', 'starsender', '', '', TRUE),
    ('Tangerang Selatan', 'starsender', '', '', TRUE),
    ('Kab. Tangerang', 'starsender', '', '', TRUE),
    ('Cilegon', 'starsender', '', '', TRUE),
    ('Kota Serang', 'starsender', '', '', TRUE),
    ('Kab. Serang', 'starsender', '', '', TRUE),
    ('Pandeglang', 'starsender', '', '', TRUE),
    ('Lebak', 'starsender', '', '', TRUE)
ON CONFLICT (daerah) DO NOTHING;

CREATE TABLE IF NOT EXISTS pengaturan_sistem (
    parameter VARCHAR(64) PRIMARY KEY,
    nilai TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS user_sessions (
    token VARCHAR(128) PRIMARY KEY,
    role VARCHAR(20) NOT NULL,
    no_wa_norm VARCHAR(20) NOT NULL,
    raw_wa VARCHAR(30) NOT NULL,
    nama VARCHAR(80) NOT NULL DEFAULT '',
    user_id BIGINT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE user_sessions ADD COLUMN IF NOT EXISTS admin_role VARCHAR(30) NOT NULL DEFAULT 'super_admin';
ALTER TABLE user_sessions ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_user_sessions_expires ON user_sessions (expires_at);

CREATE TABLE IF NOT EXISTS api_rate_limits (
    rl_key VARCHAR(120) PRIMARY KEY,
    attempts INTEGER NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_api_rate_limits_expires ON api_rate_limits (expires_at);

-- Tabel Khusus Sinkronisasi lazmitra.my.id (/admin/input, /admin, /live)
CREATE TABLE IF NOT EXISTS whitelist_duta_khusus (
    id BIGSERIAL PRIMARY KEY,
    kode_wilayah VARCHAR(80) NOT NULL UNIQUE,
    kode_mitra VARCHAR(80) NOT NULL DEFAULT '',
    nama VARCHAR(120) NOT NULL DEFAULT '',
    lembaga_zakat VARCHAR(80) NOT NULL DEFAULT '',
    id_duta_lembaga VARCHAR(40) NOT NULL DEFAULT '',
    aktif BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_whitelist_duta_aktif ON whitelist_duta_khusus (aktif, LOWER(kode_wilayah));

CREATE TABLE IF NOT EXISTS transaksi_khusus (
    trx_hash VARCHAR(120) PRIMARY KEY,
    laz_id VARCHAR(40) NOT NULL,
    periode_id VARCHAR(60) NOT NULL DEFAULT 'RAMADHAN_1448H',
    kode_wilayah VARCHAR(80) NOT NULL,
    kode_mitra_raw VARCHAR(80) NOT NULL DEFAULT '',
    program_id VARCHAR(40) NOT NULL DEFAULT 'sedekah',
    jenis_raw VARCHAR(80) NOT NULL DEFAULT 'Infak Sedekah',
    jenis_kanonik VARCHAR(60) NOT NULL DEFAULT 'Infak Sedekah',
    tanggal VARCHAR(30) NOT NULL,
    nama_donatur VARCHAR(120) NOT NULL DEFAULT 'Hamba Allah',
    nominal BIGINT NOT NULL DEFAULT 0,
    lk VARCHAR(40) NOT NULL DEFAULT '',
    catatan TEXT NOT NULL DEFAULT '',
    sumber_data VARCHAR(40) NOT NULL DEFAULT 'KONFIRMASI_MANUAL',
    status VARCHAR(20) NOT NULL DEFAULT 'VERIFIED',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_transaksi_khusus_kode_status ON transaksi_khusus (LOWER(kode_wilayah), status);
CREATE INDEX IF NOT EXISTS idx_transaksi_khusus_laz_status ON transaksi_khusus (LOWER(laz_id), status);
ALTER TABLE transaksi_khusus ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT 'Wilayah Banten';
CREATE INDEX IF NOT EXISTS idx_transaksi_khusus_daerah ON transaksi_khusus (daerah);
UPDATE transaksi_khusus SET daerah = 'Wilayah Banten' WHERE TRIM(daerah) = '';

ALTER TABLE whitelist_duta_khusus ADD COLUMN IF NOT EXISTS group_name VARCHAR(60) NOT NULL DEFAULT '';
ALTER TABLE whitelist_duta_khusus ADD COLUMN IF NOT EXISTS daerah VARCHAR(60) NOT NULL DEFAULT 'Wilayah Banten';
CREATE INDEX IF NOT EXISTS idx_whitelist_duta_group ON whitelist_duta_khusus (group_name);
UPDATE whitelist_duta_khusus SET daerah = 'Wilayah Banten' WHERE TRIM(daerah) = '';

-- Seed seluruh 139 Duta Khusus Banten lengkap dengan posisi group_name (Group 01 - Group 25)
INSERT INTO whitelist_duta_khusus (kode_wilayah, kode_mitra, nama, lembaga_zakat, id_duta_lembaga, group_name, aktif) VALUES
    ('Banten_001', 'Banten_001', 'Banten_001', 'IZI', 'Banten_001', 'Group 08', TRUE),
    ('Banten_002', 'Banten_002', 'Banten_002', 'IZI', 'Banten_002', 'Group 08', TRUE),
    ('Banten_003', 'Banten_003', 'Banten_003', 'IZI', 'Banten_003', 'Group 03', TRUE),
    ('Banten_004', 'Banten_004', 'Banten_004', 'IZI', 'Banten_004', 'Group 03', TRUE),
    ('Banten_006', 'Banten_006', 'Banten_006', 'IZI', 'Banten_006', 'Group 04', TRUE),
    ('Banten_007', 'Banten_007', 'Banten_007', 'IZI', 'Banten_007', 'Group 09', TRUE),
    ('Banten_008', 'Banten_008', 'Banten_008', 'IZI', 'Banten_008', 'Group 09', TRUE),
    ('Banten_009', 'Banten_009', 'Banten_009', 'IZI', 'Banten_009', 'Group 07', TRUE),
    ('Banten_010', 'Banten_010', 'Banten_010', 'IZI', 'Banten_010', 'Group 11', TRUE),
    ('Banten_011', 'Banten_011', 'Banten_011', 'IZI', 'Banten_011', 'Group 11', TRUE),
    ('Banten_013', 'Banten_013', 'Banten_013', 'IZI', 'Banten_013', 'Group 13', TRUE),
    ('Banten_014', 'Banten_014', 'Banten_014', 'IZI', 'Banten_014', 'Group 08', TRUE),
    ('Banten_015', 'Banten_015', 'Banten_015', 'IZI', 'Banten_015', 'Group 13', TRUE),
    ('Banten_016', 'Banten_016', 'Banten_016', 'IZI', 'Banten_016', 'Group 13', TRUE),
    ('Banten_017', 'Banten_017', 'Banten_017', 'IZI', 'Banten_017', 'Group 13', TRUE),
    ('Banten_020', 'Banten_020', 'Banten_020', 'IZI', 'Banten_020', 'Group 05', TRUE),
    ('Banten_021', 'Banten_021', 'Banten_021', 'IZI', 'Banten_021', 'Group 05', TRUE),
    ('Banten_022', 'Banten_022', 'Banten_022', 'IZI', 'Banten_022', 'Group 05', TRUE),
    ('BNTN01', 'BNTN01', 'BNTN01', 'HARFA', 'BNTN01', 'Group 08', TRUE),
    ('BNTN02', 'BNTN02', 'BNTN02', 'HARFA', 'BNTN02', 'Group 22', TRUE),
    ('BNTN03', 'BNTN03', 'BNTN03', 'HARFA', 'BNTN03', 'Group 22', TRUE),
    ('BNTN04', 'BNTN04', 'BNTN04', 'HARFA', 'BNTN04', 'Group 22', TRUE),
    ('BNTN05', 'BNTN05', 'BNTN05', 'HARFA', 'BNTN05', 'Group 22', TRUE),
    ('BNTN06', 'BNTN06', 'BNTN06', 'HARFA', 'BNTN06', 'Group 22', TRUE),
    ('BNTN07', 'BNTN07', 'BNTN07', 'HARFA', 'BNTN07', 'Group 03', TRUE),
    ('BNTN08', 'BNTN08', 'BNTN08', 'HARFA', 'BNTN08', 'Group 03', TRUE),
    ('BNTN10', 'BNTN10', 'BNTN10', 'HARFA', 'BNTN10', 'Group 04', TRUE),
    ('BNTN100', 'BNTN100', 'BNTN100', 'HARFA', 'BNTN100', 'Group 02', TRUE),
    ('BNTN101', 'BNTN101', 'BNTN101', 'HARFA', 'BNTN101', 'Group 02', TRUE),
    ('BNTN102', 'BNTN102', 'BNTN102', 'HARFA', 'BNTN102', 'Group 02', TRUE),
    ('BNTN103', 'BNTN103', 'BNTN103', 'HARFA', 'BNTN103', 'Group 02', TRUE),
    ('BNTN104', 'BNTN104', 'BNTN104', 'HARFA', 'BNTN104', 'Group 02', TRUE),
    ('BNTN105', 'BNTN105', 'BNTN105', 'HARFA', 'BNTN105', 'Group 02', TRUE),
    ('BNTN11', 'BNTN11', 'BNTN11', 'HARFA', 'BNTN11', 'Group 21', TRUE),
    ('BNTN12', 'BNTN12', 'BNTN12', 'HARFA', 'BNTN12', 'Group 21', TRUE),
    ('BNTN13', 'BNTN13', 'BNTN13', 'HARFA', 'BNTN13', 'Group 21', TRUE),
    ('BNTN14', 'BNTN14', 'BNTN14', 'HARFA', 'BNTN14', 'Group 21', TRUE),
    ('BNTN15', 'BNTN15', 'BNTN15', 'HARFA', 'BNTN15', 'Group 16', TRUE),
    ('BNTN16', 'BNTN16', 'BNTN16', 'HARFA', 'BNTN16', 'Group 25', TRUE),
    ('BNTN17', 'BNTN17', 'BNTN17', 'HARFA', 'BNTN17', 'Group 25', TRUE),
    ('BNTN18', 'BNTN18', 'BNTN18', 'HARFA', 'BNTN18', 'Group 16', TRUE),
    ('BNTN19', 'BNTN19', 'BNTN19', 'HARFA', 'BNTN19', 'Group 16', TRUE),
    ('BNTN21', 'BNTN21', 'BNTN21', 'HARFA', 'BNTN21', 'Group 17', TRUE),
    ('BNTN22', 'BNTN22', 'BNTN22', 'HARFA', 'BNTN22', 'Group 17', TRUE),
    ('BNTN23', 'BNTN23', 'BNTN23', 'HARFA', 'BNTN23', 'Group 17', TRUE),
    ('BNTN24', 'BNTN24', 'BNTN24', 'HARFA', 'BNTN24', 'Group 17', TRUE),
    ('BNTN25', 'BNTN25', 'BNTN25', 'HARFA', 'BNTN25', 'Group 17', TRUE),
    ('BNTN26', 'BNTN26', 'BNTN26', 'HARFA', 'BNTN26', 'Group 12', TRUE),
    ('BNTN27', 'BNTN27', 'BNTN27', 'HARFA', 'BNTN27', 'Group 12', TRUE),
    ('BNTN28', 'BNTN28', 'BNTN28', 'HARFA', 'BNTN28', 'Group 06', TRUE),
    ('BNTN30', 'BNTN30', 'BNTN30', 'HARFA', 'BNTN30', 'Group 06', TRUE),
    ('BNTN31', 'BNTN31', 'BNTN31', 'HARFA', 'BNTN31', 'Group 06', TRUE),
    ('BNTN32', 'BNTN32', 'BNTN32', 'HARFA', 'BNTN32', 'Group 08', TRUE),
    ('BNTN33', 'BNTN33', 'BNTN33', 'HARFA', 'BNTN33', 'Group 24', TRUE),
    ('BNTN34', 'BNTN34', 'BNTN34', 'HARFA', 'BNTN34', 'Group 10', TRUE),
    ('BNTN35', 'BNTN35', 'BNTN35', 'HARFA', 'BNTN35', 'Group 10', TRUE),
    ('BNTN36', 'BNTN36', 'BNTN36', 'HARFA', 'BNTN36', 'Group 10', TRUE),
    ('BNTN37', 'BNTN37', 'BNTN37', 'HARFA', 'BNTN37', 'Group 07', TRUE),
    ('BNTN38', 'BNTN38', 'BNTN38', 'HARFA', 'BNTN38', 'Group 07', TRUE),
    ('BNTN39', 'BNTN39', 'BNTN39', 'HARFA', 'BNTN39', 'Group 07', TRUE),
    ('BNTN40', 'BNTN40', 'BNTN40', 'HARFA', 'BNTN40', 'Group 07', TRUE),
    ('BNTN41', 'BNTN41', 'BNTN41', 'HARFA', 'BNTN41', 'Group 07', TRUE),
    ('BNTN42', 'BNTN42', 'BNTN42', 'HARFA', 'BNTN42', 'Group 11', TRUE),
    ('BNTN43', 'BNTN43', 'BNTN43', 'HARFA', 'BNTN43', 'Group 01', TRUE),
    ('BNTN44', 'BNTN44', 'BNTN44', 'HARFA', 'BNTN44', 'Group 01', TRUE),
    ('BNTN45', 'BNTN45', 'BNTN45', 'HARFA', 'BNTN45', 'Group 01', TRUE),
    ('BNTN47', 'BNTN47', 'BNTN47', 'HARFA', 'BNTN47', 'Group 01', TRUE),
    ('BNTN48', 'BNTN48', 'BNTN48', 'HARFA', 'BNTN48', 'Group 01', TRUE),
    ('BNTN49', 'BNTN49', 'BNTN49', 'HARFA', 'BNTN49', 'Group 20', TRUE),
    ('BNTN50', 'BNTN50', 'BNTN50', 'HARFA', 'BNTN50', 'Group 20', TRUE),
    ('BNTN51', 'BNTN51', 'BNTN51', 'HARFA', 'BNTN51', 'Group 20', TRUE),
    ('BNTN52', 'BNTN52', 'BNTN52', 'HARFA', 'BNTN52', 'Group 20', TRUE),
    ('BNTN53', 'BNTN53', 'BNTN53', 'HARFA', 'BNTN53', 'Group 20', TRUE),
    ('BNTN54', 'BNTN54', 'BNTN54', 'HARFA', 'BNTN54', 'Group 20', TRUE),
    ('BNTN55', 'BNTN55', 'BNTN55', 'HARFA', 'BNTN55', 'Group 19', TRUE),
    ('BNTN56', 'BNTN56', 'BNTN56', 'HARFA', 'BNTN56', 'Group 19', TRUE),
    ('BNTN57', 'BNTN57', 'BNTN57', 'HARFA', 'BNTN57', 'Group 19', TRUE),
    ('BNTN58', 'BNTN58', 'BNTN58', 'HARFA', 'BNTN58', 'Group 08', TRUE),
    ('BNTN61', 'BNTN61', 'BNTN61', 'HARFA', 'BNTN61', 'Group 02', TRUE),
    ('BNTN65', 'BNTN65', 'BNTN65', 'HARFA', 'BNTN65', 'Group 18', TRUE),
    ('BNTN66', 'BNTN66', 'BNTN66', 'HARFA', 'BNTN66', 'Group 18', TRUE),
    ('BNTN67', 'BNTN67', 'BNTN67', 'HARFA', 'BNTN67', 'Group 18', TRUE),
    ('BNTN68', 'BNTN68', 'BNTN68', 'HARFA', 'BNTN68', 'Group 18', TRUE),
    ('BNTN69', 'BNTN69', 'BNTN69', 'HARFA', 'BNTN69', 'Group 18', TRUE),
    ('BNTN71', 'BNTN71', 'BNTN71', 'HARFA', 'BNTN71', 'Group 18', TRUE),
    ('BNTN72', 'BNTN72', 'BNTN72', 'HARFA', 'BNTN72', 'Group 04', TRUE),
    ('BNTN73', 'BNTN73', 'BNTN73', 'HARFA', 'BNTN73', 'Group 04', TRUE),
    ('BNTN74', 'BNTN74', 'BNTN74', 'HARFA', 'BNTN74', 'Group 04', TRUE),
    ('BNTN75', 'BNTN75', 'BNTN75', 'HARFA', 'BNTN75', 'Group 04', TRUE),
    ('BNTN76', 'BNTN76', 'BNTN76', 'HARFA', 'BNTN76', 'Group 04', TRUE),
    ('BNTN79', 'BNTN79', 'BNTN79', 'HARFA', 'BNTN79', 'Group 06', TRUE),
    ('BNTN80', 'BNTN80', 'BNTN80', 'HARFA', 'BNTN80', 'Group 06', TRUE),
    ('BNTN81', 'BNTN81', 'BNTN81', 'HARFA', 'BNTN81', 'Group 06', TRUE),
    ('BNTN82', 'BNTN82', 'BNTN82', 'HARFA', 'BNTN82', 'Group 06', TRUE),
    ('BNTN83', 'BNTN83', 'BNTN83', 'HARFA', 'BNTN83', 'Group 06', TRUE),
    ('BNTN84', 'BNTN84', 'BNTN84', 'HARFA', 'BNTN84', 'Group 05', TRUE),
    ('BNTN85', 'BNTN85', 'BNTN85', 'HARFA', 'BNTN85', 'Group 05', TRUE),
    ('BNTN86', 'BNTN86', 'BNTN86', 'HARFA', 'BNTN86', 'Group 23', TRUE),
    ('BNTN87', 'BNTN87', 'BNTN87', 'HARFA', 'BNTN87', 'Group 23', TRUE),
    ('BNTN88', 'BNTN88', 'BNTN88', 'HARFA', 'BNTN88', 'Group 23', TRUE),
    ('BNTN89', 'BNTN89', 'BNTN89', 'HARFA', 'BNTN89', 'Group 23', TRUE),
    ('BNTN90', 'BNTN90', 'BNTN90', 'HARFA', 'BNTN90', 'Group 24', TRUE),
    ('BNTN91', 'BNTN91', 'BNTN91', 'HARFA', 'BNTN91', 'Group 24', TRUE),
    ('BNTN92', 'BNTN92', 'BNTN92', 'HARFA', 'BNTN92', 'Group 24', TRUE),
    ('BNTN93', 'BNTN93', 'BNTN93', 'HARFA', 'BNTN93', 'Group 24', TRUE),
    ('BNTN94', 'BNTN94', 'BNTN94', 'HARFA', 'BNTN94', 'Group 15', TRUE),
    ('BNTN95', 'BNTN95', 'BNTN95', 'HARFA', 'BNTN95', 'Group 15', TRUE),
    ('BNTN96', 'BNTN96', 'BNTN96', 'HARFA', 'BNTN96', 'Group 15', TRUE),
    ('BNTN97', 'BNTN97', 'BNTN97', 'HARFA', 'BNTN97', 'Group 15', TRUE),
    ('BNTN98', 'BNTN98', 'BNTN98', 'HARFA', 'BNTN98', 'Group 15', TRUE),
    ('BNTN99', 'BNTN99', 'BNTN99', 'HARFA', 'BNTN99', 'Group 02', TRUE),
    ('BTWL10028', 'BTWL10028', 'BTWL10028', 'YAKESMA', 'BTWL10028', 'Group 03', TRUE),
    ('BTWL10029', 'BTWL10029', 'BTWL10029', 'YAKESMA', 'BTWL10029', 'Group 03', TRUE),
    ('BTWL10030', 'BTWL10030', 'BTWL10030', 'YAKESMA', 'BTWL10030', 'Group 09', TRUE),
    ('BTWL10032', 'BTWL10032', 'BTWL10032', 'YAKESMA', 'BTWL10032', 'Group 09', TRUE),
    ('BTWL10033', 'BTWL10033', 'BTWL10033', 'YAKESMA', 'BTWL10033', 'Group 12', TRUE),
    ('BTWL10034', 'BTWL10034', 'BTWL10034', 'YAKESMA', 'BTWL10034', 'Group 12', TRUE),
    ('BTWL10035', 'BTWL10035', 'BTWL10035', 'YAKESMA', 'BTWL10035', 'Group 12', TRUE),
    ('BTWL10036', 'BTWL10036', 'BTWL10036', 'YAKESMA', 'BTWL10036', 'Group 12', TRUE),
    ('BTWL10037', 'BTWL10037', 'BTWL10037', 'YAKESMA', 'BTWL10037', 'Group 12', TRUE),
    ('BTWL10038', 'BTWL10038', 'BTWL10038', 'YAKESMA', 'BTWL10038', 'Group 10', TRUE),
    ('BTWL10041', 'BTWL10041', 'BTWL10041', 'YAKESMA', 'BTWL10041', 'Group 11', TRUE),
    ('BTWL10042', 'BTWL10042', 'BTWL10042', 'YAKESMA', 'BTWL10042', 'Group 19', TRUE),
    ('BTWL10043', 'BTWL10043', 'BTWL10043', 'YAKESMA', 'BTWL10043', 'Group 13', TRUE),
    ('BTWL10044', 'BTWL10044', 'BTWL10044', 'YAKESMA', 'BTWL10044', 'Group 13', TRUE),
    ('BTWL10045', 'BTWL10045', 'BTWL10045', 'YAKESMA', 'BTWL10045', 'Group 13', TRUE),
    ('BTWL10046', 'BTWL10046', 'BTWL10046', 'YAKESMA', 'BTWL10046', 'Group 13', TRUE),
    ('BTWL10047', 'BTWL10047', 'BTWL10047', 'YAKESMA', 'BTWL10047', 'Group 14', TRUE),
    ('BTWL10048', 'BTWL10048', 'BTWL10048', 'YAKESMA', 'BTWL10048', 'Group 14', TRUE),
    ('BTWL10049', 'BTWL10049', 'BTWL10049', 'YAKESMA', 'BTWL10049', 'Group 14', TRUE),
    ('BTWL10050', 'BTWL10050', 'BTWL10050', 'YAKESMA', 'BTWL10050', 'Group 14', TRUE),
    ('BTWL10051', 'BTWL10051', 'BTWL10051', 'YAKESMA', 'BTWL10051', 'Group 14', TRUE),
    ('relawan_wilayahbanten1', '9032436000001', 'relawan_wilayahbanten1', 'RUMAHZAKAT', '9032436000001', 'Group 07', TRUE),
    ('relawan_wilayahbanten2', '9032436000002', 'relawan_wilayahbanten2', 'RUMAHZAKAT', '9032436000002', 'Group 07', TRUE),
    ('relawan_wilayahbanten3', '9032436000003', 'relawan_wilayahbanten3', 'RUMAHZAKAT', '9032436000003', 'Group 07', TRUE),
    ('relawan_wilayahbanten4', '9032436000004', 'relawan_wilayahbanten4', 'RUMAHZAKAT', '9032436000004', 'Group 03', TRUE),
    ('relawan_wilayahbanten5', '9032436000005', 'relawan_wilayahbanten5', 'RUMAHZAKAT', '9032436000005', 'Group 01', TRUE),
    ('relawan_wilayahbanten6', '9032436000006', 'relawan_wilayahbanten6', 'RUMAHZAKAT', '9032436000006', 'Group 10', TRUE),
    ('relawan_wilayahbanten7', '9032436000007', 'relawan_wilayahbanten7', 'RUMAHZAKAT', '9032436000007', 'Group 10', TRUE)
ON CONFLICT (kode_wilayah) DO UPDATE SET
    kode_mitra = EXCLUDED.kode_mitra,
    nama = EXCLUDED.nama,
    lembaga_zakat = EXCLUDED.lembaga_zakat,
    id_duta_lembaga = EXCLUDED.id_duta_lembaga,
    group_name = EXCLUDED.group_name,
    aktif = TRUE;

-- Master Konfigurasi Jenis Penghimpunan (Single Source of Truth untuk KitaDuta & lazmitra.my.id)
CREATE TABLE IF NOT EXISTS jenis_penghimpunan (
    id BIGSERIAL PRIMARY KEY,
    program_id VARCHAR(60) NOT NULL UNIQUE,
    nama VARCHAR(80) NOT NULL UNIQUE,
    aliases TEXT NOT NULL DEFAULT '',
    visible BOOLEAN NOT NULL DEFAULT TRUE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    persen_laz DOUBLE PRECISION NOT NULL DEFAULT 15,
    persen_daerah DOUBLE PRECISION NOT NULL DEFAULT 50,
    persen_wilayah DOUBLE PRECISION NOT NULL DEFAULT 35,
    urutan INT NOT NULL DEFAULT 100,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_jenis_penghimpunan_urutan ON jenis_penghimpunan (urutan, id);

INSERT INTO jenis_penghimpunan (program_id, nama, aliases, visible, is_default, persen_laz, persen_daerah, persen_wilayah, urutan) VALUES
    ('zakat_fitrah', 'Zakat Fitrah', 'fitrah,zakat_fitrah', TRUE, TRUE, 12.5, 50, 37.5, 1),
    ('zakat_maal', 'Zakat Maal/Zakat Profesi', 'maal,profesi,zakat_maal,zakat maal,zakat profesi', TRUE, TRUE, 12.5, 50, 37.5, 2),
    ('fidyah', 'Fidyah', 'fidyah', TRUE, TRUE, 12.5, 50, 37.5, 3),
    ('infak_sedekah', 'Infak Sedekah', 'sedekah,infak_sedekah,infak', TRUE, TRUE, 20, 50, 30, 4),
    ('infak_terikat_daerah', 'Infak Terikat Daerah', 'infak_terikat,infak_terikat_daerah,infak terikat', TRUE, TRUE, 10, 70, 20, 5),
    ('infak_palestina', 'Infak Palestina', 'infak_palestina,palestina,dunia_islam,bantuan dunia islam', TRUE, TRUE, 15, 35, 50, 6)
ON CONFLICT (program_id) DO NOTHING;

-- Master Pengaturan Target Per Daerah & Wilayah (Duta Khusus vs Non-Khusus)
CREATE TABLE IF NOT EXISTS target_daerah (
    daerah VARCHAR(60) PRIMARY KEY,
    kategori VARCHAR(20) NOT NULL DEFAULT 'non_khusus',
    target_per_duta BIGINT NOT NULL DEFAULT 7000000,
    urutan INT NOT NULL DEFAULT 10,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO target_daerah (daerah, kategori, target_per_duta, urutan) VALUES
    ('Wilayah Banten', 'khusus', 8000000, 0),
    ('Kota Tangerang', 'non_khusus', 7000000, 1),
    ('Tangerang Selatan', 'non_khusus', 7000000, 2),
    ('Kab. Tangerang', 'non_khusus', 7000000, 3),
    ('Cilegon', 'non_khusus', 7000000, 4),
    ('Kota Serang', 'non_khusus', 7000000, 5),
    ('Kab. Serang', 'non_khusus', 7000000, 6),
    ('Pandeglang', 'non_khusus', 7000000, 7),
    ('Lebak', 'non_khusus', 7000000, 8)
ON CONFLICT (daerah) DO NOTHING;

-- Pengaturan Granular Per Daerah (Reward, Checklist Akad Reward, Outbound API Hak Daerah, Template WA Daerah)
CREATE TABLE IF NOT EXISTS daerah_settings (
    daerah VARCHAR(60) PRIMARY KEY,
    reward_min_nominal BIGINT NOT NULL DEFAULT 5000000,
    reward_persen DOUBLE PRECISION NOT NULL DEFAULT 5,
    reward_jenis_json TEXT NOT NULL DEFAULT '[]',
    outbound_api_url TEXT NOT NULL DEFAULT '',
    outbound_api_key TEXT NOT NULL DEFAULT '',
    outbound_auto_push BOOLEAN NOT NULL DEFAULT TRUE,
    wa_tpl_capaian TEXT NOT NULL DEFAULT '',
    wa_tpl_akun TEXT NOT NULL DEFAULT '',
    nama_organisasi VARCHAR(120) NOT NULL DEFAULT '',
    nama_ketua VARCHAR(100) NOT NULL DEFAULT '',
    id_organisasi_tetap VARCHAR(40) NOT NULL DEFAULT '',
    url_portal VARCHAR(250) NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE daerah_settings ADD COLUMN IF NOT EXISTS nama_organisasi VARCHAR(120) NOT NULL DEFAULT '';
ALTER TABLE daerah_settings ADD COLUMN IF NOT EXISTS nama_ketua VARCHAR(100) NOT NULL DEFAULT '';
ALTER TABLE daerah_settings ADD COLUMN IF NOT EXISTS id_organisasi_tetap VARCHAR(40) NOT NULL DEFAULT '';
ALTER TABLE daerah_settings ADD COLUMN IF NOT EXISTS url_portal VARCHAR(250) NOT NULL DEFAULT '';

INSERT INTO daerah_settings (daerah) VALUES
    ('Wilayah Banten'),
    ('Kota Tangerang'),
    ('Tangerang Selatan'),
    ('Kab. Tangerang'),
    ('Cilegon'),
    ('Kota Serang'),
    ('Kab. Serang'),
    ('Pandeglang'),
    ('Lebak')
ON CONFLICT (daerah) DO NOTHING;
