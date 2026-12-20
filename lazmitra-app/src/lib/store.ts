import fs from "fs";
import path from "path";
import { createClient } from "@supabase/supabase-js";
import type { Pool } from "pg";
import {
  DEFAULT_LAZ,
  DEFAULT_LINKS,
  DEFAULT_PERIODE,
  DEFAULT_PROGRAMS,
  SAMPLE_TRANSACTIONS,
} from "./defaults";
import { DEFAULT_DOMAIN, getDisplayInitials, getDisplayLabel } from "./format";
import { getPgPool, isPostgresConfigured } from "./pg";
import { getKitadutaPool, loadKitadutaPrograms, loadKitadutaTargetKhusus } from "./kitaduta-pg";
import {
  ClickLog,
  DatabaseState,
  Kelas,
  LazConfig,
  LazId,
  LinkProgramLaz,
  Periode,
  Program,
  Relawan,
  Transaksi,
} from "./types";

const DATA_DIR = path.join(process.cwd(), "data");
const DB_PATH = path.join(DATA_DIR, "db.json");
const SEED_PATH = path.join(DATA_DIR, "seed_relawan.json");
const SCHEMA_PATH = path.join(process.cwd(), "supabase", "schema.sql");

export type StorageMode = "POSTGRES_LOCAL" | "SUPABASE" | "LOCAL_DEMO";

export function isSupabaseConfigured(): boolean {
  return Boolean(
    process.env.NEXT_PUBLIC_SUPABASE_URL &&
      process.env.SUPABASE_SERVICE_ROLE_KEY
  );
}

export function getStorageMode(): StorageMode {
  if (isPostgresConfigured()) return "POSTGRES_LOCAL";
  if (isSupabaseConfigured()) return "SUPABASE";
  return "LOCAL_DEMO";
}

export function getSupabaseAdmin() {
  if (!isSupabaseConfigured()) return null;
  return createClient(
    process.env.NEXT_PUBLIC_SUPABASE_URL!,
    process.env.SUPABASE_SERVICE_ROLE_KEY!,
    { auth: { persistSession: false } }
  );
}

function toIsoDate(val: unknown): string {
  if (!val) return "";
  if (val instanceof Date) return val.toISOString().slice(0, 10);
  const s = String(val);
  return s.length >= 10 ? s.slice(0, 10) : s;
}

function toIsoTimestamp(val: unknown): string {
  if (!val) return new Date().toISOString();
  if (val instanceof Date) return val.toISOString();
  return String(val);
}

function mapKitaDutaSyncStatus(
  val: unknown
): Transaksi["kitaduta_sync_status"] {
  const s = String(val || "").toUpperCase();
  if (s === "SYNCED" || s === "FAILED" || s === "SKIPPED" || s === "PENDING") {
    return s;
  }
  return null;
}

function buildInitialState(): DatabaseState {
  let relawan: Relawan[] = [];
  let kelas: Kelas[] = [];

  if (fs.existsSync(SEED_PATH)) {
    const raw = JSON.parse(fs.readFileSync(SEED_PATH, "utf-8"));
    relawan = raw.relawan || [];
    kelas = raw.kelas || [];
  }

  return {
    active_periode_id: "RAMADHAN_1448H",
    site_domain: DEFAULT_DOMAIN,
    target_user_nominal: 10000000,
    laz: DEFAULT_LAZ,
    periode: DEFAULT_PERIODE,
    kelas,
    relawan,
    program: DEFAULT_PROGRAMS,
    links: DEFAULT_LINKS,
    transaksi: SAMPLE_TRANSACTIONS,
    clicks: [
      {
        id: "clk_1",
        kode_wilayah: "BNTN48",
        laz_id: "HARFA",
        program_id: "maal",
        channel: "wa",
        created_at: "2027-02-12T08:10:00Z",
      },
      {
        id: "clk_2",
        kode_wilayah: "BNTN48",
        laz_id: "HARFA",
        program_id: "fitrah",
        channel: "ig",
        created_at: "2027-02-14T10:12:00Z",
      },
      {
        id: "clk_3",
        kode_wilayah: "relawan_wilayahbanten1",
        laz_id: "RUMAHZAKAT",
        program_id: "dunia_islam",
        channel: "wa",
        created_at: "2027-02-13T13:55:00Z",
      },
      {
        id: "clk_4",
        kode_wilayah: "Banten_009",
        laz_id: "IZI",
        program_id: "sedekah",
        channel: "bio",
        created_at: "2027-02-14T18:50:00Z",
      },
      {
        id: "clk_5",
        kode_wilayah: "BTWL10045",
        laz_id: "YAKESMA",
        program_id: "infak_terikat",
        channel: "wa",
        created_at: "2027-02-15T07:40:00Z",
      },
    ],
  };
}

function upgradeLazListIfNeeded(lazList: LazConfig[]): {
  laz: LazConfig[];
  changed: boolean;
} {
  let changed = false;
  const defaultMap = new Map(DEFAULT_LAZ.map((d) => [d.laz_id, d]));
  const existingMap = new Map<string, LazConfig>();

  for (const item of lazList) {
    const def = defaultMap.get(item.laz_id);
    if (!item.kode && def) {
      existingMap.set(item.laz_id, {
        ...item,
        kode: def.kode,
        singkatan: def.singkatan,
        urutan: item.urutan ?? def.urutan,
      });
      changed = true;
    } else {
      existingMap.set(item.laz_id, item);
    }
  }

  // Jika data masih versi 4 LAZ lama (belum ada kode sama sekali), tambahkan 3 lembaga mitra baru (ADARA, SPM, MDR)
  if (changed) {
    for (const def of DEFAULT_LAZ) {
      if (!existingMap.has(def.laz_id)) {
        existingMap.set(def.laz_id, def);
      }
    }
  }

  const merged = Array.from(existingMap.values()).sort(
    (a, b) => (a.urutan ?? 99) - (b.urutan ?? 99)
  );
  return { laz: merged, changed };
}

function readLocalJsonDb(): DatabaseState {
  if (!fs.existsSync(DB_PATH)) {
    const initial = buildInitialState();
    saveLocalJsonDb(initial);
    return initial;
  }
  try {
    const raw = fs.readFileSync(DB_PATH, "utf-8");
    const parsed = JSON.parse(raw) as DatabaseState;
    const { laz, changed } = upgradeLazListIfNeeded(parsed.laz || []);
    if (changed) {
      parsed.laz = laz;
      saveLocalJsonDb(parsed);
    }
    return parsed;
  } catch {
    const initial = buildInitialState();
    saveLocalJsonDb(initial);
    return initial;
  }
}

function saveLocalJsonDb(state: DatabaseState): void {
  if (!fs.existsSync(DATA_DIR)) {
    fs.mkdirSync(DATA_DIR, { recursive: true });
  }
  fs.writeFileSync(DB_PATH, JSON.stringify(state, null, 2), "utf-8");
}

// ==================== POSTGRESQL INITIALIZATION & SEEDING ====================

let pgInitPromise: Promise<void> | null = null;
const ensuredProgramIds = new Set<string>();

/**
 * Memastikan program_id (termasuk program kanonik KitaDuta seperti zakat_fitrah
 * dan program custom seperti wakaf_tunai) selalu terdaftar di tabel `program` lokal
 * agar foreign key `transaksi_program_id_fkey`, `click_log`, dan `link_program_laz`
 * tidak pernah gagal.
 */
async function ensureProgramExistsInPg(
  pool: Pool,
  programId: string,
  meta?: {
    nama?: string;
    deskripsi?: string;
    ikon?: string;
    periode_id?: string;
    pct_mitra?: number;
    pct_wilayah?: number;
    urutan?: number;
  }
): Promise<void> {
  const id = String(programId || "").trim();
  if (!id || ensuredProgramIds.has(id)) return;

  const fallbackNama =
    String(meta?.nama || "").trim() ||
    id
      .split(/[_\s]+/)
      .filter(Boolean)
      .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
      .join(" ");

  const periodeId = String(meta?.periode_id || "RAMADHAN_1448H").trim() || "RAMADHAN_1448H";
  const pctMitra = typeof meta?.pct_mitra === "number" ? meta.pct_mitra : 0.2;
  const pctWilayah = typeof meta?.pct_wilayah === "number" ? meta.pct_wilayah : 0.8;
  const urutan = typeof meta?.urutan === "number" && meta.urutan > 0 ? meta.urutan : 99;

  await pool.query(
    `INSERT INTO program (
       program_id, periode_id, nama, deskripsi, ikon, template_wa, template_ig,
       pct_mitra, pct_wilayah, hanya_ramadhan, aktif, urutan
     )
     VALUES ($1, $2, $3, $4, $5, '', '', $6, $7, FALSE, TRUE, $8)
     ON CONFLICT (program_id) DO NOTHING`,
    [
      id,
      periodeId,
      fallbackNama,
      String(meta?.deskripsi || `Program ${fallbackNama}`),
      String(meta?.ikon || "heart"),
      pctMitra,
      pctWilayah,
      urutan,
    ]
  );
  ensuredProgramIds.add(id);
}

async function ensurePgReady(pool: Pool): Promise<void> {
  if (!pgInitPromise) {
    pgInitPromise = (async () => {
      if (fs.existsSync(SCHEMA_PATH)) {
        const sql = fs.readFileSync(SCHEMA_PATH, "utf-8");
        await pool.query(sql);
      }
      const { rows } = await pool.query<{ cnt: string }>(
        "SELECT COUNT(*)::text AS cnt FROM laz"
      );
      if (Number(rows[0]?.cnt || 0) === 0) {
        const seed = readLocalJsonDb();
        await seedPostgresFromState(pool, seed);
      }
    })().catch((err) => {
      pgInitPromise = null;
      throw err;
    });
  }
  return pgInitPromise;
}

export async function seedPostgresFromState(
  pool: Pool,
  state: DatabaseState
): Promise<void> {
  const client = await pool.connect();
  try {
    await client.query("BEGIN");

    await client.query(
      `INSERT INTO app_config (key, value)
       VALUES ('active_periode_id', $1), ('site_domain', $2), ('target_user_nominal', $3)
       ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`,
      [
        state.active_periode_id || "RAMADHAN_1448H",
        state.site_domain || DEFAULT_DOMAIN,
        String(state.target_user_nominal || 10000000),
      ]
    );

    for (const [idx, l] of state.laz.entries()) {
      await client.query(
        `INSERT INTO laz (laz_id, kode, nama, singkatan, platform_nama, warna_hex, badge_bg, badge_text, url_dashboard, contoh_kode, catatan_teknis, aktif, hitung_target_user, hitung_hak_salur, urutan)
         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
         ON CONFLICT (laz_id) DO UPDATE SET
           kode = EXCLUDED.kode,
           nama = EXCLUDED.nama,
           singkatan = EXCLUDED.singkatan,
           platform_nama = EXCLUDED.platform_nama,
           warna_hex = EXCLUDED.warna_hex,
           badge_bg = EXCLUDED.badge_bg,
           badge_text = EXCLUDED.badge_text,
           url_dashboard = EXCLUDED.url_dashboard,
           contoh_kode = EXCLUDED.contoh_kode,
           catatan_teknis = EXCLUDED.catatan_teknis,
           aktif = EXCLUDED.aktif,
           hitung_target_user = EXCLUDED.hitung_target_user,
           hitung_hak_salur = EXCLUDED.hitung_hak_salur,
           urutan = EXCLUDED.urutan`,
        [
          l.laz_id,
          l.kode || "",
          l.nama,
          l.singkatan,
          l.platform_nama || "",
          l.warna_hex || "#059669",
          l.badge_bg || "bg-slate-50 border-slate-200",
          l.badge_text || "text-slate-800",
          l.url_dashboard || "",
          l.contoh_kode || "",
          l.catatan_teknis || "",
          l.aktif ?? true,
          l.hitung_target_user ?? true,
          l.hitung_hak_salur ?? l.kode?.startsWith("LAZ"),
          l.urutan ?? idx + 1,
        ]
      );
    }

    for (const p of state.periode) {
      await client.query(
        `INSERT INTO periode (periode_id, nama, deskripsi, tgl_mulai, tgl_selesai, aktif, urutan)
         VALUES ($1,$2,$3,$4,$5,$6,$7)
         ON CONFLICT (periode_id) DO NOTHING`,
        [p.periode_id, p.nama, p.deskripsi, p.tgl_mulai, p.tgl_selesai, p.aktif, p.urutan]
      );
    }

    for (const k of state.kelas) {
      await client.query(
        `INSERT INTO kelas (kelas, jumlah_siswa, target_per_siswa)
         VALUES ($1,$2,$3)
         ON CONFLICT (kelas) DO NOTHING`,
        [k.kelas, k.jumlah_siswa, k.target_per_siswa]
      );
    }

    for (const r of state.relawan) {
      await client.query(
        `INSERT INTO anggota_wilayah (
           kode_wilayah, kelas, inisial, nama, display_name, slug, pin, laz_id,
           kode_mitra, auth_user, auth_pass, affiliate_links, kode_unik, no_wa,
           group_name, is_ketua, aktif
         )
         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
         ON CONFLICT (kode_wilayah) DO NOTHING`,
        [
          r.kode_wilayah,
          r.kelas || null,
          r.inisial || "",
          r.nama,
          r.display_name || null,
          r.slug,
          r.pin || "1448",
          r.laz_id || null,
          r.kode_mitra || "",
          r.auth_user || null,
          r.auth_pass || null,
          JSON.stringify(r.affiliate_links || {}),
          r.kode_unik || 0,
          r.no_wa || "",
          r.group_name || "",
          Boolean(r.is_ketua),
          r.aktif ?? true,
        ]
      );
    }

    for (const pr of state.program) {
      await client.query(
        `INSERT INTO program (
           program_id, periode_id, nama, deskripsi, ikon, template_wa, template_ig,
           pct_mitra, pct_wilayah, hanya_ramadhan, aktif, urutan
         )
         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
         ON CONFLICT (program_id) DO NOTHING`,
        [
          pr.program_id,
          pr.periode_id,
          pr.nama,
          pr.deskripsi,
          pr.ikon,
          pr.template_wa,
          pr.template_ig,
          pr.pct_mitra,
          pr.pct_wilayah,
          pr.hanya_ramadhan,
          pr.aktif,
          pr.urutan,
        ]
      );
    }

    for (const lk of state.links) {
      await client.query(
        `INSERT INTO link_program_laz (id, program_id, laz_id, url_template, catatan)
         VALUES ($1,$2,$3,$4,$5)
         ON CONFLICT (id) DO NOTHING`,
        [lk.id, lk.program_id, lk.laz_id, lk.url_template, lk.catatan || null]
      );
    }

    for (const t of state.transaksi) {
      await client.query(
        `INSERT INTO transaksi (
           trx_hash, laz_id, periode_id, kode_wilayah, kode_mitra_raw, program_id,
           jenis_raw, tanggal, nama_donatur, nominal, lk, catatan, sumber_data, status, created_at
         )
         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
         ON CONFLICT (trx_hash) DO NOTHING`,
        [
          t.trx_hash,
          t.laz_id,
          t.periode_id,
          t.kode_wilayah || null,
          t.kode_mitra_raw || "",
          t.program_id,
          t.jenis_raw || "",
          t.tanggal,
          t.nama_donatur,
          t.nominal,
          t.lk || "",
          t.catatan || "",
          t.sumber_data,
          t.status,
          t.created_at || new Date().toISOString(),
        ]
      );
    }

    for (const c of state.clicks) {
      await client.query(
        `INSERT INTO click_log (id, kode_wilayah, laz_id, program_id, channel, created_at)
         VALUES ($1,$2,$3,$4,$5,$6)
         ON CONFLICT (id) DO NOTHING`,
        [
          c.id,
          c.kode_wilayah || null,
          c.laz_id || null,
          c.program_id || null,
          c.channel || "web",
          c.created_at || new Date().toISOString(),
        ]
      );
    }

    await client.query("COMMIT");
  } catch (err) {
    await client.query("ROLLBACK");
    throw err;
  } finally {
    client.release();
  }
}

// ==================== ROW MAPPERS ====================

function mapLazRow(row: Record<string, unknown>): LazConfig {
  const kode = String(row.kode || "");
  return {
    laz_id: String(row.laz_id),
    kode,
    nama: String(row.nama || ""),
    singkatan: String(row.singkatan || ""),
    platform_nama: String(row.platform_nama || ""),
    warna_hex: String(row.warna_hex || "#059669"),
    badge_bg: String(row.badge_bg || "bg-slate-50 border-slate-200"),
    badge_text: String(row.badge_text || "text-slate-800"),
    url_dashboard: String(row.url_dashboard || ""),
    contoh_kode: String(row.contoh_kode || ""),
    catatan_teknis: String(row.catatan_teknis || ""),
    aktif: Boolean(row.aktif),
    hitung_target_user:
      row.hitung_target_user === undefined ? true : Boolean(row.hitung_target_user),
    hitung_hak_salur:
      row.hitung_hak_salur === undefined
        ? kode.toUpperCase().startsWith("LAZ")
        : Boolean(row.hitung_hak_salur),
    urutan: Number(row.urutan ?? 99),
  };
}

function mapRelawanRow(row: Record<string, unknown>): Relawan {
  return {
    kode_wilayah: String(row.kode_wilayah),
    kelas: String(row.kelas || ""),
    inisial: String(row.inisial || ""),
    nama: String(row.nama || ""),
    display_name: row.display_name ? String(row.display_name) : undefined,
    slug: String(row.slug || ""),
    pin: String(row.pin || "1448"),
    laz_id: row.laz_id ? String(row.laz_id) : "",
    kode_mitra: String(row.kode_mitra || ""),
    auth_user: row.auth_user ? String(row.auth_user) : undefined,
    auth_pass: row.auth_pass ? String(row.auth_pass) : undefined,
    affiliate_links:
      row.affiliate_links && typeof row.affiliate_links === "object"
        ? (row.affiliate_links as Record<string, string>)
        : undefined,
    kode_unik: Number(row.kode_unik || 0),
    no_wa: String(row.no_wa || ""),
    group_name: String(row.group_name || ""),
    daerah: String(row.daerah || "Wilayah Banten"),
    is_ketua: Boolean(row.is_ketua),
    aktif: Boolean(row.aktif),
  };
}

// ==================== CORE DATA ACCESS ====================

export async function getDb(): Promise<DatabaseState> {
  const pool = getPgPool();
  const kdPool = getKitadutaPool();
  if (!pool) {
    const localDb = readLocalJsonDb();
    if (kdPool) {
      try {
        localDb.program = await loadKitadutaPrograms(kdPool, localDb.active_periode_id);
      } catch {
        // keep local json fallback
      }
      try {
        const kdTarget = await loadKitadutaTargetKhusus(kdPool);
        if (kdTarget !== null) {
          localDb.target_user_nominal = kdTarget;
        }
      } catch {
        // keep local json fallback
      }
    }
    return localDb;
  }

  await ensurePgReady(pool);

  const [
    cfgRes,
    lazRes,
    periodeRes,
    kelasRes,
    relawanRes,
    programRes,
    linksRes,
    trxRes,
    clicksRes,
  ] = await Promise.all([
    pool.query("SELECT key, value FROM app_config"),
    pool.query("SELECT * FROM laz ORDER BY urutan ASC, kode ASC, laz_id ASC"),
    pool.query("SELECT * FROM periode ORDER BY urutan ASC"),
    pool.query("SELECT * FROM kelas ORDER BY kelas ASC"),
    pool.query("SELECT * FROM anggota_wilayah ORDER BY kode_wilayah ASC"),
    pool.query("SELECT * FROM program ORDER BY urutan ASC"),
    pool.query("SELECT * FROM link_program_laz ORDER BY id ASC"),
    pool.query("SELECT * FROM transaksi ORDER BY tanggal DESC, created_at DESC"),
    pool.query("SELECT * FROM click_log ORDER BY created_at DESC LIMIT 5000"),
  ]);

  const cfgMap = new Map(
    cfgRes.rows.map((r: { key: string; value: string }) => [r.key, r.value])
  );

  const periode: Periode[] = periodeRes.rows.map((r) => ({
    periode_id: String(r.periode_id),
    nama: String(r.nama),
    deskripsi: String(r.deskripsi || ""),
    tgl_mulai: toIsoDate(r.tgl_mulai),
    tgl_selesai: toIsoDate(r.tgl_selesai),
    aktif: Boolean(r.aktif),
    urutan: Number(r.urutan || 1),
  }));

  const kelas: Kelas[] = kelasRes.rows.map((r) => ({
    kelas: String(r.kelas),
    jumlah_siswa: Number(r.jumlah_siswa || 0),
    target_per_siswa: Number(r.target_per_siswa || 7500000),
  }));

  const program: Program[] = programRes.rows.map((r) => ({
    program_id: String(r.program_id),
    periode_id: String(r.periode_id || "RAMADHAN_1448H"),
    nama: String(r.nama),
    deskripsi: String(r.deskripsi || ""),
    ikon: String(r.ikon || "heart"),
    template_wa: String(r.template_wa || ""),
    template_ig: String(r.template_ig || ""),
    pct_mitra: Number(r.pct_mitra ?? 0.25),
    pct_wilayah: Number(r.pct_wilayah ?? 0.75),
    hanya_ramadhan: Boolean(r.hanya_ramadhan),
    aktif: Boolean(r.aktif),
    urutan: Number(r.urutan || 1),
  }));

  const links: LinkProgramLaz[] = linksRes.rows.map((r) => ({
    id: String(r.id),
    program_id: String(r.program_id),
    laz_id: String(r.laz_id),
    url_template: String(r.url_template || ""),
    catatan: r.catatan ? String(r.catatan) : undefined,
  }));

  const transaksi: Transaksi[] = trxRes.rows.map((r) => ({
    trx_hash: String(r.trx_hash),
    laz_id: String(r.laz_id),
    periode_id: String(r.periode_id),
    kode_wilayah: r.kode_wilayah ? String(r.kode_wilayah) : null,
    kode_mitra_raw: String(r.kode_mitra_raw || ""),
    program_id: String(r.program_id),
    jenis_raw: String(r.jenis_raw || ""),
    tanggal: toIsoDate(r.tanggal),
    nama_donatur: String(r.nama_donatur || ""),
    nominal: Number(r.nominal || 0),
    lk: String(r.lk || ""),
    daerah: String(r.daerah || "Wilayah Banten"),
    catatan: String(r.catatan || ""),
    sumber_data: r.sumber_data as Transaksi["sumber_data"],
    status: r.status as Transaksi["status"],
    created_at: toIsoTimestamp(r.created_at),
    kitaduta_sync_status: mapKitaDutaSyncStatus(r.kitaduta_sync_status),
    kitaduta_sync_target: r.kitaduta_sync_target
      ? String(r.kitaduta_sync_target)
      : null,
    kitaduta_sync_ref: r.kitaduta_sync_ref ? String(r.kitaduta_sync_ref) : null,
    kitaduta_sync_error: r.kitaduta_sync_error
      ? String(r.kitaduta_sync_error)
      : null,
    kitaduta_synced_at: r.kitaduta_synced_at
      ? toIsoTimestamp(r.kitaduta_synced_at)
      : null,
  }));

  const clicks: ClickLog[] = clicksRes.rows.map((r) => ({
    id: String(r.id),
    kode_wilayah: String(r.kode_wilayah || ""),
    laz_id: String(r.laz_id || ""),
    program_id: String(r.program_id || ""),
    channel: String(r.channel || "web"),
    created_at: toIsoTimestamp(r.created_at),
  }));

  let finalProgram = program;
  let finalTargetUserNominal = Number(cfgMap.get("target_user_nominal") || 10000000);
  if (kdPool) {
    try {
      finalProgram = await loadKitadutaPrograms(
        kdPool,
        cfgMap.get("active_periode_id") || "RAMADHAN_1448H"
      );
      for (const p of finalProgram) {
        await ensureProgramExistsInPg(pool, p.program_id, {
          nama: p.nama,
          deskripsi: p.deskripsi,
          ikon: p.ikon,
          periode_id: p.periode_id,
          pct_mitra: p.pct_mitra,
          pct_wilayah: p.pct_wilayah,
          urutan: p.urutan,
        });
      }
    } catch {
      // keep pg program fallback
    }
    try {
      const kdTarget = await loadKitadutaTargetKhusus(kdPool);
      if (kdTarget !== null) {
        finalTargetUserNominal = kdTarget;
      }
    } catch {
      // keep pg config fallback
    }
  }

  return {
    active_periode_id: cfgMap.get("active_periode_id") || "RAMADHAN_1448H",
    site_domain: cfgMap.get("site_domain") || DEFAULT_DOMAIN,
    target_user_nominal: finalTargetUserNominal,
    laz: lazRes.rows.map(mapLazRow),
    periode,
    kelas,
    relawan: relawanRes.rows.map(mapRelawanRow),
    program: finalProgram,
    links,
    transaksi,
    clicks,
  };
}

export async function saveDb(state: DatabaseState): Promise<void> {
  saveLocalJsonDb(state);
}

export function sanitizeRelawanForClient(r: Relawan): Relawan {
  const { auth_pass, ...rest } = r;
  const label = getDisplayLabel(r);
  return {
    ...rest,
    nama: label,
    inisial: getDisplayInitials(r),
    has_auth: Boolean(r.auth_user && auth_pass),
  };
}

export function sanitizeDbForClient(db: DatabaseState): DatabaseState {
  return {
    ...db,
    relawan: db.relawan.map(sanitizeRelawanForClient),
  };
}

// ==================== CRUD LEMBAGA MITRA (LAZ / LK / LM) ====================

export async function listLaz(): Promise<LazConfig[]> {
  const db = await getDb();
  return db.laz;
}

export async function createLaz(
  input: Partial<LazConfig>
): Promise<{ ok: boolean; status?: number; error?: string; laz?: LazConfig }> {
  const kode = String(input.kode || "").trim().toUpperCase();
  const singkatan = String(input.singkatan || "").trim().toUpperCase();
  const nama = String(input.nama || singkatan || "").trim();
  const rawId = String(input.laz_id || singkatan || kode)
    .trim()
    .toUpperCase()
    .replace(/[^A-Z0-9_]/g, "");

  if (!rawId || !kode || !nama || !singkatan) {
    return {
      ok: false,
      status: 400,
      error: "ID, Kode (cth: LAZ-01 / LK-01), Singkatan, dan Nama Lembaga Mitra wajib diisi.",
    };
  }

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    const dup = await pool.query(
      "SELECT laz_id, kode FROM laz WHERE UPPER(laz_id) = $1 OR UPPER(kode) = $2 LIMIT 1",
      [rawId, kode]
    );
    if (dup.rows.length > 0) {
      return {
        ok: false,
        status: 409,
        error: `Lembaga Mitra dengan ID "${rawId}" atau Kode "${kode}" sudah terdaftar.`,
      };
    }

    const maxUrutanRes = await pool.query<{ m: number }>(
      "SELECT COALESCE(MAX(urutan), 0)::int AS m FROM laz"
    );
    const nextUrutan =
      typeof input.urutan === "number" && input.urutan > 0
        ? input.urutan
        : Number(maxUrutanRes.rows[0]?.m || 0) + 1;

    const defaultHakSalur = kode.startsWith("LAZ");
    const { rows } = await pool.query(
      `INSERT INTO laz (
         laz_id, kode, nama, singkatan, platform_nama, warna_hex,
         badge_bg, badge_text, url_dashboard, contoh_kode, catatan_teknis,
         aktif, hitung_target_user, hitung_hak_salur, urutan
       )
       VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
       RETURNING *`,
      [
        rawId,
        kode,
        nama,
        singkatan,
        String(input.platform_nama || "").trim(),
        String(input.warna_hex || "#059669").trim(),
        String(input.badge_bg || "bg-emerald-50 border-emerald-200").trim(),
        String(input.badge_text || "text-emerald-800").trim(),
        String(input.url_dashboard || "").trim(),
        String(input.contoh_kode || kode).trim(),
        String(input.catatan_teknis || "").trim(),
        input.aktif ?? true,
        input.hitung_target_user ?? true,
        input.hitung_hak_salur ?? defaultHakSalur,
        nextUrutan,
      ]
    );
    return { ok: true, laz: mapLazRow(rows[0]) };
  }

  // Fallback JSON
  const db = readLocalJsonDb();
  if (
    db.laz.some(
      (l) => l.laz_id.toUpperCase() === rawId || l.kode.toUpperCase() === kode
    )
  ) {
    return {
      ok: false,
      status: 409,
      error: `Lembaga Mitra dengan ID "${rawId}" atau Kode "${kode}" sudah terdaftar.`,
    };
  }
  const maxUrutan = db.laz.reduce((m, l) => Math.max(m, l.urutan ?? 0), 0);
  const created: LazConfig = {
    laz_id: rawId,
    kode,
    nama,
    singkatan,
    platform_nama: String(input.platform_nama || "").trim(),
    warna_hex: String(input.warna_hex || "#059669").trim(),
    badge_bg: String(input.badge_bg || "bg-emerald-50 border-emerald-200").trim(),
    badge_text: String(input.badge_text || "text-emerald-800").trim(),
    url_dashboard: String(input.url_dashboard || "").trim(),
    contoh_kode: String(input.contoh_kode || kode).trim(),
    catatan_teknis: String(input.catatan_teknis || "").trim(),
    aktif: input.aktif ?? true,
    hitung_target_user: input.hitung_target_user ?? true,
    hitung_hak_salur: input.hitung_hak_salur ?? kode.startsWith("LAZ"),
    urutan:
      typeof input.urutan === "number" && input.urutan > 0
        ? input.urutan
        : maxUrutan + 1,
  };
  db.laz.push(created);
  saveLocalJsonDb(db);
  return { ok: true, laz: created };
}

export async function updateLaz(
  lazId: string,
  patch: Partial<LazConfig>
): Promise<{ ok: boolean; status?: number; error?: string; laz?: LazConfig }> {
  const id = lazId.trim();
  if (!id) {
    return { ok: false, status: 400, error: "laz_id wajib diisi." };
  }

  const nextKode =
    typeof patch.kode === "string" ? patch.kode.trim().toUpperCase() : undefined;
  const nextSingkatan =
    typeof patch.singkatan === "string"
      ? patch.singkatan.trim().toUpperCase()
      : undefined;

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    const existingRes = await pool.query("SELECT * FROM laz WHERE laz_id = $1", [
      id,
    ]);
    if (existingRes.rows.length === 0) {
      return {
        ok: false,
        status: 404,
        error: "Lembaga Mitra tidak ditemukan.",
      };
    }
    const curr = mapLazRow(existingRes.rows[0]);

    if (nextKode && nextKode !== curr.kode.toUpperCase()) {
      const dup = await pool.query(
        "SELECT laz_id FROM laz WHERE UPPER(kode) = $1 AND laz_id <> $2 LIMIT 1",
        [nextKode, id]
      );
      if (dup.rows.length > 0) {
        return {
          ok: false,
          status: 409,
          error: `Kode "${nextKode}" sudah digunakan oleh Lembaga Mitra lain.`,
        };
      }
    }

    const updated: LazConfig = {
      ...curr,
      kode: nextKode ?? curr.kode,
      nama:
        typeof patch.nama === "string" ? patch.nama.trim() || curr.nama : curr.nama,
      singkatan: nextSingkatan ?? curr.singkatan,
      platform_nama:
        typeof patch.platform_nama === "string"
          ? patch.platform_nama.trim()
          : curr.platform_nama,
      warna_hex:
        typeof patch.warna_hex === "string"
          ? patch.warna_hex.trim() || curr.warna_hex
          : curr.warna_hex,
      badge_bg:
        typeof patch.badge_bg === "string" ? patch.badge_bg.trim() : curr.badge_bg,
      badge_text:
        typeof patch.badge_text === "string"
          ? patch.badge_text.trim()
          : curr.badge_text,
      url_dashboard:
        typeof patch.url_dashboard === "string"
          ? patch.url_dashboard.trim()
          : curr.url_dashboard,
      contoh_kode:
        typeof patch.contoh_kode === "string"
          ? patch.contoh_kode.trim()
          : curr.contoh_kode,
      catatan_teknis:
        typeof patch.catatan_teknis === "string"
          ? patch.catatan_teknis.trim()
          : curr.catatan_teknis,
      aktif: typeof patch.aktif === "boolean" ? patch.aktif : curr.aktif,
      hitung_target_user:
        typeof patch.hitung_target_user === "boolean"
          ? patch.hitung_target_user
          : curr.hitung_target_user ?? true,
      hitung_hak_salur:
        typeof patch.hitung_hak_salur === "boolean"
          ? patch.hitung_hak_salur
          : curr.hitung_hak_salur ?? curr.kode.startsWith("LAZ"),
      urutan:
        typeof patch.urutan === "number" && !Number.isNaN(patch.urutan)
          ? patch.urutan
          : curr.urutan ?? 99,
    };

    const { rows } = await pool.query(
      `UPDATE laz SET
         kode = $2, nama = $3, singkatan = $4, platform_nama = $5,
         warna_hex = $6, badge_bg = $7, badge_text = $8, url_dashboard = $9,
         contoh_kode = $10, catatan_teknis = $11, aktif = $12,
         hitung_target_user = $13, hitung_hak_salur = $14, urutan = $15
       WHERE laz_id = $1
       RETURNING *`,
      [
        id,
        updated.kode,
        updated.nama,
        updated.singkatan,
        updated.platform_nama,
        updated.warna_hex,
        updated.badge_bg,
        updated.badge_text,
        updated.url_dashboard,
        updated.contoh_kode,
        updated.catatan_teknis,
        updated.aktif,
        updated.hitung_target_user,
        updated.hitung_hak_salur,
        updated.urutan,
      ]
    );
    return { ok: true, laz: mapLazRow(rows[0]) };
  }

  // Fallback JSON
  const db = readLocalJsonDb();
  const idx = db.laz.findIndex((l) => l.laz_id === id);
  if (idx < 0) {
    return { ok: false, status: 404, error: "Lembaga Mitra tidak ditemukan." };
  }
  if (
    nextKode &&
    db.laz.some((l) => l.laz_id !== id && l.kode.toUpperCase() === nextKode)
  ) {
    return {
      ok: false,
      status: 409,
      error: `Kode "${nextKode}" sudah digunakan oleh Lembaga Mitra lain.`,
    };
  }
  db.laz[idx] = {
    ...db.laz[idx],
    ...patch,
    laz_id: id,
    kode: nextKode ?? db.laz[idx].kode,
    singkatan: nextSingkatan ?? db.laz[idx].singkatan,
  };
  saveLocalJsonDb(db);
  return { ok: true, laz: db.laz[idx] };
}

export async function deleteLaz(
  lazId: string
): Promise<{ ok: boolean; status?: number; error?: string }> {
  const id = lazId.trim();
  if (!id) {
    return { ok: false, status: 400, error: "laz_id wajib diisi." };
  }

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    const [relRes, trxRes] = await Promise.all([
      pool.query<{ cnt: string }>(
        "SELECT COUNT(*)::text AS cnt FROM anggota_wilayah WHERE laz_id = $1",
        [id]
      ),
      pool.query<{ cnt: string }>(
        "SELECT COUNT(*)::text AS cnt FROM transaksi WHERE laz_id = $1",
        [id]
      ),
    ]);
    const relCount = Number(relRes.rows[0]?.cnt || 0);
    const trxCount = Number(trxRes.rows[0]?.cnt || 0);
    if (relCount > 0 || trxCount > 0) {
      return {
        ok: false,
        status: 409,
        error: `Tidak dapat menghapus "${id}" karena masih terkait dengan ${relCount} anggota dan ${trxCount} transaksi. Nonaktifkan saja atau pindahkan datanya terlebih dahulu.`,
      };
    }

    const del = await pool.query("DELETE FROM laz WHERE laz_id = $1", [id]);
    if ((del.rowCount || 0) === 0) {
      return {
        ok: false,
        status: 404,
        error: "Lembaga Mitra tidak ditemukan.",
      };
    }
    return { ok: true };
  }

  // Fallback JSON
  const db = readLocalJsonDb();
  const relCount = db.relawan.filter((r) => r.laz_id === id).length;
  const trxCount = db.transaksi.filter((t) => t.laz_id === id).length;
  if (relCount > 0 || trxCount > 0) {
    return {
      ok: false,
      status: 409,
      error: `Tidak dapat menghapus "${id}" karena masih terkait dengan ${relCount} anggota dan ${trxCount} transaksi. Nonaktifkan saja atau pindahkan datanya terlebih dahulu.`,
    };
  }
  const before = db.laz.length;
  db.laz = db.laz.filter((l) => l.laz_id !== id);
  if (db.laz.length === before) {
    return { ok: false, status: 404, error: "Lembaga Mitra tidak ditemukan." };
  }
  db.links = db.links.filter((l) => l.laz_id !== id);
  saveLocalJsonDb(db);
  return { ok: true };
}

// ==================== RELAWAN, CLICKS, PROGRAMS, TRANSAKSI ====================

export async function getRelawanBySlug(slug: string): Promise<Relawan | null> {
  const s = slug.trim().toLowerCase();
  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    const { rows } = await pool.query(
      `SELECT * FROM anggota_wilayah
       WHERE LOWER(slug) = $1
          OR LOWER(kode_wilayah) = $1
          OR LOWER(COALESCE(kode_mitra, '')) = $1
          OR LOWER(COALESCE(auth_user, '')) = $1
       LIMIT 1`,
      [s]
    );
    return rows.length > 0 ? mapRelawanRow(rows[0]) : null;
  }

  const db = readLocalJsonDb();
  return (
    db.relawan.find(
      (r) =>
        r.slug.toLowerCase() === s ||
        r.kode_wilayah.toLowerCase() === s ||
        r.kode_mitra.toLowerCase() === s ||
        (r.auth_user || "").toLowerCase() === s
    ) || null
  );
}

export async function updateRelawanDisplayName(
  slugOrKode: string,
  username: string,
  password: string,
  displayName: string
): Promise<{ ok: boolean; status?: number; error?: string; relawan?: Relawan }> {
  const target = await getRelawanBySlug(slugOrKode);
  if (!target) {
    return { ok: false, status: 404, error: "Akun relawan tidak ditemukan." };
  }
  const expectedUser = (target.auth_user || "").trim();
  const expectedPass = (target.auth_pass || "").trim();
  if (!expectedUser || !expectedPass) {
    return {
      ok: false,
      status: 403,
      error: "Akun ini belum memiliki User & Pass di file FILLED. Hubungi admin.",
    };
  }
  if (
    username.trim().toLowerCase() !== expectedUser.toLowerCase() ||
    password.trim() !== expectedPass
  ) {
    return {
      ok: false,
      status: 401,
      error: "Username atau Password tidak sesuai dengan kolom KODE pada file FILLED.",
    };
  }

  const cleanName = displayName.trim();
  const fallbackCode = expectedUser || target.kode_mitra || target.kode_wilayah;
  const updated: Relawan = {
    ...target,
    display_name: cleanName,
    nama: cleanName || fallbackCode,
    inisial: getDisplayInitials({ ...target, display_name: cleanName }),
  };

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    await pool.query(
      `UPDATE anggota_wilayah
       SET display_name = $2, nama = $3, inisial = $4, updated_at = NOW()
       WHERE kode_wilayah = $1`,
      [target.kode_wilayah, updated.display_name, updated.nama, updated.inisial]
    );
    return { ok: true, relawan: sanitizeRelawanForClient(updated) };
  }

  const db = readLocalJsonDb();
  const idx = db.relawan.findIndex((r) => r.kode_wilayah === target.kode_wilayah);
  if (idx >= 0) {
    db.relawan[idx] = updated;
    saveLocalJsonDb(db);
  }
  return { ok: true, relawan: sanitizeRelawanForClient(updated) };
}

export async function recordClick(
  kodeWilayah: string,
  lazId: LazId,
  programId: string,
  channel = "web"
): Promise<ClickLog> {
  const item: ClickLog = {
    id: `clk_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`,
    kode_wilayah: kodeWilayah,
    laz_id: lazId,
    program_id: programId,
    channel,
    created_at: new Date().toISOString(),
  };

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    if (item.program_id) {
      await ensureProgramExistsInPg(pool, item.program_id);
    }
    await pool.query(
      `INSERT INTO click_log (id, kode_wilayah, laz_id, program_id, channel, created_at)
       VALUES ($1,$2,$3,$4,$5,$6)`,
      [
        item.id,
        item.kode_wilayah || null,
        item.laz_id || null,
        item.program_id || null,
        item.channel,
        item.created_at,
      ]
    );
    return item;
  }

  const db = readLocalJsonDb();
  db.clicks.unshift(item);
  if (db.clicks.length > 5000) db.clicks = db.clicks.slice(0, 5000);
  saveLocalJsonDb(db);
  return item;
}

export async function upsertRelawan(
  kodeWilayah: string,
  patch: Partial<Relawan>
): Promise<Relawan | null> {
  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    const existing = await pool.query(
      "SELECT * FROM anggota_wilayah WHERE kode_wilayah = $1",
      [kodeWilayah]
    );
    if (existing.rows.length === 0) return null;
    const curr = mapRelawanRow(existing.rows[0]);
    const next: Relawan = { ...curr, ...patch };
    const { rows } = await pool.query(
      `UPDATE anggota_wilayah
       SET laz_id = $2, kode_mitra = $3, kode_unik = $4, no_wa = $5, updated_at = NOW()
       WHERE kode_wilayah = $1
       RETURNING *`,
      [
        kodeWilayah,
        next.laz_id || null,
        next.kode_mitra || "",
        next.kode_unik || 0,
        next.no_wa || "",
      ]
    );
    return mapRelawanRow(rows[0]);
  }

  const db = readLocalJsonDb();
  const idx = db.relawan.findIndex((r) => r.kode_wilayah === kodeWilayah);
  if (idx < 0) return null;
  db.relawan[idx] = { ...db.relawan[idx], ...patch };
  saveLocalJsonDb(db);
  return db.relawan[idx];
}

export async function updateProgramConfig(
  programId: string,
  patch: Partial<Program>
): Promise<Program | null> {
  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    const existing = await pool.query(
      "SELECT * FROM program WHERE program_id = $1",
      [programId]
    );
    if (existing.rows.length === 0) return null;
    const curr = existing.rows[0];
    const nextAktif =
      typeof patch.aktif === "boolean" ? patch.aktif : Boolean(curr.aktif);
    const nextNama =
      typeof patch.nama === "string" ? patch.nama : String(curr.nama);
    const nextDesk =
      typeof patch.deskripsi === "string"
        ? patch.deskripsi
        : String(curr.deskripsi || "");
    const nextWa =
      typeof patch.template_wa === "string"
        ? patch.template_wa
        : String(curr.template_wa || "");
    const nextIg =
      typeof patch.template_ig === "string"
        ? patch.template_ig
        : String(curr.template_ig || "");

    const { rows } = await pool.query(
      `UPDATE program
       SET aktif = $2, nama = $3, deskripsi = $4, template_wa = $5, template_ig = $6
       WHERE program_id = $1
       RETURNING *`,
      [programId, nextAktif, nextNama, nextDesk, nextWa, nextIg]
    );
    const r = rows[0];
    return {
      program_id: String(r.program_id),
      periode_id: String(r.periode_id || "RAMADHAN_1448H"),
      nama: String(r.nama),
      deskripsi: String(r.deskripsi || ""),
      ikon: String(r.ikon || "heart"),
      template_wa: String(r.template_wa || ""),
      template_ig: String(r.template_ig || ""),
      pct_mitra: Number(r.pct_mitra ?? 0.25),
      pct_wilayah: Number(r.pct_wilayah ?? 0.75),
      hanya_ramadhan: Boolean(r.hanya_ramadhan),
      aktif: Boolean(r.aktif),
      urutan: Number(r.urutan || 1),
    };
  }

  const db = readLocalJsonDb();
  const idx = db.program.findIndex((p) => p.program_id === programId);
  if (idx < 0) return null;
  db.program[idx] = { ...db.program[idx], ...patch };
  saveLocalJsonDb(db);
  return db.program[idx];
}

export async function upsertLinkTemplate(
  programId: string,
  lazId: LazId,
  urlTemplate: string
): Promise<LinkProgramLaz> {
  const id = `${programId}_${lazId}`;
  const entry: LinkProgramLaz = {
    id,
    program_id: programId,
    laz_id: lazId,
    url_template: urlTemplate.trim(),
  };

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    await ensureProgramExistsInPg(pool, entry.program_id);
    await pool.query(
      `INSERT INTO link_program_laz (id, program_id, laz_id, url_template)
       VALUES ($1,$2,$3,$4)
       ON CONFLICT (program_id, laz_id)
       DO UPDATE SET url_template = EXCLUDED.url_template`,
      [entry.id, entry.program_id, entry.laz_id, entry.url_template]
    );
    return entry;
  }

  const db = readLocalJsonDb();
  const idx = db.links.findIndex((l) => l.id === id);
  if (idx >= 0) db.links[idx] = entry;
  else db.links.push(entry);
  saveLocalJsonDb(db);
  return entry;
}

export async function commitImportedTransactions(
  items: Transaksi[]
): Promise<{ inserted: number; skipped: number }> {
  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    let inserted = 0;
    let skipped = 0;
    for (const tx of items) {
      await ensureProgramExistsInPg(pool, tx.program_id, {
        nama: tx.jenis_raw || undefined,
        periode_id: tx.periode_id || undefined,
      });
      const res = await pool.query(
        `INSERT INTO transaksi (
           trx_hash, laz_id, periode_id, kode_wilayah, kode_mitra_raw, program_id,
           jenis_raw, tanggal, nama_donatur, nominal, lk, daerah, catatan, sumber_data, status, created_at
         )
         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
         ON CONFLICT (trx_hash) DO NOTHING`,
        [
          tx.trx_hash,
          tx.laz_id,
          tx.periode_id,
          tx.kode_wilayah || null,
          tx.kode_mitra_raw || "",
          tx.program_id,
          tx.jenis_raw || "",
          tx.tanggal,
          tx.nama_donatur,
          tx.nominal,
          tx.lk || "",
          tx.daerah || "Wilayah Banten",
          tx.catatan || "",
          tx.sumber_data,
          tx.status,
          tx.created_at || new Date().toISOString(),
        ]
      );
      if ((res.rowCount || 0) > 0) inserted++;
      else skipped++;
    }
    return { inserted, skipped };
  }

  const db = readLocalJsonDb();
  const existing = new Set(db.transaksi.map((t) => t.trx_hash));
  let inserted = 0;
  let skipped = 0;

  for (const tx of items) {
    if (existing.has(tx.trx_hash)) {
      skipped++;
      continue;
    }
    db.transaksi.unshift(tx);
    existing.add(tx.trx_hash);
    inserted++;
  }
  saveLocalJsonDb(db);
  return { inserted, skipped };
}

export async function verifyOrAssignTransaction(
  trxHash: string,
  kodeWilayah: string,
  programId?: string
): Promise<Transaksi | null> {
  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    if (programId) {
      await ensureProgramExistsInPg(pool, programId);
    }
    const { rows } = await pool.query(
      `UPDATE transaksi
       SET kode_wilayah = $2,
           program_id = COALESCE($3, program_id),
           status = 'VERIFIED'
       WHERE trx_hash = $1
       RETURNING *`,
      [trxHash, kodeWilayah, programId || null]
    );
    if (rows.length === 0) return null;
    const r = rows[0];
    return {
      trx_hash: String(r.trx_hash),
      laz_id: String(r.laz_id),
      periode_id: String(r.periode_id),
      kode_wilayah: r.kode_wilayah ? String(r.kode_wilayah) : null,
      kode_mitra_raw: String(r.kode_mitra_raw || ""),
      program_id: String(r.program_id),
      jenis_raw: String(r.jenis_raw || ""),
      tanggal: toIsoDate(r.tanggal),
      nama_donatur: String(r.nama_donatur || ""),
      nominal: Number(r.nominal || 0),
      lk: String(r.lk || ""),
      daerah: String(r.daerah || "Wilayah Banten"),
      catatan: String(r.catatan || ""),
      sumber_data: r.sumber_data as Transaksi["sumber_data"],
      status: r.status as Transaksi["status"],
      created_at: toIsoTimestamp(r.created_at),
    };
  }

  const db = readLocalJsonDb();
  const idx = db.transaksi.findIndex((t) => t.trx_hash === trxHash);
  if (idx < 0) return null;
  db.transaksi[idx] = {
    ...db.transaksi[idx],
    kode_wilayah: kodeWilayah,
    program_id: programId || db.transaksi[idx].program_id,
    status: "VERIFIED",
  };
  saveLocalJsonDb(db);
  return db.transaksi[idx];
}

export async function updateTransaction(
  trxHash: string,
  patch: Partial<Transaksi>
): Promise<Transaksi | null> {
  const hash = trxHash.trim();
  if (!hash) return null;

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    const existingRes = await pool.query(
      "SELECT * FROM transaksi WHERE trx_hash = $1",
      [hash]
    );
    if (existingRes.rows.length === 0) return null;
    const curr = existingRes.rows[0];

    const nextLazId =
      typeof patch.laz_id === "string" ? patch.laz_id : String(curr.laz_id);
    const nextKodeWilayah =
      patch.kode_wilayah !== undefined
        ? patch.kode_wilayah
        : curr.kode_wilayah
        ? String(curr.kode_wilayah)
        : null;
    const nextKodeMitraRaw =
      typeof patch.kode_mitra_raw === "string"
        ? patch.kode_mitra_raw
        : String(curr.kode_mitra_raw || "");
    const nextProgramId =
      typeof patch.program_id === "string"
        ? patch.program_id
        : String(curr.program_id);
    const nextJenisRaw =
      typeof patch.jenis_raw === "string"
        ? patch.jenis_raw
        : String(curr.jenis_raw || "");
    const nextTanggal =
      typeof patch.tanggal === "string"
        ? patch.tanggal
        : toIsoDate(curr.tanggal);
    const nextDonatur =
      typeof patch.nama_donatur === "string"
        ? patch.nama_donatur
        : String(curr.nama_donatur || "");
    const nextNominal =
      typeof patch.nominal === "number" && patch.nominal > 0
        ? Math.round(patch.nominal)
        : Number(curr.nominal || 0);
    const nextLk =
      typeof patch.lk === "string" ? patch.lk : String(curr.lk || "");
    const nextCatatan =
      typeof patch.catatan === "string"
        ? patch.catatan
        : String(curr.catatan || "");
    const nextStatus =
      patch.status === "VERIFIED" || patch.status === "PERLU_CEK"
        ? patch.status
        : (curr.status as Transaksi["status"]);

    await ensureProgramExistsInPg(pool, nextProgramId, {
      nama: nextJenisRaw || undefined,
    });
    const { rows } = await pool.query(
      `UPDATE transaksi
       SET laz_id = $2,
           kode_wilayah = $3,
           kode_mitra_raw = $4,
           program_id = $5,
           jenis_raw = $6,
           tanggal = $7,
           nama_donatur = $8,
           nominal = $9,
           lk = $10,
           catatan = $11,
           status = $12
       WHERE trx_hash = $1
       RETURNING *`,
      [
        hash,
        nextLazId,
        nextKodeWilayah,
        nextKodeMitraRaw,
        nextProgramId,
        nextJenisRaw,
        nextTanggal,
        nextDonatur,
        nextNominal,
        nextLk,
        nextCatatan,
        nextStatus,
      ]
    );
    const r = rows[0];
    return {
      trx_hash: String(r.trx_hash),
      laz_id: String(r.laz_id),
      periode_id: String(r.periode_id),
      kode_wilayah: r.kode_wilayah ? String(r.kode_wilayah) : null,
      kode_mitra_raw: String(r.kode_mitra_raw || ""),
      program_id: String(r.program_id),
      jenis_raw: String(r.jenis_raw || ""),
      tanggal: toIsoDate(r.tanggal),
      nama_donatur: String(r.nama_donatur || ""),
      nominal: Number(r.nominal || 0),
      lk: String(r.lk || ""),
      daerah: String(r.daerah || "Wilayah Banten"),
      catatan: String(r.catatan || ""),
      sumber_data: r.sumber_data as Transaksi["sumber_data"],
      status: r.status as Transaksi["status"],
      created_at: toIsoTimestamp(r.created_at),
      kitaduta_sync_status: mapKitaDutaSyncStatus(r.kitaduta_sync_status),
      kitaduta_sync_target: r.kitaduta_sync_target
        ? String(r.kitaduta_sync_target)
        : null,
      kitaduta_sync_ref: r.kitaduta_sync_ref
        ? String(r.kitaduta_sync_ref)
        : null,
      kitaduta_sync_error: r.kitaduta_sync_error
        ? String(r.kitaduta_sync_error)
        : null,
      kitaduta_synced_at: r.kitaduta_synced_at
        ? toIsoTimestamp(r.kitaduta_synced_at)
        : null,
    };
  }

  const db = readLocalJsonDb();
  const idx = db.transaksi.findIndex((t) => t.trx_hash === hash);
  if (idx < 0) return null;
  db.transaksi[idx] = {
    ...db.transaksi[idx],
    ...patch,
    trx_hash: hash,
  };
  saveLocalJsonDb(db);
  return db.transaksi[idx];
}

/**
 * Simpan hasil sinkronisasi KitaDuta untuk 1 transaksi.
 * Dipakai oleh /api/admin/transaksi setelah memanggil REST API Portal Duta Zakat.
 */
export async function setTransaksiKitaDutaSync(
  trxHash: string,
  sync: {
    status: Transaksi["kitaduta_sync_status"];
    target_table?: string | null;
    ref?: string | null;
    error?: string | null;
  }
): Promise<void> {
  const hash = trxHash.trim();
  if (!hash) return;

  const syncedAt =
    sync.status === "SYNCED" ? new Date().toISOString() : null;

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    await pool.query(
      `UPDATE transaksi
       SET kitaduta_sync_status = $2,
           kitaduta_sync_target = $3,
           kitaduta_sync_ref = $4,
           kitaduta_sync_error = $5,
           kitaduta_synced_at = $6
       WHERE trx_hash = $1`,
      [
        hash,
        sync.status || null,
        sync.target_table || null,
        sync.ref || null,
        sync.error || null,
        syncedAt,
      ]
    );
    return;
  }

  const db = readLocalJsonDb();
  const idx = db.transaksi.findIndex((t) => t.trx_hash === hash);
  if (idx < 0) return;
  db.transaksi[idx] = {
    ...db.transaksi[idx],
    kitaduta_sync_status: sync.status || null,
    kitaduta_sync_target: sync.target_table || null,
    kitaduta_sync_ref: sync.ref || null,
    kitaduta_sync_error: sync.error || null,
    kitaduta_synced_at: syncedAt,
  };
  saveLocalJsonDb(db);
}

export async function deleteTransaction(trxHash: string): Promise<boolean> {
  const hash = trxHash.trim();
  if (!hash) return false;

  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    const res = await pool.query("DELETE FROM transaksi WHERE trx_hash = $1", [
      hash,
    ]);
    return (res.rowCount || 0) > 0;
  }

  const db = readLocalJsonDb();
  const before = db.transaksi.length;
  db.transaksi = db.transaksi.filter((t) => t.trx_hash !== hash);
  if (db.transaksi.length === before) return false;
  saveLocalJsonDb(db);
  return true;
}

export async function setActivePeriode(periodeId: string): Promise<void> {
  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    await pool.query(
      `INSERT INTO app_config (key, value) VALUES ('active_periode_id', $1)
       ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`,
      [periodeId]
    );
    return;
  }

  const db = readLocalJsonDb();
  db.active_periode_id = periodeId;
  saveLocalJsonDb(db);
}

export async function setTargetUserNominal(nominal: number): Promise<void> {
  const clean = Math.max(0, Math.round(nominal || 10000000));
  const pool = getPgPool();
  if (pool) {
    await ensurePgReady(pool);
    await pool.query(
      `INSERT INTO app_config (key, value) VALUES ('target_user_nominal', $1)
       ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`,
      [String(clean)]
    );
    return;
  }

  const db = readLocalJsonDb();
  db.target_user_nominal = clean;
  saveLocalJsonDb(db);
}
