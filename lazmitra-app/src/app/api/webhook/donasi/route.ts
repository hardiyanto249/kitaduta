import { logTxEvent, getClientActor } from "@/lib/tx-logger";
import { NextRequest, NextResponse } from "next/server";
import { buildTrxHash, matchRelawan, normalizeProgramId } from "@/lib/etl";
import { publishRealtimeEvent } from "@/lib/realtime";
import { commitImportedTransactions, getDb } from "@/lib/store";
import { Transaksi } from "@/lib/types";

export const dynamic = "force-dynamic";

/**
 * POST /api/webhook/donasi
 * Menerima notifikasi donasi realtime dari LAZ, payment gateway, n8n, atau simulasi live.
 * Setelah tersimpan ke database, langsung mem-broadcast ke seluruh klien /live via SSE.
 */
export async function POST(req: NextRequest) {
  try {
    const requiredSecret = process.env.WEBHOOK_SECRET?.trim();
    if (requiredSecret) {
      const provided =
        req.headers.get("x-webhook-secret") ||
        req.headers.get("authorization")?.replace(/^Bearer\s+/i, "") ||
        "";
      if (provided !== requiredSecret) {
        return NextResponse.json(
          { error: "Webhook secret tidak valid" },
          { status: 401 }
        );
      }
    }

    const body = await req.json();
    const db = await getDb();

    const nominal = Number(String(body.nominal || "0").replace(/[^\d]/g, ""));
    if (!nominal || nominal <= 0) {
      return NextResponse.json(
        { error: "nominal wajib diisi lebih dari 0" },
        { status: 400 }
      );
    }

    const rawLk = String(body.lk || "").trim().toUpperCase();
    const lkToLaz: Record<string, string> = {
      SPM: "SPM",
      ADARA: "ADARA",
      MANDIRI: "MDR",
    };

    const rawKode = String(
      body.kode_wilayah || body.kode_mitra || body.slug || body.relawan || ""
    ).trim();

    let matchedRelawan =
      db.relawan.find(
        (r) =>
          rawKode &&
          (r.kode_wilayah.toLowerCase() === rawKode.toLowerCase() ||
            r.kode_mitra.toLowerCase() === rawKode.toLowerCase() ||
            r.slug.toLowerCase() === rawKode.toLowerCase() ||
            (r.auth_user || "").toLowerCase() === rawKode.toLowerCase())
      ) || null;

    let lazId = String(body.laz_id || "").trim().toUpperCase();
    if (rawLk && lkToLaz[rawLk]) {
      lazId = lkToLaz[rawLk];
    } else if (!lazId && matchedRelawan?.laz_id) {
      lazId = matchedRelawan.laz_id;
    } else if (!lazId) {
      lazId = db.laz[0]?.laz_id || "HARFA";
    }

    // Jika belum ketemu langsung, gunakan mesin auto-match 3 lapis
    if (!matchedRelawan) {
      const matched = matchRelawan(lazId, rawKode, nominal, db.relawan);
      matchedRelawan = matched.relawan;
    }

    if (!db.laz.some((l) => l.laz_id === lazId)) {
      return NextResponse.json(
        { error: `Lembaga Mitra "${lazId}" tidak ditemukan` },
        { status: 400 }
      );
    }

    const namaDonatur =
      String(body.nama_donatur || body.donatur || "Hamba Allah").trim() ||
      "Hamba Allah";
    const jenisRaw = String(body.jenis_raw || body.jenis || "Donasi Webhook").trim();
    const catatan = String(body.catatan || "Masuk realtime via Webhook").trim();
    const programId =
      body.program_id && db.program.some((p) => p.program_id === body.program_id)
        ? String(body.program_id)
        : normalizeProgramId(jenisRaw, catatan);
    const tanggal =
      String(body.tanggal || "").trim() || new Date().toISOString().slice(0, 10);

    const status: Transaksi["status"] =
      body.status === "PERLU_CEK"
        ? "PERLU_CEK"
        : matchedRelawan
        ? "VERIFIED"
        : "PERLU_CEK";

    const trxHash =
      String(body.trx_hash || "").trim() ||
      buildTrxHash(
        lazId,
        tanggal,
        `${namaDonatur}-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
        nominal,
        rawKode || matchedRelawan?.kode_mitra || ""
      );

    const tx: Transaksi = {
      trx_hash: trxHash,
      laz_id: lazId,
      periode_id: db.active_periode_id,
      kode_wilayah: matchedRelawan ? matchedRelawan.kode_wilayah : null,
      kode_mitra_raw: rawKode || matchedRelawan?.kode_mitra || "",
      program_id: programId,
      jenis_raw: jenisRaw,
      tanggal,
      nama_donatur: namaDonatur,
      nominal,
      lk: rawLk,
      daerah:
        String(body.daerah || matchedRelawan?.daerah || "Wilayah Banten").trim() ||
        "Wilayah Banten",
      catatan,
      sumber_data: "WEBHOOK",
      status,
      created_at: new Date().toISOString(),
    };

    const result = await commitImportedTransactions([tx]);

    if (result.inserted > 0) {
      publishRealtimeEvent({
        type: "WEBHOOK",
        timestamp: new Date().toISOString(),
        highlight: {
          kode_wilayah: tx.kode_wilayah,
          nama_relawan: matchedRelawan?.nama || "No Name",
          group_name: matchedRelawan?.group_name || "-",
          laz_id: tx.laz_id,
          nominal: tx.nominal,
          nama_donatur: tx.nama_donatur,
          sumber: "WEBHOOK",
        },
      });
    }

    return NextResponse.json(
      {
        ok: true,
        inserted: result.inserted,
        skipped: result.skipped,
        transaksi: tx,
        matched_relawan: matchedRelawan
          ? {
              kode_wilayah: matchedRelawan.kode_wilayah,
              nama: matchedRelawan.nama,
              group_name: matchedRelawan.group_name || "",
            }
          : null,
      },
      { status: 201 }
    );
  } catch (err) {
    await logTxEvent({
      app: "LAZMITRA",
      level: "ERROR",
      event: "API_WEBHOOK_ERROR",
      method: req.method,
      path: "/api/webhook/donasi",
      status_code: 500,
      actor: getClientActor(req),
      message: err instanceof Error ? err.message : "Unhandled API error",
      error_stack: err instanceof Error ? err.stack || err.message : String(err),
    });
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal memproses webhook" },
      { status: 500 }
    );
  }
}
