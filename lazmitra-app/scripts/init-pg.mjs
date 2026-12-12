import fs from "fs";
import path from "path";
import { Client } from "pg";

function loadEnvLocal() {
  const envPath = path.join(process.cwd(), ".env.local");
  if (!fs.existsSync(envPath)) return;
  const lines = fs.readFileSync(envPath, "utf-8").split(/\r?\n/);
  for (const line of lines) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const eq = trimmed.indexOf("=");
    if (eq <= 0) continue;
    const key = trimmed.slice(0, eq).trim();
    let val = trimmed.slice(eq + 1).trim();
    if (
      (val.startsWith('"') && val.endsWith('"')) ||
      (val.startsWith("'") && val.endsWith("'"))
    ) {
      val = val.slice(1, -1);
    }
    if (!process.env[key]) {
      process.env[key] = val;
    }
  }
}

const DEFAULT_LAZ = [
  {
    laz_id: "HARFA",
    kode: "LAZ-01",
    nama: "LAZ Harfa",
    singkatan: "HARFA",
    platform_nama: "lazharfa.org (Kawan Zakat)",
    warna_hex: "#0d9488",
    badge_bg: "bg-teal-50 border-teal-200",
    badge_text: "text-teal-800",
    url_dashboard: "https://lazharfa.org",
    contoh_kode: "BNTN48",
    catatan_teknis:
      "Gunakan kode Kawan Zakat (BNTN01-BNTN105) + kode unik transfer. Konfirmasi parameter URL campaign ke PIC IT Harfa.",
    aktif: true,
    hitung_target_user: true,
    hitung_hak_salur: true,
    urutan: 1,
  },
  {
    laz_id: "IZI",
    kode: "LAZ-02",
    nama: "Inisiatif Zakat Indonesia (IZI)",
    singkatan: "IZI",
    platform_nama: "zakatpedia.com (PointIZI)",
    warna_hex: "#16a34a",
    badge_bg: "bg-green-50 border-green-200",
    badge_text: "text-green-800",
    url_dashboard: "https://zakatpedia.com",
    contoh_kode: "Banten_009",
    catatan_teknis:
      "Berbasis IZI Affiliate / Zakatpedia menggunakan REFERRAL CODE (Banten_001..052) & REFERRAL ID (11077..11128).",
    aktif: true,
    hitung_target_user: true,
    hitung_hak_salur: true,
    urutan: 2,
  },
  {
    laz_id: "RUMAHZAKAT",
    kode: "LAZ-03",
    nama: "Rumah Zakat",
    singkatan: "RZ",
    platform_nama: "rumahzakat.org / infak.id",
    warna_hex: "#ea580c",
    badge_bg: "bg-orange-50 border-orange-200",
    badge_text: "text-orange-800",
    url_dashboard: "https://relawanramadhan.rumahzakat.org/Login.php",
    contoh_kode: "9032436000001",
    catatan_teknis:
      "Format URL resmi sudah terkonfirmasi: ?source={ID_RELAWAN} di rumahzakat.org/donasi dan infak.id.",
    aktif: true,
    hitung_target_user: true,
    hitung_hak_salur: true,
    urutan: 3,
  },
  {
    laz_id: "YAKESMA",
    kode: "LAZ-04",
    nama: "LAZNAS Yakesma",
    singkatan: "YKSM",
    platform_nama: "temanberbagi.org / yakesma.org",
    warna_hex: "#2563eb",
    badge_bg: "bg-blue-50 border-blue-200",
    badge_text: "text-blue-800",
    url_dashboard: "https://temanberbagi.org",
    contoh_kode: "BTWL10045",
    catatan_teknis:
      "Gunakan kode relawan BTWL100xx + kode unik transfer. Konfirmasi parameter referral spesifik 7 program ke PIC Yakesma.",
    aktif: true,
    hitung_target_user: true,
    hitung_hak_salur: true,
    urutan: 4,
  },
  {
    laz_id: "ADARA",
    kode: "LK-01",
    nama: "Adara Relief International",
    singkatan: "ADARA",
    platform_nama: "adararelief.com",
    warna_hex: "#db2777",
    badge_bg: "bg-pink-50 border-pink-200",
    badge_text: "text-pink-800",
    url_dashboard: "https://adararelief.com",
    contoh_kode: "LK-01",
    catatan_teknis:
      "Lembaga Kemanusiaan mitra (LK-01) fokus bantuan kemanusiaan & Dunia Islam.",
    aktif: true,
    hitung_target_user: true,
    hitung_hak_salur: false,
    urutan: 5,
  },
  {
    laz_id: "SPM",
    kode: "LK-02",
    nama: "SPM",
    singkatan: "SPM",
    platform_nama: "Portal SPM",
    warna_hex: "#7c3aed",
    badge_bg: "bg-violet-50 border-violet-200",
    badge_text: "text-violet-800",
    url_dashboard: "",
    contoh_kode: "LK-02",
    catatan_teknis:
      "Lembaga Kemanusiaan mitra (LK-02). Lengkapi URL platform & template affiliate di tab Konfigurasi.",
    aktif: true,
    hitung_target_user: true,
    hitung_hak_salur: false,
    urutan: 6,
  },
  {
    laz_id: "MDR",
    kode: "LM-01",
    nama: "Mandiri (LK)",
    singkatan: "MDR",
    platform_nama: "Portal Mandiri",
    warna_hex: "#ca8a04",
    badge_bg: "bg-amber-50 border-amber-200",
    badge_text: "text-amber-800",
    url_dashboard: "",
    contoh_kode: "LM-01",
    catatan_teknis:
      "Mandiri — termasuk kategori Lembaga Kemanusiaan (LK). Masuk Target User, di luar Hak Salur (dapat diubah custom di Konfigurasi).",
    aktif: true,
    hitung_target_user: true,
    hitung_hak_salur: false,
    urutan: 7,
  },
];

async function main() {
  loadEnvLocal();
  const dbUrl = process.env.DATABASE_URL?.trim();
  if (!dbUrl) {
    console.error("ERROR: DATABASE_URL belum diisi di .env.local");
    process.exit(1);
  }

  const parsed = new URL(dbUrl);
  const targetDbName = parsed.pathname.replace(/^\//, "") || "lazmitra";

  // 1. Pastikan database target ada (konek ke database maintenance 'postgres')
  const adminUrl = new URL(dbUrl);
  adminUrl.pathname = "/postgres";
  const adminClient = new Client({ connectionString: adminUrl.toString() });
  await adminClient.connect();
  try {
    const existsRes = await adminClient.query(
      "SELECT 1 FROM pg_database WHERE datname = $1",
      [targetDbName]
    );
    if (existsRes.rows.length === 0) {
      if (!/^[a-zA-Z0-9_]+$/.test(targetDbName)) {
        throw new Error(`Nama database tidak valid: ${targetDbName}`);
      }
      console.log(`Membuat database "${targetDbName}"...`);
      await adminClient.query(`CREATE DATABASE "${targetDbName}"`);
      console.log(`Database "${targetDbName}" berhasil dibuat.`);
    } else {
      console.log(`Database "${targetDbName}" sudah tersedia.`);
    }
  } finally {
    await adminClient.end();
  }

  // 2. Jalankan schema.sql & seed data dari data/db.json
  const client = new Client({ connectionString: dbUrl });
  await client.connect();
  try {
    const schemaPath = path.join(process.cwd(), "supabase", "schema.sql");
    const schemaSql = fs.readFileSync(schemaPath, "utf-8");
    console.log("Menjalankan migrasi skema (supabase/schema.sql)...");
    await client.query(schemaSql);

    const dbJsonPath = path.join(process.cwd(), "data", "db.json");
    const state = JSON.parse(fs.readFileSync(dbJsonPath, "utf-8"));

    await client.query("BEGIN");

    await client.query(
      `INSERT INTO app_config (key, value)
       VALUES ('active_periode_id', $1), ('site_domain', $2), ('target_user_nominal', $3)
       ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`,
      [
        state.active_periode_id || "RAMADHAN_1448H",
        state.site_domain || "http://localhost:3000",
        String(state.target_user_nominal || 10000000),
      ]
    );

    for (const l of DEFAULT_LAZ) {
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
          l.kode,
          l.nama,
          l.singkatan,
          l.platform_nama,
          l.warna_hex,
          l.badge_bg,
          l.badge_text,
          l.url_dashboard,
          l.contoh_kode,
          l.catatan_teknis,
          l.aktif,
          l.hitung_target_user,
          l.hitung_hak_salur,
          l.urutan,
        ]
      );
    }

    for (const p of state.periode || []) {
      await client.query(
        `INSERT INTO periode (periode_id, nama, deskripsi, tgl_mulai, tgl_selesai, aktif, urutan)
         VALUES ($1,$2,$3,$4,$5,$6,$7)
         ON CONFLICT (periode_id) DO NOTHING`,
        [p.periode_id, p.nama, p.deskripsi, p.tgl_mulai, p.tgl_selesai, p.aktif, p.urutan]
      );
    }

    for (const k of state.kelas || []) {
      await client.query(
        `INSERT INTO kelas (kelas, jumlah_siswa, target_per_siswa)
         VALUES ($1,$2,$3)
         ON CONFLICT (kelas) DO NOTHING`,
        [k.kelas, k.jumlah_siswa, k.target_per_siswa]
      );
    }

    for (const r of state.relawan || []) {
      await client.query(
        `INSERT INTO anggota_wilayah (
           kode_wilayah, kelas, inisial, nama, display_name, slug, pin, laz_id,
           kode_mitra, auth_user, auth_pass, affiliate_links, kode_unik, no_wa, aktif
         )
         VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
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
          r.aktif ?? true,
        ]
      );
    }

    for (const pr of state.program || []) {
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

    for (const lk of state.links || []) {
      await client.query(
        `INSERT INTO link_program_laz (id, program_id, laz_id, url_template, catatan)
         VALUES ($1,$2,$3,$4,$5)
         ON CONFLICT (id) DO NOTHING`,
        [lk.id, lk.program_id, lk.laz_id, lk.url_template, lk.catatan || null]
      );
    }

    for (const t of state.transaksi || []) {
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

    for (const c of state.clicks || []) {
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

    const { rows } = await client.query(
      "SELECT urutan, kode, singkatan, nama FROM laz ORDER BY urutan ASC"
    );
    console.log("Migrasi & seed PostgreSQL lokal selesai! Lembaga Mitra:");
    console.table(rows);
  } catch (err) {
    await client.query("ROLLBACK").catch(() => {});
    throw err;
  } finally {
    await client.end();
  }
}

main().catch((err) => {
  console.error("Gagal inisialisasi PostgreSQL:", err.message || err);
  process.exit(1);
});
