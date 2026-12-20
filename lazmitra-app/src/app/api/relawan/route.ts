import { NextRequest, NextResponse } from "next/server";
import { requireAdminAuth } from "@/lib/admin-auth";
import { getDb, upsertRelawan } from "@/lib/store";
import { LazId } from "@/lib/types";

export async function PATCH(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const body = await req.json();
    const kodeWilayah = String(body.kode_wilayah || "").trim();
    if (!kodeWilayah) {
      return NextResponse.json(
        { error: "kode_wilayah wajib diisi" },
        { status: 400 }
      );
    }

    const db = await getDb();
    const allowedLaz = new Set<string>(["", ...db.laz.map((l) => l.laz_id)]);
    const lazId = String(body.laz_id ?? "").trim() as LazId | "";
    if (!allowedLaz.has(lazId)) {
      return NextResponse.json({ error: "Lembaga Mitra tidak valid" }, { status: 400 });
    }

    const updated = await upsertRelawan(kodeWilayah, {
      laz_id: lazId,
      kode_mitra: String(body.kode_mitra ?? "").trim(),
      kode_unik: Number(body.kode_unik || 0),
      no_wa: String(body.no_wa ?? "").trim(),
    });

    if (!updated) {
      return NextResponse.json(
        { error: "Relawan tidak ditemukan" },
        { status: 404 }
      );
    }
    return NextResponse.json({ ok: true, relawan: updated });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal memperbarui data" },
      { status: 500 }
    );
  }
}
