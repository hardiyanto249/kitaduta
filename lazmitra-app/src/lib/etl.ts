import crypto from "crypto";
import * as XLSX from "xlsx";
import { LazId, ParsedImportRow, Relawan } from "./types";

/**
 * Memetakan label jenis dana bebas dari 4 LAZ ke 7+ program standar.
 */
export function normalizeProgramId(jenisRaw: string, catatan = ""): string {
  const text = `${jenisRaw} ${catatan}`.toLowerCase();
  if (text.includes("fitrah")) return "fitrah";
  if (text.includes("fidyah") || text.includes("fidya")) return "fidyah";
  if (text.includes("profesi") || text.includes("pendapatan") || text.includes("penghasilan"))
    return "profesi";
  if (text.includes("maal") || text.includes("mal") || text.includes("harta"))
    return "maal";
  if (
    text.includes("palestina") ||
    text.includes("gaza") ||
    text.includes("dunia islam") ||
    text.includes("kemanusiaan") ||
    text.includes("sumatera") ||
    text.includes("bencana")
  )
    return "dunia_islam";
  if (
    text.includes("terikat") ||
    text.includes("beasiswa") ||
    text.includes("pendidikan") ||
    text.includes("yatim") ||
    text.includes("wakaf") ||
    text.includes("qur'an") ||
    text.includes("quran")
  )
    return "infak_terikat";
  if (text.includes("qurban") || text.includes("kurban")) return "qurban";
  return "sedekah";
}

/**
 * Normalisasi berbagai bentuk kode relawan dari 4 LAZ (mis. rw_banten3 -> 9032436000003, BANTEN001 -> banten_001).
 */
function normalizeCodeToken(lazId: LazId, raw: string): string[] {
  const clean = raw.trim().toLowerCase().replace(/\s+/g, "");
  if (!clean) return [];
  const tokens = new Set<string>([clean]);

  if (lazId === "RUMAHZAKAT") {
    // rw_banten3 / rwbanten3 / relawan_wilayahbanten3 -> 9032436000003
    const m = clean.match(/(\d+)$/);
    if (m) {
      const n = parseInt(m[1], 10);
      if (n > 0 && n <= 999) {
        tokens.add(`9032436000${String(n).padStart(3, "0")}`);
        tokens.add(`rw_banten${n}`);
        tokens.add(`rwbanten${n}`);
      }
    }
  } else if (lazId === "IZI") {
    const m = clean.match(/banten[_-]?(\d+)/);
    if (m) {
      const n = parseInt(m[1], 10);
      tokens.add(`banten_${String(n).padStart(3, "0")}`);
      tokens.add(`banten${String(n).padStart(3, "0")}`);
    }
  } else if (lazId === "HARFA") {
    const m = clean.match(/bntn[_-]?(\d+)/);
    if (m) {
      const n = parseInt(m[1], 10);
      tokens.add(`bntn${String(n).padStart(2, "0")}`);
      tokens.add(`bntn${n}`);
    }
  }

  return Array.from(tokens);
}

/**
 * Pencocokan 3 lapis:
 *  1) Kode Mitra / Affiliate LAZ (BNTN48, Banten_009, 9032436000003, rw_banten3, BTWL10045)
 *  2) 3 Digit Kode Unik di belakang nominal transfer (mis. 100.048 -> kode_unik 48)
 *  3) Tidak cocok -> masuk antrean No Name (PERLU_CEK)
 */
export function matchRelawan(
  lazId: LazId,
  kodeMitraRaw: string,
  nominal: number,
  relawanList: Relawan[]
): {
  relawan: Relawan | null;
  method: "KODE_MITRA" | "KODE_UNIK" | "UNMATCHED";
} {
  // Lapis 1: Cocokkan kode mitra / kode wilayah (termasuk lintas LK agar 1 user bisa banyak LK)
  const rawTokens = normalizeCodeToken(lazId, kodeMitraRaw);
  if (rawTokens.length > 0) {
    const cleanRaw = kodeMitraRaw.trim().toLowerCase();
    for (const r of relawanList) {
      if (
        r.kode_wilayah.toLowerCase() === cleanRaw ||
        (r.auth_user || "").toLowerCase() === cleanRaw ||
        r.slug.toLowerCase() === cleanRaw
      ) {
        return { relawan: r, method: "KODE_MITRA" };
      }
      if (r.laz_id === lazId && r.kode_mitra) {
        const targetTokens = normalizeCodeToken(lazId, r.kode_mitra);
        if (rawTokens.some((t) => targetTokens.includes(t))) {
          return { relawan: r, method: "KODE_MITRA" };
        }
      }
    }
    // Fallback lintas LAZ untuk impor LK (ADARA/SPM/MDR) jika file memakai kode_mitra relawan
    for (const r of relawanList) {
      if (r.kode_mitra && r.kode_mitra.trim().toLowerCase() === cleanRaw) {
        return { relawan: r, method: "KODE_MITRA" };
      }
    }
  }

  // Lapis 2: Cocokkan 3 digit terakhir nominal (kode unik transfer)
  const suffix = nominal % 1000;
  if (suffix > 0) {
    const candidates = relawanList.filter(
      (r) => r.laz_id === lazId && r.kode_unik === suffix
    );
    if (candidates.length === 1) {
      return { relawan: candidates[0], method: "KODE_UNIK" };
    }
  }

  return { relawan: null, method: "UNMATCHED" };
}

function parseNominal(val: unknown): number {
  if (typeof val === "number") return Math.round(val);
  const str = String(val || "").replace(/[^\d]/g, "");
  return parseInt(str, 10) || 0;
}

function normalizeDate(val: unknown): string {
  if (!val) return new Date().toISOString().slice(0, 10);
  if (typeof val === "number") {
    // Excel serial date
    const d = XLSX.SSF.parse_date_code(val);
    if (d) {
      return `${d.y}-${String(d.m).padStart(2, "0")}-${String(d.d).padStart(2, "0")}`;
    }
  }
  const s = String(val).trim();
  if (/^\d{4}-\d{2}-\d{2}/.test(s)) return s.slice(0, 10);
  const parsed = Date.parse(s);
  if (!Number.isNaN(parsed)) return new Date(parsed).toISOString().slice(0, 10);
  return new Date().toISOString().slice(0, 10);
}

export function buildTrxHash(
  lazId: LazId,
  tanggal: string,
  namaDonatur: string,
  nominal: number,
  kodeMitraRaw: string
): string {
  const payload = `${lazId}|${tanggal}|${namaDonatur.trim().toLowerCase()}|${nominal}|${kodeMitraRaw.trim().toLowerCase()}`;
  return crypto.createHash("sha256").update(payload).digest("hex").slice(0, 20);
}

function pickCol(row: Record<string, unknown>, candidates: string[]): unknown {
  const lowerMap = new Map<string, unknown>();
  for (const [k, v] of Object.entries(row)) {
    lowerMap.set(k.trim().toLowerCase(), v);
  }
  for (const c of candidates) {
    if (lowerMap.has(c)) return lowerMap.get(c);
  }
  for (const [k, v] of lowerMap.entries()) {
    if (candidates.some((c) => k.includes(c))) return v;
  }
  return "";
}

/**
 * Parser Universal untuk file Excel/CSV mentah dari 4 LAZ.
 * Kompatibel dengan format upload_csv (izi1.csv, rz1.csv, yakesma1.csv)
 * maupun format ekspor dashboard masing-masing LAZ.
 */
export function parseLazSpreadsheet(
  buffer: ArrayBuffer,
  lazId: LazId,
  relawanList: Relawan[],
  existingHashes: Set<string>
): ParsedImportRow[] {
  const wb = XLSX.read(buffer, { type: "array" });
  const sheet = wb.Sheets[wb.SheetNames[0]];
  const rows = XLSX.utils.sheet_to_json<Record<string, unknown>>(sheet, {
    defval: "",
  });

  const results: ParsedImportRow[] = [];

  for (const row of rows) {
    const nominal = parseNominal(
      pickCol(row, ["nominal", "jumlah", "amount", "debet", "total", "donasi"])
    );
    if (nominal <= 0) continue;

    const namaDonatur =
      String(
        pickCol(row, ["nama donatur", "donatur", "nama", "muzakki", "atas nama"])
      ).trim() || "Hamba Allah";

    const jenisRaw =
      String(
        pickCol(row, ["jenis", "program", "akad", "kategori", "dana"])
      ).trim() || "Sedekah";

    const catatan = String(
      pickCol(row, ["catatan", "keterangan", "campaign", "note", "berita"])
    ).trim();

    const kodeMitraRaw = String(
      pickCol(row, [
        "relawan",
        "kode relawan",
        "kode mitra",
        "source",
        "referral",
        "ref",
        "affiliate",
        "kode",
      ])
    ).trim();

    const tanggal = normalizeDate(
      pickCol(row, ["tanggal", "tgl", "date", "waktu"])
    );

    const programId = normalizeProgramId(jenisRaw, catatan);
    const { relawan, method } = matchRelawan(
      lazId,
      kodeMitraRaw,
      nominal,
      relawanList
    );
    const trxHash = buildTrxHash(
      lazId,
      tanggal,
      namaDonatur,
      nominal,
      kodeMitraRaw
    );

    results.push({
      trx_hash: trxHash,
      laz_id: lazId,
      tanggal,
      nama_donatur: namaDonatur,
      nominal,
      jenis_raw: jenisRaw,
      program_id: programId,
      kode_mitra_raw: kodeMitraRaw,
      catatan,
      matched_kode_wilayah: relawan ? relawan.kode_wilayah : null,
      matched_nama_relawan: relawan ? relawan.nama : null,
      match_method: method,
      is_duplicate: existingHashes.has(trxHash),
    });
  }

  return results;
}

/**
 * Sampel CSV asli (mengikuti struktur file upload_csv/1447H) untuk demo 1-klik di Dashboard Admin.
 */
export const SAMPLE_CSV_BY_LAZ: Record<string, string> = {
  HARFA: `Tanggal,Nama,Nominal,Jenis,Catatan,Relawan
2027-02-18,Bpk. Hendra Wijaya,1500000,Zakat Maal,via Kawan Zakat,BNTN48
2027-02-18,Ibu Sari Rahmawati,250000,Zakat Fitrah,5 jiwa,BNTN07
2027-02-19,Hamba Allah,100048,Infaq/Sedekah,Transfer dengan kode unik 048,
2027-02-19,Keluarga Bpk. Yusuf,750000,Palestina,Bantuan Darurat Gaza,BNTN99
2027-02-19,Donatur Tanpa Kode,300000,Sedekah,Transfer BSI tanpa berita,`,

  YAKESMA: `Tanggal,Nama,Nominal,Jenis,Catatan,Relawan
2027-02-18,Teresia Sundari,500000,Infaq,Sedekah Qur'an Ramadan,BTWL10045
2027-02-18,Maratusholihah,1000000,Palestina,Sedekah Pangan untuk Gaza,BTWL10045
2027-02-19,Supriyanto,750000,Zakat Profesi,Penghasilan Februari,BTWL10051
2027-02-19,Ibu Kartini,200042,Infaq,Transfer kode unik 042,`,

  IZI: `Tanggal,Nama,Nominal,Jenis,Catatan,Relawan
2027-02-18,Yayasan Hanuzora,5000000,Palestina,Bantuan Dunia Islam,Banten_009
2027-02-18,Dwi Handoko,500000,Infaq/Sedekah,Zakatpedia,Banten_040
2027-02-19,Bpk. Rahmat,1200000,Zakat Maal,via PointIZI,Banten_001`,

  RUMAHZAKAT: `Tanggal,Nama,Nominal,Jenis,Catatan,Relawan
2027-02-18,Suharni,200000,Fitrah,4 jiwa,rw_banten3
2027-02-18,Ibu Iwiq Indrawati,1000000,Zakat Maal,via ?source=9032436000003,9032436000003
2027-02-19,Bpk. Agung,500000,Fidyah,10 hari,9032436000001
2027-02-19,Hamba Allah,150004,Sedekah,Kode unik 004,`,
};
