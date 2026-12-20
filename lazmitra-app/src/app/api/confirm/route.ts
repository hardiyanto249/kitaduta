import { logTxEvent, getClientActor } from "@/lib/tx-logger";
import { NextRequest, NextResponse } from "next/server";
import { parsePositiveNominal, requireAdminAuth } from "@/lib/admin-auth";
import { buildTrxHash } from "@/lib/etl";
import { pushTransaksiToKitaDuta } from "@/lib/kitaduta";
import { publishRealtimeEvent } from "@/lib/realtime";
import {
  commitImportedTransactions,
  getDb,
  getRelawanBySlug,
  setTransaksiKitaDutaSync,
  verifyOrAssignTransaction,
} from "@/lib/store";
import { Transaksi } from "@/lib/types";

/**
 * POST: Konfirmasi donasi manual dari Halaman Etalase Donatur (/p/[slug])
 * Agar donasi transfer bank manual langsung terikat ke relawan & tidak masuk No Name.
 */
export async function POST(req: NextRequest) {
  try {
    const body = await req.json();
    const slug = String(body.slug || "").trim();
    const namaDonatur = String(body.nama_donatur || "").trim() || "Hamba Allah";
    const programId = String(body.program_id || "sedekah").trim();
    const nominal = parsePositiveNominal(body.nominal);
    const rawLk = String(body.lk || "").trim().toUpperCase();
    const allowedLk = ["", "SPM", "ADARA", "MANDIRI"];
    if (!allowedLk.includes(rawLk)) {
      return NextResponse.json(
        { error: "Pilihan Lembaga Kemanusiaan (LK) tidak valid" },
        { status: 400 }
      );
    }
    const lk = rawLk;
    const catatan = String(body.catatan || "").trim();
    const tanggal =
      String(body.tanggal || "").trim() ||
      new Date().toISOString().slice(0, 10);

    if (!slug || nominal <= 0) {
      return NextResponse.json(
        { error: "Nominal donasi wajib diisi lebih dari 0" },
        { status: 400 }
      );
    }

    const relawan = await getRelawanBySlug(slug);
    if (!relawan || !relawan.laz_id) {
      return NextResponse.json(
        { error: "Relawan atau LAZ mitra tidak ditemukan" },
        { status: 404 }
      );
    }

    const db = await getDb();
    // Jika memilih LK (SPM / ADARA / MANDIRI), arahkan laz_id transaksi ke lembaga LK terkait
    // agar 1 user tetap 1 LAZ di master anggota, boleh banyak LK di transaksi tanpa double-counting.
    const lkToLazId: Record<string, string> = {
      SPM: "SPM",
      ADARA: "ADARA",
      MANDIRI: "MDR",
    };
    const mappedLkLazId = lk ? lkToLazId[lk] : "";
    const effectiveLazId =
      mappedLkLazId && db.laz.some((l) => l.laz_id === mappedLkLazId)
        ? mappedLkLazId
        : relawan.laz_id;

    const trxHash = buildTrxHash(
      effectiveLazId,
      tanggal,
      `${namaDonatur}-${Date.now()}`,
      nominal,
      relawan.kode_mitra || relawan.kode_wilayah
    );

    const tx: Transaksi = {
      trx_hash: trxHash,
      laz_id: effectiveLazId,
      periode_id: db.active_periode_id,
      kode_wilayah: relawan.kode_wilayah,
      kode_mitra_raw: relawan.kode_mitra || relawan.kode_wilayah,
      program_id: programId,
      jenis_raw: "Konfirmasi Manual via Bio Link",
      tanggal,
      nama_donatur: namaDonatur,
      nominal,
      lk,
      catatan: catatan || `Konfirmasi via lazmitra.my.id/p/${relawan.slug}`,
      sumber_data: "KONFIRMASI_MANUAL",
      status: "PERLU_CEK",
      created_at: new Date().toISOString(),
    };

    await commitImportedTransactions([tx]);
    return NextResponse.json({ ok: true, transaksi: tx });
  } catch (err) {
    await logTxEvent({
      app: "LAZMITRA",
      level: "ERROR",
      event: "API_CONFIRM_ERROR",
      method: req.method,
      path: "/api/confirm",
      status_code: 500,
      actor: getClientActor(req),
      message: err instanceof Error ? err.message : "Unhandled API error",
      error_stack: err instanceof Error ? err.stack || err.message : String(err),
    });
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal menyimpan konfirmasi" },
      { status: 500 }
    );
  }
}

/**
 * PATCH: Admin memverifikasi transaksi konfirmasi manual atau menetapkan relawan untuk No Name.
 */
export async function PATCH(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const body = await req.json();
    const trxHash = String(body.trx_hash || "").trim();
    const kodeWilayah = String(body.kode_wilayah || "").trim();
    const programId = body.program_id ? String(body.program_id) : undefined;

    if (!trxHash || !kodeWilayah) {
      return NextResponse.json(
        { error: "trx_hash dan kode_wilayah wajib diisi" },
        { status: 400 }
      );
    }

    const updated = await verifyOrAssignTransaction(
      trxHash,
      kodeWilayah,
      programId
    );
    if (!updated) {
      return NextResponse.json(
        { error: "Transaksi tidak ditemukan" },
        { status: 404 }
      );
    }
    const db = await getDb();
    const rel = db.relawan.find((r) => r.kode_wilayah === updated.kode_wilayah) || null;

    // Auto-push ke KitaDuta saat transaksi Bio Link diverifikasi menjadi VERIFIED
    let kitaduta = null;
    if (updated.status === "VERIFIED") {
      try {
        kitaduta = await pushTransaksiToKitaDuta(updated, rel);
        await setTransaksiKitaDutaSync(updated.trx_hash, {
          status: kitaduta.status,
          target_table: kitaduta.target_table || null,
          ref: kitaduta.ref || null,
          error: kitaduta.error || kitaduta.message || null,
        });
      } catch {
        // Jangan gagalkan verifikasi lokal bila pencatatan sync bermasalah
      }
    }

    publishRealtimeEvent({
      type: "VERIFY",
      timestamp: new Date().toISOString(),
      highlight: {
        kode_wilayah: updated.kode_wilayah,
        nama_relawan: rel?.nama || updated.kode_wilayah || "Relawan",
        group_name: rel?.group_name || "-",
        laz_id: updated.laz_id,
        nominal: updated.nominal,
        nama_donatur: updated.nama_donatur,
        sumber: updated.sumber_data,
      },
    });
    return NextResponse.json({ ok: true, transaksi: updated, kitaduta });
  } catch (err) {
    await logTxEvent({
      app: "LAZMITRA",
      level: "ERROR",
      event: "API_CONFIRM_ERROR",
      method: req.method,
      path: "/api/confirm",
      status_code: 500,
      actor: getClientActor(req),
      message: err instanceof Error ? err.message : "Unhandled API error",
      error_stack: err instanceof Error ? err.stack || err.message : String(err),
    });
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal verifikasi transaksi" },
      { status: 500 }
    );
  }
}
