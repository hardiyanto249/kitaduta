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
    if (!process.env[key]) process.env[key] = val;
  }
}

function toIsoDate(v) {
  if (!v) return "";
  if (v instanceof Date) return v.toISOString().slice(0, 10);
  const s = String(v);
  return s.length >= 10 ? s.slice(0, 10) : s;
}

async function main() {
  loadEnvLocal();
  const dbUrl = process.env.DATABASE_URL?.trim();
  if (!dbUrl) {
    console.log("DATABASE_URL kosong, menggunakan data/db.json eksisting.");
    return;
  }

  const client = new Client({ connectionString: dbUrl });
  await client.connect();
  try {
    const [cfg, laz, periode, kelas, relawan, program, links, trx, clicks] =
      await Promise.all([
        client.query("SELECT key, value FROM app_config"),
        client.query("SELECT * FROM laz ORDER BY urutan ASC, kode ASC"),
        client.query("SELECT * FROM periode ORDER BY urutan ASC"),
        client.query("SELECT * FROM kelas ORDER BY kelas ASC"),
        client.query("SELECT * FROM anggota_wilayah ORDER BY kode_wilayah ASC"),
        client.query("SELECT * FROM program ORDER BY urutan ASC"),
        client.query("SELECT * FROM link_program_laz ORDER BY id ASC"),
        client.query("SELECT * FROM transaksi ORDER BY tanggal DESC, created_at DESC"),
        client.query("SELECT * FROM click_log ORDER BY created_at DESC LIMIT 5000"),
      ]);

    const cfgMap = new Map(cfg.rows.map((r) => [r.key, r.value]));
    const snapshot = {
      active_periode_id: cfgMap.get("active_periode_id") || "RAMADHAN_1448H",
      site_domain: "https://lazmitra.my.id",
      target_user_nominal: Number(cfgMap.get("target_user_nominal") || 10000000),
      laz: laz.rows.map((r) => ({
        laz_id: String(r.laz_id),
        kode: String(r.kode || ""),
        nama: String(r.nama || ""),
        singkatan: String(r.singkatan || ""),
        platform_nama: String(r.platform_nama || ""),
        warna_hex: String(r.warna_hex || "#059669"),
        badge_bg: String(r.badge_bg || "bg-slate-50 border-slate-200"),
        badge_text: String(r.badge_text || "text-slate-800"),
        url_dashboard: String(r.url_dashboard || ""),
        contoh_kode: String(r.contoh_kode || ""),
        catatan_teknis: String(r.catatan_teknis || ""),
        aktif: Boolean(r.aktif),
        hitung_target_user: Boolean(r.hitung_target_user ?? true),
        hitung_hak_salur: Boolean(r.hitung_hak_salur ?? true),
        urutan: Number(r.urutan ?? 99),
      })),
      periode: periode.rows.map((r) => ({
        periode_id: String(r.periode_id),
        nama: String(r.nama),
        deskripsi: String(r.deskripsi || ""),
        tgl_mulai: toIsoDate(r.tgl_mulai),
        tgl_selesai: toIsoDate(r.tgl_selesai),
        aktif: Boolean(r.aktif),
        urutan: Number(r.urutan || 1),
      })),
      kelas: kelas.rows.map((r) => ({
        kelas: String(r.kelas),
        jumlah_siswa: Number(r.jumlah_siswa || 0),
        target_per_siswa: Number(r.target_per_siswa || 10000000),
      })),
      relawan: relawan.rows.map((r) => ({
        kode_wilayah: String(r.kode_wilayah),
        kelas: String(r.kelas || ""),
        inisial: String(r.inisial || ""),
        nama: String(r.nama || ""),
        display_name: r.display_name ? String(r.display_name) : undefined,
        slug: String(r.slug || ""),
        pin: String(r.pin || "1448"),
        laz_id: r.laz_id ? String(r.laz_id) : "",
        kode_mitra: String(r.kode_mitra || ""),
        auth_user: r.auth_user ? String(r.auth_user) : undefined,
        auth_pass: r.auth_pass ? String(r.auth_pass) : undefined,
        affiliate_links: r.affiliate_links || {},
        kode_unik: Number(r.kode_unik || 0),
        no_wa: String(r.no_wa || ""),
        group_name: String(r.group_name || ""),
        is_ketua: Boolean(r.is_ketua),
        aktif: Boolean(r.aktif),
      })),
      program: program.rows.map((r) => ({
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
      })),
      links: links.rows.map((r) => ({
        id: String(r.id),
        program_id: String(r.program_id),
        laz_id: String(r.laz_id),
        url_template: String(r.url_template || ""),
        catatan: r.catatan ? String(r.catatan) : undefined,
      })),
      transaksi: trx.rows.map((r) => ({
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
        catatan: String(r.catatan || ""),
        sumber_data: String(r.sumber_data),
        status: String(r.status),
        created_at:
          r.created_at instanceof Date
            ? r.created_at.toISOString()
            : String(r.created_at),
      })),
      clicks: clicks.rows.map((r) => ({
        id: String(r.id),
        kode_wilayah: String(r.kode_wilayah || ""),
        laz_id: String(r.laz_id || ""),
        program_id: String(r.program_id || ""),
        channel: String(r.channel || "web"),
        created_at:
          r.created_at instanceof Date
            ? r.created_at.toISOString()
            : String(r.created_at),
      })),
    };

    const outPath = path.join(process.cwd(), "data", "db.json");
    fs.writeFileSync(outPath, JSON.stringify(snapshot, null, 2), "utf-8");
    console.log(
      `Snapshot PostgreSQL lokal tersimpan ke data/db.json: ${snapshot.laz.length} mitra, ${snapshot.relawan.length} relawan, ${snapshot.transaksi.length} transaksi.`
    );
  } finally {
    await client.end();
  }
}

main().catch((err) => {
  console.error("Gagal export snapshot:", err.message || err);
  process.exit(1);
});
