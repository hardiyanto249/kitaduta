import { NextRequest, NextResponse } from "next/server";
import { updateRelawanDisplayName } from "@/lib/store";

export async function POST(req: NextRequest) {
  try {
    const body = await req.json();
    const slugOrKode = String(body.slug || body.kode_wilayah || "").trim();
    const username = String(body.username || "").trim();
    const password = String(body.password || "").trim();
    const displayName = String(body.display_name ?? "").trim();

    if (!slugOrKode) {
      return NextResponse.json(
        { error: "Identitas akun tidak ditemukan." },
        { status: 400 }
      );
    }
    if (!username || !password) {
      return NextResponse.json(
        { error: "Username dan Password (dari kolom KODE) wajib diisi." },
        { status: 400 }
      );
    }
    if (displayName.length > 80) {
      return NextResponse.json(
        { error: "Nama tampilan maksimal 80 karakter." },
        { status: 400 }
      );
    }

    const res = await updateRelawanDisplayName(
      slugOrKode,
      username,
      password,
      displayName
    );
    if (!res.ok) {
      return NextResponse.json(
        { error: res.error || "Gagal memperbarui nama tampilan." },
        { status: res.status || 401 }
      );
    }

    return NextResponse.json({
      ok: true,
      message: displayName
        ? `Nama tampilan berhasil diubah menjadi "${displayName}".`
        : "Nama tampilan dikembalikan ke Kode User.",
      relawan: res.relawan,
    });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Terjadi kesalahan server." },
      { status: 500 }
    );
  }
}
