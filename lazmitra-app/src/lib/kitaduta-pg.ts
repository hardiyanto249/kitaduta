import { Pool } from "pg";
import type { LazConfig, Program, Relawan, Transaksi } from "./types";

declare global {
  // eslint-disable-next-line no-var
  var __kitadutaPgPool: Pool | undefined;
  // eslint-disable-next-line no-var
  var __kitadutaSchemaReady: boolean | undefined;
}

export interface WhitelistDutaRow {
  kode_wilayah: string;
  kode_mitra: string;
  nama: string;
  lembaga_zakat: string;
  id_duta_lembaga: string;
  group_name: string;
  aktif: boolean;
}

export const KITADUTA_CANONICAL_PROGRAMS: Array<{
  program_id: string;
  nama: string;
  deskripsi: string;
  ikon: string;
  defaultLazPct: number;
  defaultWilayahPct: number;
}> = [
  {
    program_id: "zakat_fitrah",
    nama: "Zakat Fitrah",
    deskripsi: "Zakat wajib di bulan Ramadan",
    ikon: "moon",
    defaultLazPct: 0.125,
    defaultWilayahPct: 0.875,
  },
  {
    program_id: "zakat_maal",
    nama: "Zakat Maal/Zakat Profesi",
    deskripsi: "Zakat harta dan penghasilan profesi",
    ikon: "coins",
    defaultLazPct: 0.125,
    defaultWilayahPct: 0.875,
  },
  {
    program_id: "fidyah",
    nama: "Fidyah",
    deskripsi: "Pengganti puasa Ramadan",
    ikon: "utensils",
    defaultLazPct: 0.125,
    defaultWilayahPct: 0.875,
  },
  {
    program_id: "infak_sedekah",
    nama: "Infak Sedekah",
    deskripsi: "Infak dan sedekah umum",
    ikon: "heart",
    defaultLazPct: 0.2,
    defaultWilayahPct: 0.8,
  },
  {
    program_id: "infak_terikat_daerah",
    nama: "Infak Terikat Daerah",
    deskripsi: "Infak terikat untuk program daerah",
    ikon: "building",
    defaultLazPct: 0.1,
    defaultWilayahPct: 0.9,
  },
  {
    program_id: "infak_palestina",
    nama: "Infak Palestina",
    deskripsi: "Donasi kemanusiaan Palestina & dunia Islam",
    ikon: "globe",
    defaultLazPct: 0.15,
    defaultWilayahPct: 0.85,
  },
];

export function isKitadutaSpecialEnabled(): boolean {
  return Boolean(process.env.KITADUTA_DATABASE_URL?.trim());
}

export function getKitadutaPool(): Pool | null {
  const url = process.env.KITADUTA_DATABASE_URL?.trim();
  if (!url) return null;

  if (!globalThis.__kitadutaPgPool) {
    globalThis.__kitadutaPgPool = new Pool({
      connectionString: url,
      max: Number(process.env.PG_POOL_MAX || 5),
      idleTimeoutMillis: 15000,
      connectionTimeoutMillis: 5000,
      allowExitOnIdle: true,
    });
  }
  return globalThis.__kitadutaPgPool;
}

export async function ensureKitadutaSpecialTables(pool: Pool): Promise<void> {
  if (globalThis.__kitadutaSchemaReady) return;
  await pool.query(`
    CREATE TABLE IF NOT EXISTS whitelist_duta_khusus (
      id BIGSERIAL PRIMARY KEY,
      kode_wilayah VARCHAR(80) NOT NULL UNIQUE,
      kode_mitra VARCHAR(80) NOT NULL DEFAULT '',
      nama VARCHAR(120) NOT NULL DEFAULT '',
      lembaga_zakat VARCHAR(80) NOT NULL DEFAULT '',
      id_duta_lembaga VARCHAR(40) NOT NULL DEFAULT '',
      group_name VARCHAR(60) NOT NULL DEFAULT '',
      aktif BOOLEAN NOT NULL DEFAULT TRUE,
      created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    );
    ALTER TABLE whitelist_duta_khusus ADD COLUMN IF NOT EXISTS group_name VARCHAR(60) NOT NULL DEFAULT '';
    CREATE INDEX IF NOT EXISTS idx_whitelist_duta_aktif ON whitelist_duta_khusus (aktif, LOWER(kode_wilayah));
    CREATE INDEX IF NOT EXISTS idx_whitelist_duta_group ON whitelist_duta_khusus (group_name);

    CREATE TABLE IF NOT EXISTS transaksi_khusus (
      trx_hash VARCHAR(120) PRIMARY KEY,
      laz_id VARCHAR(40) NOT NULL,
      periode_id VARCHAR(60) NOT NULL DEFAULT 'RAMADHAN_1448H',
      kode_wilayah VARCHAR(80) NOT NULL,
      kode_mitra_raw VARCHAR(80) NOT NULL DEFAULT '',
      program_id VARCHAR(40) NOT NULL DEFAULT 'infak_sedekah',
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

    CREATE TABLE IF NOT EXISTS target_daerah (
      daerah VARCHAR(60) PRIMARY KEY,
      kategori VARCHAR(20) NOT NULL DEFAULT 'non_khusus',
      target_per_duta BIGINT NOT NULL DEFAULT 7000000,
      urutan INT NOT NULL DEFAULT 10,
      updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    );
    INSERT INTO target_daerah (daerah, kategori, target_per_duta, urutan) VALUES
      ('Wilayah Banten', 'khusus', 8000000, 0)
    ON CONFLICT (daerah) DO NOTHING;
  `);
  globalThis.__kitadutaSchemaReady = true;
}

export async function loadKitadutaTargetKhusus(pool: Pool): Promise<number | null> {
  await ensureKitadutaSpecialTables(pool);
  const res = await pool.query(
    `SELECT target_per_duta FROM target_daerah WHERE LOWER(daerah) = LOWER('Wilayah Banten') LIMIT 1`
  );
  if (res.rows.length === 0) return null;
  const val = Number(res.rows[0].target_per_duta);
  return Number.isFinite(val) && val > 0 ? val : null;
}

export interface JenisConfigRow {
  program_id: string;
  nama: string;
  aliases: string;
  visible: boolean;
  is_default: boolean;
  persen_laz: number;
  persen_daerah: number;
  persen_wilayah: number;
  urutan: number;
}

async function loadJenisConfigRows(pool: Pool): Promise<JenisConfigRow[]> {
  await ensureKitadutaSpecialTables(pool);
  const res = await pool.query(
    `SELECT program_id, nama, aliases, visible, is_default, persen_laz, persen_daerah, persen_wilayah, urutan
     FROM jenis_penghimpunan
     ORDER BY urutan ASC, id ASC`
  );
  return res.rows.map((r) => ({
    program_id: String(r.program_id || "").trim(),
    nama: String(r.nama || "").trim(),
    aliases: String(r.aliases || "").trim(),
    visible: Boolean(r.visible),
    is_default: Boolean(r.is_default),
    persen_laz: Number(r.persen_laz ?? 15),
    persen_daerah: Number(r.persen_daerah ?? 50),
    persen_wilayah: Number(r.persen_wilayah ?? 35),
    urutan: Number(r.urutan ?? 100),
  }));
}

export function normalizeToKitadutaJenis(
  rawProgramOrJenis: string,
  jenisRows?: JenisConfigRow[]
): {
  program_id: string;
  jenis_kanonik: string;
} {
  const s = String(rawProgramOrJenis || "").toLowerCase().trim();
  if (s && Array.isArray(jenisRows) && jenisRows.length > 0) {
    for (const row of jenisRows) {
      if (row.program_id.toLowerCase() === s || row.nama.toLowerCase() === s) {
        return { program_id: row.program_id, jenis_kanonik: row.nama };
      }
      if (row.aliases) {
        const parts = row.aliases
          .split(",")
          .map((p) => p.trim().toLowerCase())
          .filter(Boolean);
        if (parts.includes(s)) {
          return { program_id: row.program_id, jenis_kanonik: row.nama };
        }
      }
    }
  }
  if (s.includes("fitrah")) {
    return { program_id: "zakat_fitrah", jenis_kanonik: "Zakat Fitrah" };
  }
  if (
    s.includes("maal") ||
    s.includes("mal") ||
    s.includes("profesi") ||
    s.includes("penghasilan")
  ) {
    return {
      program_id: "zakat_maal",
      jenis_kanonik: "Zakat Maal/Zakat Profesi",
    };
  }
  if (s.includes("fidyah")) {
    return { program_id: "fidyah", jenis_kanonik: "Fidyah" };
  }
  if (s.includes("terikat") || s.includes("daerah")) {
    return {
      program_id: "infak_terikat_daerah",
      jenis_kanonik: "Infak Terikat Daerah",
    };
  }
  if (
    s.includes("palestina") ||
    s.includes("gaza") ||
    s.includes("dunia_islam") ||
    s.includes("dunia islam")
  ) {
    return { program_id: "infak_palestina", jenis_kanonik: "Infak Palestina" };
  }
  return { program_id: "infak_sedekah", jenis_kanonik: "Infak Sedekah" };
}

/**
 * Menentukan apakah seorang Duta/Relawan termasuk Duta Khusus:
 * HANYA exact full-code match di tabel whitelist_duta_khusus (aktif = true), tanpa pola wildcard.
 * Contoh: BNTN100 (ada di whitelist) = Khusus; BNTN200 (tidak di whitelist) = Bukan Khusus.
 */
export function isSpecialDutaCode(
  kodeWilayah: string | null | undefined,
  whitelistSet: Set<string>,
  _extra?: { kode_mitra?: string; group_name?: string }
): boolean {
  const kw = String(kodeWilayah || "").trim();
  if (!kw) return false;
  return whitelistSet.has(kw.toLowerCase());
}

export async function loadKitadutaWhitelist(
  pool: Pool
): Promise<{ rows: WhitelistDutaRow[]; set: Set<string> }> {
  await ensureKitadutaSpecialTables(pool);
  const res = await pool.query(
    `SELECT kode_wilayah, kode_mitra, nama, lembaga_zakat, id_duta_lembaga, group_name, aktif
     FROM whitelist_duta_khusus
     WHERE aktif = TRUE
     ORDER BY kode_wilayah ASC`
  );
  const rows: WhitelistDutaRow[] = res.rows.map((r) => ({
    kode_wilayah: String(r.kode_wilayah || "").trim(),
    kode_mitra: String(r.kode_mitra || "").trim(),
    nama: String(r.nama || "").trim(),
    lembaga_zakat: String(r.lembaga_zakat || "").trim(),
    id_duta_lembaga: String(r.id_duta_lembaga || "").trim(),
    group_name: String(r.group_name || "").trim(),
    aktif: Boolean(r.aktif),
  }));
  const set = new Set<string>();
  for (const r of rows) {
    if (r.kode_wilayah) set.add(r.kode_wilayah.toLowerCase());
  }
  return { rows, set };
}

export async function loadKitadutaPrograms(
  pool: Pool,
  activePeriodeId: string
): Promise<Program[]> {
  const metaByProgramId = new Map(
    KITADUTA_CANONICAL_PROGRAMS.map((p) => [p.program_id, p])
  );

  try {
    const jenisRows = await loadJenisConfigRows(pool);
    if (jenisRows.length > 0) {
      return jenisRows.map((row, idx) => {
        const meta = metaByProgramId.get(row.program_id);
        const pctMitra = Number(row.persen_laz || 0) / 100;
        const pctWilayah =
          (Number(row.persen_daerah || 0) + Number(row.persen_wilayah || 0)) / 100;

        return {
          program_id: row.program_id,
          periode_id: activePeriodeId || "RAMADHAN_1448H",
          nama: row.nama,
          deskripsi: meta?.deskripsi || `Program penghimpunan ${row.nama}`,
          ikon: meta?.ikon || "heart",
          template_wa: "",
          template_ig: "",
          pct_mitra: pctMitra,
          pct_wilayah: pctWilayah,
          hanya_ramadhan:
            row.program_id === "zakat_fitrah" || row.program_id === "fidyah",
          aktif: Boolean(row.visible),
          urutan: row.urutan || idx + 1,
        };
      });
    }
  } catch {
    // fallback to canonical defaults below
  }

  let splitMap: Record<string, { laz?: number; daerah?: number; wilayah?: number }> = {};
  try {
    const cfg = await pool.query(
      `SELECT nilai FROM pengaturan_sistem WHERE parameter = 'PEMBAGIAN_AKAD_JSON' LIMIT 1`
    );
    if (cfg.rows[0]?.nilai) {
      splitMap = JSON.parse(String(cfg.rows[0].nilai));
    }
  } catch {
    // fallback to defaults
  }

  return KITADUTA_CANONICAL_PROGRAMS.map((p, idx) => {
    const sp = splitMap[p.nama];
    const pctMitra = sp && sp.laz !== undefined ? Number(sp.laz) / 100 : p.defaultLazPct;
    const pctWilayah =
      sp && (sp.daerah !== undefined || sp.wilayah !== undefined)
        ? (Number(sp.daerah || 0) + Number(sp.wilayah || 0)) / 100
        : p.defaultWilayahPct;

    return {
      program_id: p.program_id,
      periode_id: activePeriodeId || "RAMADHAN_1448H",
      nama: p.nama,
      deskripsi: p.deskripsi,
      ikon: p.ikon,
      template_wa: "",
      template_ig: "",
      pct_mitra: pctMitra,
      pct_wilayah: pctWilayah,
      hanya_ramadhan: p.program_id === "zakat_fitrah" || p.program_id === "fidyah",
      aktif: true,
      urutan: idx + 1,
    };
  });
}

export async function loadKitadutaLembaga(
  pool: Pool,
  existingLaz: LazConfig[]
): Promise<LazConfig[]> {
  const existingByLower = new Map<string, LazConfig>();
  for (const l of existingLaz) {
    existingByLower.set(l.laz_id.toLowerCase(), l);
    existingByLower.set(l.nama.toLowerCase(), l);
  }

  const res = await pool.query(
    `SELECT id, lembaga_zakat FROM target_lembaga ORDER BY id ASC`
  );
  if (res.rows.length === 0) return existingLaz;

  return res.rows.map((r, idx) => {
    const nama = String(r.lembaga_zakat || "").trim();
    const matched = existingByLower.get(nama.toLowerCase());
    if (matched) {
      return {
        ...matched,
        laz_id: nama,
        kode: nama,
        nama: nama,
        singkatan: nama,
        aktif: true,
        urutan: idx + 1,
      };
    }
    return {
      laz_id: nama,
      kode: nama,
      nama: nama,
      singkatan: nama,
      platform_nama: "Portal Duta Zakat",
      warna_hex: "#059669",
      badge_bg: "bg-emerald-100",
      badge_text: "text-emerald-800",
      url_dashboard: "",
      contoh_kode: "",
      catatan_teknis: "Disinkronkan dari target_lembaga kitadutazakat",
      aktif: true,
      hitung_target_user: true,
      hitung_hak_salur: true,
      urutan: idx + 1,
    };
  });
}

export function filterSpecialRelawan(
  allRelawan: Relawan[],
  whitelistRows: WhitelistDutaRow[],
  whitelistSet: Set<string>
): Relawan[] {
  const wlByCode = new Map<string, WhitelistDutaRow>();
  for (const w of whitelistRows) {
    if (w.kode_wilayah) wlByCode.set(w.kode_wilayah.toLowerCase(), w);
  }

  const filtered = allRelawan
    .filter((r) =>
      isSpecialDutaCode(r.kode_wilayah, whitelistSet, {
        kode_mitra: r.kode_mitra,
        group_name: r.group_name,
      })
    )
    .map((r) => {
      const w = wlByCode.get(r.kode_wilayah.toLowerCase());
      return {
        ...r,
        group_name: (w && w.group_name) || r.group_name || "Tanpa Group",
      };
    });

  const existingCodes = new Set(filtered.map((r) => r.kode_wilayah.toLowerCase()));
  for (const w of whitelistRows) {
    if (!w.kode_wilayah || existingCodes.has(w.kode_wilayah.toLowerCase())) continue;
    filtered.push({
      kode_wilayah: w.kode_wilayah,
      kelas: "KHUSUS",
      inisial: (w.nama || w.kode_wilayah).slice(0, 2).toUpperCase(),
      nama: w.nama || w.kode_wilayah,
      slug: w.kode_wilayah.toLowerCase().replace(/[^a-z0-9]+/g, "-"),
      pin: "123456",
      laz_id: w.lembaga_zakat || "",
      kode_mitra: w.id_duta_lembaga || w.kode_mitra || w.kode_wilayah,
      kode_unik: 0,
      no_wa: "",
      group_name: w.group_name || "Tanpa Group",
      aktif: true,
    });
  }
  return filtered;
}

export async function loadSpecialTransactions(pool: Pool): Promise<Transaksi[]> {
  await ensureKitadutaSpecialTables(pool);
  const jenisRows = await loadJenisConfigRows(pool);
  const res = await pool.query(
    `SELECT * FROM transaksi_khusus ORDER BY tanggal DESC, created_at DESC`
  );
  return res.rows.map((r) => {
    const norm = normalizeToKitadutaJenis(
      String(r.jenis_kanonik || r.program_id || r.jenis_raw || ""),
      jenisRows
    );
    return {
      trx_hash: String(r.trx_hash),
      laz_id: String(r.laz_id),
      periode_id: String(r.periode_id || "RAMADHAN_1448H"),
      kode_wilayah: r.kode_wilayah ? String(r.kode_wilayah) : null,
      kode_mitra_raw: String(r.kode_mitra_raw || ""),
      program_id: norm.program_id,
      jenis_raw: norm.jenis_kanonik,
      tanggal: String(r.tanggal || "").slice(0, 10),
      nama_donatur: String(r.nama_donatur || "Hamba Allah"),
      nominal: Number(r.nominal || 0),
      lk: String(r.lk || ""),
      catatan: String(r.catatan || ""),
      sumber_data: (r.sumber_data || "KONFIRMASI_MANUAL") as Transaksi["sumber_data"],
      status: (r.status || "VERIFIED") as Transaksi["status"],
      created_at: r.created_at instanceof Date ? r.created_at.toISOString() : String(r.created_at || new Date().toISOString()),
    };
  });
}

export async function insertSpecialTransactions(
  pool: Pool,
  items: Transaksi[]
): Promise<{ inserted: number; skipped: number }> {
  await ensureKitadutaSpecialTables(pool);
  const { set: wlSet } = await loadKitadutaWhitelist(pool);
  const jenisRows = await loadJenisConfigRows(pool);
  let inserted = 0;
  let skipped = 0;

  for (const tx of items) {
    if (!isSpecialDutaCode(tx.kode_wilayah, wlSet, { kode_mitra: tx.kode_mitra_raw })) {
      skipped++;
      continue;
    }
    const norm = normalizeToKitadutaJenis(tx.jenis_raw || tx.program_id, jenisRows);
    const res = await pool.query(
      `INSERT INTO transaksi_khusus (
         trx_hash, laz_id, periode_id, kode_wilayah, kode_mitra_raw, program_id,
         jenis_raw, jenis_kanonik, tanggal, nama_donatur, nominal, lk, catatan, sumber_data, status, created_at
       )
       VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
       ON CONFLICT (trx_hash) DO NOTHING`,
      [
        tx.trx_hash,
        tx.laz_id,
        tx.periode_id || "RAMADHAN_1448H",
        tx.kode_wilayah,
        tx.kode_mitra_raw || "",
        norm.program_id,
        norm.jenis_kanonik,
        norm.jenis_kanonik,
        tx.tanggal,
        tx.nama_donatur || "Hamba Allah",
        tx.nominal,
        tx.lk || "",
        tx.catatan || "",
        tx.sumber_data || "KONFIRMASI_MANUAL",
        tx.status || "VERIFIED",
        tx.created_at || new Date().toISOString(),
      ]
    );
    if ((res.rowCount || 0) > 0) inserted++;
    else skipped++;
  }

  return { inserted, skipped };
}

export async function updateSpecialTransaction(
  pool: Pool,
  trxHash: string,
  patch: Partial<Transaksi>
): Promise<Transaksi | null> {
  await ensureKitadutaSpecialTables(pool);
  const existing = await pool.query(
    `SELECT * FROM transaksi_khusus WHERE trx_hash = $1`,
    [trxHash]
  );
  if (existing.rows.length === 0) return null;
  const curr = existing.rows[0];

  const nextKodeWilayah =
    patch.kode_wilayah !== undefined
      ? String(patch.kode_wilayah || "")
      : String(curr.kode_wilayah || "");
  const nextLazId =
    typeof patch.laz_id === "string" ? patch.laz_id : String(curr.laz_id);
  const nextKodeMitra =
    typeof patch.kode_mitra_raw === "string"
      ? patch.kode_mitra_raw
      : String(curr.kode_mitra_raw || "");
  const jenisRows = await loadJenisConfigRows(pool);
  const norm = normalizeToKitadutaJenis(
    String(patch.jenis_raw || patch.program_id || curr.jenis_kanonik || curr.program_id),
    jenisRows
  );
  const nextTanggal =
    typeof patch.tanggal === "string" ? patch.tanggal : String(curr.tanggal);
  const nextDonatur =
    typeof patch.nama_donatur === "string"
      ? patch.nama_donatur
      : String(curr.nama_donatur || "Hamba Allah");
  const nextNominal =
    typeof patch.nominal === "number" ? patch.nominal : Number(curr.nominal || 0);
  const nextLk = typeof patch.lk === "string" ? patch.lk : String(curr.lk || "");
  const nextCatatan =
    typeof patch.catatan === "string" ? patch.catatan : String(curr.catatan || "");
  const nextStatus =
    patch.status === "VERIFIED" || patch.status === "PERLU_CEK"
      ? patch.status
      : (String(curr.status) as Transaksi["status"]);

  const { rows } = await pool.query(
    `UPDATE transaksi_khusus
     SET laz_id = $2,
         kode_wilayah = $3,
         kode_mitra_raw = $4,
         program_id = $5,
         jenis_raw = $6,
         jenis_kanonik = $6,
         tanggal = $7,
         nama_donatur = $8,
         nominal = $9,
         lk = $10,
         catatan = $11,
         status = $12,
         updated_at = NOW()
     WHERE trx_hash = $1
     RETURNING *`,
    [
      trxHash,
      nextLazId,
      nextKodeWilayah,
      nextKodeMitra,
      norm.program_id,
      norm.jenis_kanonik,
      nextTanggal,
      nextDonatur,
      nextNominal,
      nextLk,
      nextCatatan,
      nextStatus,
    ]
  );
  if (rows.length === 0) return null;
  const r = rows[0];
  return {
    trx_hash: String(r.trx_hash),
    laz_id: String(r.laz_id),
    periode_id: String(r.periode_id),
    kode_wilayah: String(r.kode_wilayah),
    kode_mitra_raw: String(r.kode_mitra_raw || ""),
    program_id: String(r.program_id),
    jenis_raw: String(r.jenis_kanonik || r.jenis_raw),
    tanggal: String(r.tanggal).slice(0, 10),
    nama_donatur: String(r.nama_donatur || "Hamba Allah"),
    nominal: Number(r.nominal || 0),
    lk: String(r.lk || ""),
    catatan: String(r.catatan || ""),
    sumber_data: r.sumber_data as Transaksi["sumber_data"],
    status: r.status as Transaksi["status"],
    created_at: r.created_at instanceof Date ? r.created_at.toISOString() : String(r.created_at),
  };
}

export async function deleteSpecialTransaction(
  pool: Pool,
  trxHash: string
): Promise<boolean> {
  await ensureKitadutaSpecialTables(pool);
  const res = await pool.query(
    `DELETE FROM transaksi_khusus WHERE trx_hash = $1`,
    [trxHash]
  );
  return (res.rowCount || 0) > 0;
}
