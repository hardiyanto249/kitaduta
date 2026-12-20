import { NextRequest, NextResponse } from "next/server";
import { requireAdminAuth } from "@/lib/admin-auth";
import { parseLazSpreadsheet, SAMPLE_CSV_BY_LAZ } from "@/lib/etl";
import { publishRealtimeEvent } from "@/lib/realtime";
import { commitImportedTransactions, getDb } from "@/lib/store";
import { LazId, ParsedImportRow, Transaksi } from "@/lib/types";

export async function POST(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const contentType = req.headers.get("content-type") || "";
    const db = await getDb();
    const existingHashes = new Set(db.transaksi.map((t) => t.trx_hash));

    // Mode 1: Upload File CSV/Excel (multipart/form-data) -> Preview
    if (contentType.includes("multipart/form-data")) {
      const formData = await req.formData();
      const lazId = String(formData.get("laz_id") || "HARFA") as LazId;
      const file = formData.get("file");
      if (!file || !(file instanceof File)) {
        return NextResponse.json(
          { error: "File CSV/Excel tidak ditemukan" },
          { status: 400 }
        );
      }
      const buffer = await file.arrayBuffer();
      const rows = parseLazSpreadsheet(buffer, lazId, db.relawan, existingHashes);
      return NextResponse.json({ ok: true, rows });
    }

    // Mode 2 & 3: JSON body (sample preview ATAU commit transaksi)
    const body = await req.json();

    if (body.action === "sample") {
      const lazId = String(body.laz_id || "HARFA") as LazId;
      const csvText =
        SAMPLE_CSV_BY_LAZ[lazId] ||
        `Tanggal,Nama,Nominal,Jenis,Catatan,Relawan\n2027-02-18,Hamba Allah,500000,Bantuan Dunia Islam,Sampel ${lazId},${lazId}_001\n2027-02-19,Ibu Aminah,250000,Sedekah,Transfer manual,`;
      const encoder = new TextEncoder();
      const bytes = encoder.encode(csvText);
      const buffer = bytes.buffer.slice(
        bytes.byteOffset,
        bytes.byteOffset + bytes.byteLength
      );
      const rows = parseLazSpreadsheet(buffer, lazId, db.relawan, existingHashes);
      return NextResponse.json({ ok: true, rows });
    }

    if (body.action === "commit") {
      const rows = (body.rows || []) as ParsedImportRow[];
      const toInsert: Transaksi[] = rows
        .filter((r) => !r.is_duplicate && r.nominal > 0)
        .map((r) => ({
          trx_hash: r.trx_hash,
          laz_id: r.laz_id,
          periode_id: db.active_periode_id,
          kode_wilayah: r.matched_kode_wilayah,
          kode_mitra_raw: r.kode_mitra_raw,
          program_id: r.program_id,
          jenis_raw: r.jenis_raw,
          tanggal: r.tanggal,
          nama_donatur: r.nama_donatur,
          nominal: r.nominal,
          catatan: r.catatan,
          sumber_data: "CSV_LAZ",
          status: r.matched_kode_wilayah ? "VERIFIED" : "PERLU_CEK",
          created_at: new Date().toISOString(),
        }));

      const result = await commitImportedTransactions(toInsert);
      if (result.inserted > 0) {
        publishRealtimeEvent({
          type: "IMPORT",
          timestamp: new Date().toISOString(),
        });
      }
      return NextResponse.json({ ok: true, ...result });
    }

    return NextResponse.json({ error: "Aksi tidak dikenali" }, { status: 400 });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal memproses file" },
      { status: 500 }
    );
  }
}
