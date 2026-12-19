/**
 * Integrasi LAZMitra -> Portal Duta Zakat (KitaDuta)
 * Referensi: API_DOCUMENTATION.html (REST API v2.2, POST /api/transaksi)
 *
 * Aturan yang dipakai:
 * - Hanya transaksi berstatus VERIFIED yang dikirim ke KitaDuta.
 * - `id_kode` = kode_mitra duta (exact match whitelist_duta_khusus di server KitaDuta),
 *   sehingga server otomatis merutekan ke `transaksi_khusus` atau `rekap_penghimpunan`.
 * - `lembaga` = laz_id LAZMitra (HARFA, IZI, RUMAHZAKAT, YAKESMA, ADARA, SPM, MDR).
 * - `jenis` = 6 akad kanonik (dipetakan dari program_id LAZMitra).
 * - `trx_hash` LAZMitra dikirim sebagai kunci idempotensi.
 */

import { getKitadutaPool } from "./kitaduta-pg";
import { getPgPool } from "./pg";
import { logTxEvent } from "./tx-logger";
import { Relawan, Transaksi } from "./types";

/** Padanan program_id LAZMitra (baik format singkat maupun kanonik KitaDuta) -> nama akad KitaDuta. */
export const KITADUTA_JENIS_BY_PROGRAM: Record<string, string> = {
  // Format singkat legacy LAZMitra
  fitrah: "Zakat Fitrah",
  maal: "Zakat Maal/Zakat Profesi",
  profesi: "Zakat Maal/Zakat Profesi",
  fidyah: "Fidyah",
  sedekah: "Infak Sedekah",
  infak_terikat: "Infak Terikat Daerah",
  dunia_islam: "Infak Palestina",
  // Format kanonik KitaDuta (dari tabel jenis_penghimpunan)
  zakat_fitrah: "Zakat Fitrah",
  zakat_maal: "Zakat Maal/Zakat Profesi",
  infak_sedekah: "Infak Sedekah",
  infak_terikat_daerah: "Infak Terikat Daerah",
  infak_palestina: "Infak Palestina",
};

export type KitaDutaSyncStatus = "SYNCED" | "FAILED" | "SKIPPED" | "PENDING";

export interface KitaDutaSyncResult {
  status: KitaDutaSyncStatus;
  target_table?: string;
  daerah?: string;
  ref?: string;
  message?: string;
  warning?: string;
  error?: string;
  http_status?: number;
}

export function isKitaDutaEnabled(): boolean {
  const flag = (process.env.KITADUTA_SYNC_ENABLED || "").trim().toLowerCase();
  if (flag === "false" || flag === "0" || flag === "off") return false;
  return Boolean(getKitaDutaConfig().apiKey && getKitaDutaConfig().baseUrl);
}

export function getKitaDutaConfig(): { baseUrl: string; apiKey: string } {
  const baseUrl = (
    process.env.KITADUTA_API_URL || "https://kitaduta.lazmitra.my.id"
  )
    .trim()
    .replace(/\/+$/, "");
  const apiKey = (process.env.KITADUTA_API_KEY || "").trim();
  return { baseUrl, apiKey };
}

/**
 * Ambil konfigurasi KitaDuta secara dinamis:
 * 1. Prioritas dari env (`KITADUTA_API_KEY` & `KITADUTA_API_URL`).
 * 2. Jika `KITADUTA_API_KEY` kosong dan berbagi database PostgreSQL yang sama (`kitadutazakat`),
 *    otomatis membaca `REST_API_KEY` dari tabel `pengaturan_sistem` (Tab 5 Portal Admin KitaDuta)
 *    dengan endpoint lokal default `http://127.0.0.1:8095`.
 */
export async function resolveKitaDutaConfig(): Promise<{
  enabled: boolean;
  baseUrl: string;
  apiKey: string;
}> {
  const flag = (process.env.KITADUTA_SYNC_ENABLED || "").trim().toLowerCase();
  if (flag === "false" || flag === "0" || flag === "off") {
    return { enabled: false, baseUrl: "", apiKey: "" };
  }

  let { baseUrl, apiKey } = getKitaDutaConfig();
  if (!apiKey) {
    // Prioritaskan pool DB kitadutazakat (tempat tabel pengaturan_sistem berada), fallback ke pool lokal
    const pool = getKitadutaPool() || getPgPool();
    if (pool) {
      try {
        const res = await pool.query<{ nilai: string }>(
          "SELECT nilai FROM pengaturan_sistem WHERE UPPER(TRIM(parameter)) = 'REST_API_KEY' LIMIT 1"
        );
        const dbKey = String(res.rows[0]?.nilai || "").trim();
        if (dbKey) {
          apiKey = dbKey;
          if (!process.env.KITADUTA_API_URL?.trim()) {
            baseUrl = "http://127.0.0.1:8095";
          }
        }
      } catch {
        // Tabel pengaturan_sistem mungkin tidak ada pada mode DB terpisah
      }
    }
  }

  return {
    enabled: Boolean(apiKey && baseUrl),
    baseUrl,
    apiKey,
  };
}

/**
 * Memetakan program_id LAZMitra ke nama jenis/akad KitaDuta.
 * Mendukung 6 akad bawaan (format singkat maupun kanonik) serta program custom
 * yang ditambahkan di Tab 5 KitaDuta (mis. wakaf_tunai -> Wakaf Tunai).
 */
export function mapProgramToJenis(
  programId: string,
  fallbackJenisRaw?: string
): string | null {
  const key = String(programId || "").trim().toLowerCase();
  if (key && KITADUTA_JENIS_BY_PROGRAM[key]) {
    return KITADUTA_JENIS_BY_PROGRAM[key];
  }
  if (key) {
    // Program custom dari Tab 5 KitaDuta (mis. "wakaf_tunai"): kirim program_id langsung
    // agar KitaDuta ResolveJenisFromConfigs mencocokkan terhadap kolom program_id
    // (tidak terganggu oleh jenis_raw deskriptif seperti "Konfirmasi Manual via Bio Link").
    return key;
  }
  const raw = String(fallbackJenisRaw || "").trim();
  return raw || null;
}

export interface KitaDutaPayload {
  id_kode: string;
  lembaga: string;
  daerah?: string;
  program_id?: string;
  jenis: string;
  nominal: number;
  nama_donatur: string;
  tanggal: string;
  lk?: string;
  catatan?: string;
  status: "VERIFIED";
  trx_hash: string;
  kirim_notif_wa: boolean;
}

export function buildKitaDutaPayload(
  tx: Transaksi,
  relawan?: Relawan | null
): KitaDutaPayload | null {
  const jenis = mapProgramToJenis(tx.program_id, tx.jenis_raw);
  if (!jenis) return null;

  const idKode = String(
    relawan?.kode_mitra || tx.kode_mitra_raw || tx.kode_wilayah || ""
  ).trim();
  if (!idKode) return null;

  const sendWa = (process.env.KITADUTA_SEND_WA || "").trim().toLowerCase() === "true";
  const daerah =
    String(tx.daerah || relawan?.daerah || "Wilayah Banten").trim() ||
    "Wilayah Banten";
  const lk = String(tx.lk || "").trim().toUpperCase();
  const programId = String(tx.program_id || "").trim();

  return {
    id_kode: idKode,
    lembaga: String(tx.laz_id || "").trim().toUpperCase(),
    daerah,
    program_id: programId || undefined,
    jenis,
    nominal: Math.round(Number(tx.nominal || 0)),
    nama_donatur: (tx.nama_donatur || "").trim() || "Hamba Allah",
    tanggal: tx.tanggal,
    lk: lk || undefined,
    catatan: (tx.catatan || "").slice(0, 250) || undefined,
    status: "VERIFIED",
    trx_hash: tx.trx_hash,
    kirim_notif_wa: sendWa,
  };
}

/** Kirim 1 transaksi VERIFIED ke POST /api/transaksi (auto-routing Khusus/Non-Khusus). */
export async function pushTransaksiToKitaDuta(
  tx: Transaksi,
  relawan?: Relawan | null
): Promise<KitaDutaSyncResult> {
  if (tx.status !== "VERIFIED") {
    return {
      status: "SKIPPED",
      message: "Status bukan VERIFIED, tidak dikirim ke KitaDuta.",
    };
  }

  const jenis = mapProgramToJenis(tx.program_id, tx.jenis_raw);
  if (!jenis) {
    return {
      status: "SKIPPED",
      message: `Program '${tx.program_id}' tidak memiliki jenis penghimpunan yang valid.`,
    };
  }

  const payload = buildKitaDutaPayload(tx, relawan);
  if (!payload) {
    return {
      status: "SKIPPED",
      message: "Data duta/lembaga tidak lengkap untuk dikirim ke KitaDuta.",
    };
  }

  const { enabled, baseUrl, apiKey } = await resolveKitaDutaConfig();
  if (!enabled) {
    return {
      status: "SKIPPED",
      message:
        "Integrasi KitaDuta belum aktif (REST_API_KEY belum diisi di Tab 5 KitaDuta / .env.local).",
    };
  }

  const startedAt = Date.now();
  try {
    const res = await fetch(`${baseUrl}/api/transaksi`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-API-Key": apiKey,
      },
      body: JSON.stringify(payload),
      cache: "no-store",
      signal: AbortSignal.timeout(15000),
    });

    let json: Record<string, unknown> = {};
    try {
      json = (await res.json()) as Record<string, unknown>;
    } catch {
      json = {};
    }

    const ok = res.ok && json.success !== false;
    if (!ok) {
      const errMsg =
        typeof json.error === "string"
          ? json.error
          : `KitaDuta menolak request (HTTP ${res.status}).`;
      await logTxEvent({
        app: "KITADUTA",
        level: "ERROR",
        event: "KITADUTA_SYNC_FAILED",
        method: "POST",
        path: baseUrl + "/api/transaksi",
        status_code: res.status,
        duration_ms: Date.now() - startedAt,
        trx_hash: payload.trx_hash,
        kode_duta: payload.id_kode,
        lembaga: payload.lembaga,
        nominal: payload.nominal,
        message: errMsg,
        payload: { request: payload, response: json },
      });
      return {
        status: "FAILED",
        error: errMsg,
        http_status: res.status,
      };
    }

    const respData =
      json.data && typeof json.data === "object"
        ? (json.data as Record<string, unknown>)
        : undefined;

    await logTxEvent({
      app: "KITADUTA",
      level: typeof json.warning === "string" ? "WARN" : "INFO",
      event: "KITADUTA_SYNC_OK",
      method: "POST",
      path: baseUrl + "/api/transaksi",
      status_code: res.status,
      duration_ms: Date.now() - startedAt,
      trx_hash: payload.trx_hash,
      kode_duta: payload.id_kode,
      lembaga: payload.lembaga,
      nominal: payload.nominal,
      message:
        typeof json.message === "string"
          ? json.message
          : "Sinkronisasi ke KitaDuta berhasil",
      payload: { request: payload, response: json },
    });
    return {
      status: "SYNCED",
      target_table:
        typeof json.target_table === "string" ? json.target_table : undefined,
      daerah:
        typeof respData?.daerah === "string" ? respData.daerah : undefined,
      ref:
        typeof json.trx_hash === "string"
          ? json.trx_hash
          : typeof json.batchId === "string"
          ? json.batchId
          : undefined,
      message: typeof json.message === "string" ? json.message : undefined,
      warning: typeof json.warning === "string" ? json.warning : undefined,
      http_status: res.status,
    };
  } catch (err) {
    const msg = err instanceof Error ? err.message : "Gagal menghubungi KitaDuta";
    const isTimeout =
      err instanceof Error &&
      (err.name === "TimeoutError" || err.name === "AbortError");
    const errText = isTimeout ? `Timeout saat menghubungi ${baseUrl}.` : msg;
    await logTxEvent({
      app: "KITADUTA",
      level: "ERROR",
      event: "KITADUTA_SYNC_EXCEPTION",
      method: "POST",
      path: baseUrl + "/api/transaksi",
      duration_ms: Date.now() - startedAt,
      trx_hash: payload.trx_hash,
      kode_duta: payload.id_kode,
      lembaga: payload.lembaga,
      nominal: payload.nominal,
      message: errText,
      payload: { request: payload },
      error_stack: err instanceof Error ? err.stack || err.message : String(err),
    });
    return {
      status: "FAILED",
      error: errText,
    };
  }
}
