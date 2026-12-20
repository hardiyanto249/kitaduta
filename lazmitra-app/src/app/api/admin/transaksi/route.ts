import { logTxEvent, getClientActor } from "@/lib/tx-logger";
import { NextRequest, NextResponse } from "next/server";
import { parsePositiveNominal, requireAdminAuth } from "@/lib/admin-auth";
import { buildTrxHash } from "@/lib/etl";
import { publishRealtimeEvent } from "@/lib/realtime";
import {
  commitImportedTransactions,
  deleteTransaction,
  getDb,
  setTransaksiKitaDutaSync,
  updateTransaction,
} from "@/lib/store";
import { Relawan, Transaksi } from "@/lib/types";
import {
  KitaDutaSyncResult,
  pushTransaksiToKitaDuta,
} from "@/lib/kitaduta";
import {
  deleteSpecialTransaction,
  getKitadutaPool,
  updateSpecialTransaction,
} from "@/lib/kitaduta-pg";

export const dynamic = "force-dynamic";

/**
 * Kirim transaksi ke Portal Duta Zakat (KitaDuta) hanya jika status VERIFIED,
 * lalu simpan jejak sinkronisasinya agar tidak terkirim dobel.
 */
async function syncKitaDuta(
  tx: Transaksi,
  relawan: Relawan | null
): Promise<KitaDutaSyncResult> {
  const result = await pushTransaksiToKitaDuta(tx, relawan);

  try {
    await setTransaksiKitaDutaSync(tx.trx_hash, {
      status: result.status,
      target_table: result.target_table || null,
      ref: result.ref || null,
      error: result.error || result.message || null,
    });
  } catch {
    // Kegagalan mencatat jejak sinkronisasi tidak boleh membatalkan transaksi lokal
  }

  return result;
}

/**
 * POST /api/admin/transaksi
 * Input transaksi manual langsung oleh Admin (untuk user yang setor mandiri / lapor manual).
 * Default status: VERIFIED, dan langsung broadcast ke /live via SSE.
 */
export async function POST(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const body = await req.json();
    const kodeWilayah = String(body.kode_wilayah || "").trim();
    const nominal = parsePositiveNominal(body.nominal);
    const programId = String(body.program_id || "sedekah").trim();
    const namaDonatur =
      String(body.nama_donatur || "").trim() || "Hamba Allah";
    const tanggal =
      String(body.tanggal || "").trim() || new Date().toISOString().slice(0, 10);
    const catatan = String(body.catatan || "").trim();
    const status: Transaksi["status"] =
      body.status === "PERLU_CEK" ? "PERLU_CEK" : "VERIFIED";

    if (!kodeWilayah) {
      return NextResponse.json(
        { error: "Duta Zakat / User wajib dipilih" },
        { status: 400 }
      );
    }
    if (!nominal || nominal <= 0) {
      return NextResponse.json(
        { error: "Nominal wajib diisi lebih dari 0" },
        { status: 400 }
      );
    }

    const db = await getDb();
    const relawan = db.relawan.find((r) => r.kode_wilayah === kodeWilayah);
    if (!relawan) {
      return NextResponse.json(
        { error: "Data Duta Zakat tidak ditemukan" },
        { status: 404 }
      );
    }

    const chosenLazId = String(body.laz_id || relawan.laz_id || "").trim();
    const lazObj = db.laz.find((l) => l.laz_id === chosenLazId);
    if (!lazObj) {
      return NextResponse.json(
        { error: "Lembaga Mitra (LAZ / LK) wajib dipilih" },
        { status: 400 }
      );
    }

    const progObj = db.program.find((p) => p.program_id === programId);
    if (!progObj) {
      return NextResponse.json(
        { error: "Program ZISWAF tidak valid" },
        { status: 400 }
      );
    }

    // Jika lembaga tujuan adalah LK (ADARA / SPM / MDR), isi otomatis kolom lk
    const lazToLk: Record<string, string> = {
      SPM: "SPM",
      ADARA: "ADARA",
      MDR: "MANDIRI",
    };
    const lk =
      String(body.lk || "").trim().toUpperCase() || lazToLk[lazObj.laz_id] || "";

    const trxHash = buildTrxHash(
      lazObj.laz_id,
      tanggal,
      `${namaDonatur}-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      nominal,
      relawan.kode_mitra || relawan.kode_wilayah
    );

    const tx: Transaksi = {
      trx_hash: trxHash,
      laz_id: lazObj.laz_id,
      periode_id: db.active_periode_id,
      kode_wilayah: relawan.kode_wilayah,
      kode_mitra_raw: relawan.kode_mitra || relawan.kode_wilayah,
      program_id: progObj.program_id,
      jenis_raw: progObj.nama,
      tanggal,
      nama_donatur: namaDonatur,
      nominal,
      lk,
      daerah:
        String(body.daerah || relawan.daerah || "Wilayah Banten").trim() ||
        "Wilayah Banten",
      catatan: catatan || "Input manual oleh Admin (setoran mandiri)",
      sumber_data: "KONFIRMASI_MANUAL",
      status,
      created_at: new Date().toISOString(),
    };

    const result = await commitImportedTransactions([tx]);
    let kitaduta: KitaDutaSyncResult | null = null;

    // Hanya transaksi baru yang benar-benar masuk (inserted) & VERIFIED yang dikirim ke KitaDuta
    if (result.inserted > 0 && status === "VERIFIED") {
      kitaduta = await syncKitaDuta(tx, relawan);
    }

    if (result.inserted > 0 && status === "VERIFIED") {
      publishRealtimeEvent({
        type: "VERIFY",
        timestamp: new Date().toISOString(),
        highlight: {
          kode_wilayah: relawan.kode_wilayah,
          nama_relawan: relawan.nama,
          group_name: relawan.group_name || "-",
          laz_id: tx.laz_id,
          nominal: tx.nominal,
          nama_donatur: tx.nama_donatur,
          sumber: "INPUT_ADMIN",
        },
      });
    }

    return NextResponse.json(
      { ok: true, transaksi: tx, kitaduta },
      { status: 201 }
    );
  } catch (err) {
    await logTxEvent({
      app: "LAZMITRA",
      level: "ERROR",
      event: "API_ADMIN_TRANSAKSI_ERROR",
      method: req.method,
      path: "/api/admin/transaksi",
      status_code: 500,
      actor: getClientActor(req),
      message: err instanceof Error ? err.message : "Unhandled API error",
      error_stack: err instanceof Error ? err.stack || err.message : String(err),
    });
    return NextResponse.json(
      {
        error:
          err instanceof Error
            ? err.message
            : "Gagal menyimpan transaksi manual admin",
      },
      { status: 500 }
    );
  }
}

/**
 * PATCH /api/admin/transaksi
 * Koreksi / Edit transaksi user oleh Admin.
 */
export async function PATCH(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const body = await req.json();
    const trxHash = String(body.trx_hash || "").trim();
    if (!trxHash) {
      return NextResponse.json(
        { error: "trx_hash wajib diisi" },
        { status: 400 }
      );
    }

    const db = await getDb();
    const patch: Partial<Transaksi> = {};

    if (typeof body.kode_wilayah === "string") {
      const kw = body.kode_wilayah.trim();
      if (kw) {
        const rel = db.relawan.find((r) => r.kode_wilayah === kw);
        if (!rel) {
          return NextResponse.json(
            { error: "Duta Zakat tidak ditemukan" },
            { status: 404 }
          );
        }
        patch.kode_wilayah = rel.kode_wilayah;
        patch.kode_mitra_raw = rel.kode_mitra || rel.kode_wilayah;
      } else {
        patch.kode_wilayah = null;
      }
    }

    if (typeof body.laz_id === "string" && body.laz_id.trim()) {
      const lazId = body.laz_id.trim();
      if (!db.laz.some((l) => l.laz_id === lazId)) {
        return NextResponse.json(
          { error: "Lembaga Mitra tidak valid" },
          { status: 400 }
        );
      }
      patch.laz_id = lazId;
      const lazToLk: Record<string, string> = {
        SPM: "SPM",
        ADARA: "ADARA",
        MDR: "MANDIRI",
      };
      patch.lk =
        typeof body.lk === "string"
          ? body.lk.trim().toUpperCase()
          : lazToLk[lazId] || "";
    }

    if (typeof body.program_id === "string" && body.program_id.trim()) {
      const prog = db.program.find((p) => p.program_id === body.program_id.trim());
      if (!prog) {
        return NextResponse.json(
          { error: "Program ZISWAF tidak valid" },
          { status: 400 }
        );
      }
      patch.program_id = prog.program_id;
      patch.jenis_raw = prog.nama;
    }

    if (body.nominal !== undefined) {
      const nominal = parsePositiveNominal(body.nominal);
      if (!nominal || nominal <= 0) {
        return NextResponse.json(
          { error: "Nominal harus lebih dari 0" },
          { status: 400 }
        );
      }
      patch.nominal = nominal;
    }

    if (typeof body.tanggal === "string" && body.tanggal.trim()) {
      patch.tanggal = body.tanggal.trim();
    }
    if (typeof body.nama_donatur === "string") {
      patch.nama_donatur = body.nama_donatur.trim() || "Hamba Allah";
    }
    if (typeof body.catatan === "string") {
      patch.catatan = body.catatan.trim();
    }
    if (body.status === "VERIFIED" || body.status === "PERLU_CEK") {
      patch.status = body.status;
    }

    const updated = await updateTransaction(trxHash, patch);
    if (!updated) {
      return NextResponse.json(
        { error: "Transaksi tidak ditemukan" },
        { status: 404 }
      );
    }

    // Jika koreksi admin membuat transaksi menjadi VERIFIED dan belum pernah
    // terkirim ke KitaDuta, kirim sekarang; jika sudah pernah tersinkronisasi,
    // perbarui langsung baris terkait di kitadutazakat.transaksi_khusus (Opsi A).
    let kitaduta: KitaDutaSyncResult | null = null;
    if (
      updated.status === "VERIFIED" &&
      updated.kitaduta_sync_status !== "SYNCED"
    ) {
      const relawan =
        db.relawan.find((r) => r.kode_wilayah === updated.kode_wilayah) || null;
      kitaduta = await syncKitaDuta(updated, relawan);
    } else {
      const kdPool = getKitadutaPool();
      if (kdPool) {
        try {
          const targetRef = updated.kitaduta_sync_ref || trxHash;
          let kdUpdated = await updateSpecialTransaction(kdPool, trxHash, updated);
          if (!kdUpdated && targetRef && targetRef !== trxHash) {
            kdUpdated = await updateSpecialTransaction(kdPool, targetRef, updated);
          }
          if (kdUpdated) {
            kitaduta = {
              status: "SYNCED",
              target_table: "transaksi_khusus",
              ref: kdUpdated.trx_hash,
              message: "Perubahan transaksi berhasil disinkronkan ke KitaDuta.",
            };
          }
        } catch (syncErr) {
          await logTxEvent({
            app: "LAZMITRA",
            level: "WARN",
            event: "KITADUTA_UPDATE_SYNC_FAILED",
            method: "PATCH",
            path: "/api/admin/transaksi",
            trx_hash: trxHash,
            message:
              syncErr instanceof Error
                ? syncErr.message
                : "Gagal menyinkronkan edit transaksi ke KitaDuta",
          });
        }
      }
    }

    publishRealtimeEvent({
      type: "VERIFY",
      timestamp: new Date().toISOString(),
    });

    return NextResponse.json({ ok: true, transaksi: updated, kitaduta });
  } catch (err) {
    await logTxEvent({
      app: "LAZMITRA",
      level: "ERROR",
      event: "API_ADMIN_TRANSAKSI_ERROR",
      method: req.method,
      path: "/api/admin/transaksi",
      status_code: 500,
      actor: getClientActor(req),
      message: err instanceof Error ? err.message : "Unhandled API error",
      error_stack: err instanceof Error ? err.stack || err.message : String(err),
    });
    return NextResponse.json(
      {
        error:
          err instanceof Error ? err.message : "Gagal mengedit transaksi",
      },
      { status: 500 }
    );
  }
}

/**
 * DELETE /api/admin/transaksi?trx_hash=...
 * Hapus transaksi oleh Admin.
 */
export async function DELETE(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const { searchParams } = new URL(req.url);
    let trxHash = String(searchParams.get("trx_hash") || "").trim();
    if (!trxHash) {
      try {
        const body = await req.json();
        trxHash = String(body.trx_hash || "").trim();
      } catch {
        // ignore empty body
      }
    }
    if (!trxHash) {
      return NextResponse.json(
        { error: "trx_hash wajib diisi" },
        { status: 400 }
      );
    }

    const dbBeforeDelete = await getDb();
    const existingTx =
      dbBeforeDelete.transaksi.find((t) => t.trx_hash === trxHash) || null;

    const deleted = await deleteTransaction(trxHash);
    if (!deleted) {
      return NextResponse.json(
        { error: "Transaksi tidak ditemukan" },
        { status: 404 }
      );
    }

    // Sinkronkan penghapusan ke kitadutazakat.transaksi_khusus agar tidak tertinggal (Opsi A)
    let kitadutaDeleted = false;
    const kdPool = getKitadutaPool();
    if (kdPool) {
      try {
        kitadutaDeleted = await deleteSpecialTransaction(kdPool, trxHash);
        const ref = existingTx?.kitaduta_sync_ref;
        if (!kitadutaDeleted && ref && ref !== trxHash) {
          kitadutaDeleted = await deleteSpecialTransaction(kdPool, ref);
        }
      } catch (syncErr) {
        await logTxEvent({
          app: "LAZMITRA",
          level: "WARN",
          event: "KITADUTA_DELETE_SYNC_FAILED",
          method: "DELETE",
          path: "/api/admin/transaksi",
          trx_hash: trxHash,
          message:
            syncErr instanceof Error
              ? syncErr.message
              : "Gagal menyinkronkan hapus transaksi ke KitaDuta",
        });
      }
    }

    publishRealtimeEvent({
      type: "VERIFY",
      timestamp: new Date().toISOString(),
    });

    return NextResponse.json({ ok: true, kitaduta_deleted: kitadutaDeleted });
  } catch (err) {
    await logTxEvent({
      app: "LAZMITRA",
      level: "ERROR",
      event: "API_ADMIN_TRANSAKSI_ERROR",
      method: req.method,
      path: "/api/admin/transaksi",
      status_code: 500,
      actor: getClientActor(req),
      message: err instanceof Error ? err.message : "Unhandled API error",
      error_stack: err instanceof Error ? err.stack || err.message : String(err),
    });
    return NextResponse.json(
      {
        error:
          err instanceof Error ? err.message : "Gagal menghapus transaksi",
      },
      { status: 500 }
    );
  }
}
