import * as XLSX from "xlsx";
import { DatabaseState, LazId } from "./types";

/**
 * Menghasilkan workbook Excel (.xlsx) multi-sheet sesuai format Panziswil:
 * - RINGKASAN (Total 4 LAZ + Hak Mitra 25%/100% + Hak Wilayah 75%/0%)
 * - HARFA, YAKESMA, IZI, RUMAHZAKAT (rincian transaksi per LAZ)
 * - WILAYAH (rekap per 25 kelas & % pencapaian target)
 * - PERORANGAN (rekap 141 anggota wilayah)
 * - NO_NAME (antrean transaksi belum teridentifikasi)
 */
export function buildPanziswilWorkbook(db: DatabaseState): Buffer {
  const wb = XLSX.utils.book_new();
  const progMap = new Map(db.program.map((p) => [p.program_id, p]));
  const relMap = new Map(db.relawan.map((r) => [r.kode_wilayah, r]));
  const verified = db.transaksi.filter((t) => t.status === "VERIFIED");

  // 1. Sheet RINGKASAN BAGI HASIL
  const targetUserNominal = db.target_user_nominal ?? 10000000;
  const summaryRows: Record<string, unknown>[] = [];
  for (const laz of db.laz) {
    const lazTrx = verified.filter((t) => t.laz_id === laz.laz_id);
    const incHakSalur = laz.hitung_hak_salur ?? true;
    const incTargetUser = laz.hitung_target_user ?? true;
    for (const prog of db.program) {
      const sub = lazTrx.filter((t) => t.program_id === prog.program_id);
      const total = sub.reduce((s, t) => s + t.nominal, 0);
      if (total === 0 && !prog.aktif) continue;
      summaryRows.push({
        "KODE MITRA": laz.kode || laz.laz_id,
        "LEMBAGA MITRA": laz.nama,
        "MASUK TARGET USER": incTargetUser ? "YA" : "TIDAK",
        "MASUK HAK SALUR": incHakSalur ? "YA" : "TIDAK",
        "JENIS DANA": prog.nama,
        "TOTAL PEROLEHAN": total,
        "% MITRA": incHakSalur ? `${Math.round(prog.pct_mitra * 100)}%` : "0%",
        "HAK MITRA": incHakSalur ? Math.round(total * prog.pct_mitra) : 0,
        "% WILAYAH": incHakSalur ? `${Math.round(prog.pct_wilayah * 100)}%` : "0%",
        "HAK WILAYAH": incHakSalur ? Math.round(total * prog.pct_wilayah) : 0,
        "JML TRANSAKSI": sub.length,
      });
    }
  }
  XLSX.utils.book_append_sheet(
    wb,
    XLSX.utils.json_to_sheet(summaryRows),
    "RINGKASAN"
  );

  // 2. Sheet Per Lembaga Mitra (dinamis mengikuti konfigurasi db.laz)
  for (const laz of db.laz) {
    const lazId = laz.laz_id;
    const rows = verified
      .filter((t) => t.laz_id === lazId)
      .map((t) => {
        const rel = t.kode_wilayah ? relMap.get(t.kode_wilayah) : null;
        const prog = progMap.get(t.program_id);
        return {
          "KODE LEMBAGA": laz.kode || laz.laz_id,
          "KODE MITRA LAZ": t.kode_mitra_raw || rel?.kode_mitra || "",
          "KODE WILAYAH": t.kode_wilayah || "",
          RELAWAN: rel?.nama || "-",
          TANGGAL: t.tanggal,
          "NAMA DONATUR": t.nama_donatur,
          "JENIS DANA": prog?.nama || t.program_id,
          NOMINAL: t.nominal,
          "HAK MITRA": Math.round(t.nominal * (prog?.pct_mitra ?? 0.25)),
          "HAK WILAYAH": Math.round(t.nominal * (prog?.pct_wilayah ?? 0.75)),
          LK: t.lk || "",
          SUMBER: t.sumber_data,
          KETERANGAN: t.catatan,
        };
      });
    const sheetName = (laz.singkatan || lazId).replace(/[\\/?*[\]:]/g, "").slice(0, 31) || lazId.slice(0, 31);
    XLSX.utils.book_append_sheet(
      wb,
      XLSX.utils.json_to_sheet(
        rows.length > 0
          ? rows
          : [{ INFO: "Belum ada transaksi terverifikasi" }]
      ),
      sheetName
    );
  }

  // 3. Sheet WILAYAH (Per Kelas)
  const kelasRows = db.kelas.map((k) => {
    const anggotaKelas = db.relawan.filter((r) => r.kelas === k.kelas);
    const kodeSet = new Set(anggotaKelas.map((a) => a.kode_wilayah));
    const trxKelas = verified.filter(
      (t) => t.kode_wilayah && kodeSet.has(t.kode_wilayah)
    );
    const sumBy = (l: LazId) =>
      trxKelas
        .filter((t) => t.laz_id === l)
        .reduce((s, t) => s + t.nominal, 0);
    const perLazCols: Record<string, number> = {};
    let totalTargetUser = 0;
    let totalBasisHakSalur = 0;
    for (const laz of db.laz) {
      const val = sumBy(laz.laz_id);
      perLazCols[laz.singkatan || laz.laz_id] = val;
      if (laz.hitung_target_user ?? true) totalTargetUser += val;
      if (laz.hitung_hak_salur ?? true) totalBasisHakSalur += val;
    }
    const target = (k.jumlah_siswa || anggotaKelas.length) * targetUserNominal;
    return {
      KELAS: k.kelas,
      "JUMLAH ANGGOTA": k.jumlah_siswa || anggotaKelas.length,
      TARGET: target,
      ...perLazCols,
      "BASIS HAK SALUR": totalBasisHakSalur,
      "TOTAL TARGET USER": totalTargetUser,
      "CAPAIAN (%)":
        target > 0 ? Number(((totalTargetUser / target) * 100).toFixed(2)) : 0,
    };
  });
  XLSX.utils.book_append_sheet(
    wb,
    XLSX.utils.json_to_sheet(kelasRows),
    "WILAYAH"
  );

  // 4. Sheet PERORANGAN
  const targetLabel = `STATUS TARGET (${Math.round(targetUserNominal / 1_000_000)} JT)`;
  const perRows = db.relawan.map((r, i) => {
    const trx = verified.filter((t) => t.kode_wilayah === r.kode_wilayah);
    const sumBy = (l: LazId) =>
      trx.filter((t) => t.laz_id === l).reduce((s, t) => s + t.nominal, 0);
    const perLazCols: Record<string, number> = {};
    let totalTargetUser = 0;
    let totalBasisHakSalur = 0;
    for (const laz of db.laz) {
      const val = sumBy(laz.laz_id);
      perLazCols[laz.singkatan || laz.laz_id] = val;
      if (laz.hitung_target_user ?? true) totalTargetUser += val;
      if (laz.hitung_hak_salur ?? true) totalBasisHakSalur += val;
    }
    return {
      NO: i + 1,
      KODE: r.kode_wilayah,
      KELAS: r.kelas,
      NAMA: r.nama,
      INISIAL: r.inisial,
      "LAZ UTAMA (1 USER 1 LAZ)": r.laz_id || "(Belum Pilih)",
      "KODE MITRA": r.kode_mitra || "",
      ...perLazCols,
      "TOTAL HAK SALUR (LAZ)": totalBasisHakSalur,
      "TOTAL AKUMULASI (USER)": totalTargetUser,
      [targetLabel]:
        totalTargetUser >= targetUserNominal
          ? "Mencapai Target"
          : totalTargetUser > 0
          ? "Proses"
          : "Zero",
    };
  });
  XLSX.utils.book_append_sheet(
    wb,
    XLSX.utils.json_to_sheet(perRows),
    "PERORANGAN"
  );

  // 5. Sheet NO_NAME (Perlu Verifikasi)
  const noNameRows = db.transaksi
    .filter((t) => t.status === "PERLU_CEK" || !t.kode_wilayah)
    .map((t) => ({
      TANGGAL: t.tanggal,
      LAZ: t.laz_id,
      "NAMA DONATUR": t.nama_donatur,
      NOMINAL: t.nominal,
      "JENIS RAW": t.jenis_raw,
      "KODE MENTAH": t.kode_mitra_raw,
      LK: t.lk || "",
      SUMBER: t.sumber_data,
      KETERANGAN: t.catatan,
    }));
  XLSX.utils.book_append_sheet(
    wb,
    XLSX.utils.json_to_sheet(
      noNameRows.length > 0
        ? noNameRows
        : [{ INFO: "Nol transaksi No Name (semua sudah teridentifikasi!)" }]
    ),
    "NO_NAME"
  );

  return XLSX.write(wb, { type: "buffer", bookType: "xlsx" }) as Buffer;
}
