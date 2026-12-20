import { NextRequest, NextResponse } from "next/server";
import { requireAdminAuth } from "@/lib/admin-auth";
import { publishRealtimeEvent } from "@/lib/realtime";
import { createLaz, deleteLaz, listLaz, updateLaz } from "@/lib/store";

export const dynamic = "force-dynamic";

export async function GET() {
  try {
    const laz = await listLaz();
    return NextResponse.json({ ok: true, laz });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal memuat Lembaga Mitra" },
      { status: 500 }
    );
  }
}

export async function POST(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const body = await req.json();
    const res = await createLaz({
      laz_id: body.laz_id,
      kode: body.kode,
      nama: body.nama,
      singkatan: body.singkatan,
      platform_nama: body.platform_nama,
      warna_hex: body.warna_hex,
      badge_bg: body.badge_bg,
      badge_text: body.badge_text,
      url_dashboard: body.url_dashboard,
      contoh_kode: body.contoh_kode,
      catatan_teknis: body.catatan_teknis,
      aktif: typeof body.aktif === "boolean" ? body.aktif : true,
      hitung_target_user:
        typeof body.hitung_target_user === "boolean"
          ? body.hitung_target_user
          : true,
      hitung_hak_salur:
        typeof body.hitung_hak_salur === "boolean"
          ? body.hitung_hak_salur
          : undefined,
      urutan: typeof body.urutan === "number" ? body.urutan : undefined,
    });
    if (!res.ok) {
      return NextResponse.json({ error: res.error }, { status: res.status || 400 });
    }
    return NextResponse.json({ ok: true, laz: res.laz }, { status: 201 });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal menambah Lembaga Mitra" },
      { status: 500 }
    );
  }
}

export async function PATCH(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const body = await req.json();
    const lazId = String(body.laz_id || "").trim();
    if (!lazId) {
      return NextResponse.json({ error: "laz_id wajib diisi" }, { status: 400 });
    }

    const res = await updateLaz(lazId, {
      kode: typeof body.kode === "string" ? body.kode : undefined,
      nama: typeof body.nama === "string" ? body.nama : undefined,
      singkatan: typeof body.singkatan === "string" ? body.singkatan : undefined,
      platform_nama:
        typeof body.platform_nama === "string" ? body.platform_nama : undefined,
      warna_hex: typeof body.warna_hex === "string" ? body.warna_hex : undefined,
      badge_bg: typeof body.badge_bg === "string" ? body.badge_bg : undefined,
      badge_text: typeof body.badge_text === "string" ? body.badge_text : undefined,
      url_dashboard:
        typeof body.url_dashboard === "string" ? body.url_dashboard : undefined,
      contoh_kode:
        typeof body.contoh_kode === "string" ? body.contoh_kode : undefined,
      catatan_teknis:
        typeof body.catatan_teknis === "string" ? body.catatan_teknis : undefined,
      aktif: typeof body.aktif === "boolean" ? body.aktif : undefined,
      hitung_target_user:
        typeof body.hitung_target_user === "boolean"
          ? body.hitung_target_user
          : undefined,
      hitung_hak_salur:
        typeof body.hitung_hak_salur === "boolean"
          ? body.hitung_hak_salur
          : undefined,
      urutan: typeof body.urutan === "number" ? body.urutan : undefined,
    });

    if (!res.ok) {
      return NextResponse.json({ error: res.error }, { status: res.status || 400 });
    }
    publishRealtimeEvent({ type: "CONFIG", timestamp: new Date().toISOString() });
    return NextResponse.json({ ok: true, laz: res.laz });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal memperbarui Lembaga Mitra" },
      { status: 500 }
    );
  }
}

export async function DELETE(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const { searchParams } = new URL(req.url);
    let lazId = String(searchParams.get("laz_id") || "").trim();
    if (!lazId) {
      try {
        const body = await req.json();
        lazId = String(body.laz_id || "").trim();
      } catch {
        // ignore empty body
      }
    }
    if (!lazId) {
      return NextResponse.json({ error: "laz_id wajib diisi" }, { status: 400 });
    }

    const res = await deleteLaz(lazId);
    if (!res.ok) {
      return NextResponse.json({ error: res.error }, { status: res.status || 400 });
    }
    return NextResponse.json({ ok: true });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal menghapus Lembaga Mitra" },
      { status: 500 }
    );
  }
}
