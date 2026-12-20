import { NextRequest, NextResponse } from "next/server";
import { requireAdminAuth } from "@/lib/admin-auth";
import { publishRealtimeEvent } from "@/lib/realtime";
import {
  setActivePeriode,
  setTargetUserNominal,
  updateProgramConfig,
  upsertLinkTemplate,
} from "@/lib/store";
import { LazId } from "@/lib/types";

export async function PATCH(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const body = await req.json();

    if (body.active_periode_id) {
      await setActivePeriode(String(body.active_periode_id));
      return NextResponse.json({ ok: true });
    }

    if (body.target_user_nominal !== undefined) {
      const val = Number(body.target_user_nominal);
      if (Number.isNaN(val) || val < 0) {
        return NextResponse.json(
          { error: "Nominal target user tidak valid" },
          { status: 400 }
        );
      }
      await setTargetUserNominal(val);
      publishRealtimeEvent({ type: "CONFIG", timestamp: new Date().toISOString() });
      return NextResponse.json({ ok: true, target_user_nominal: Math.round(val) });
    }

    const programId = String(body.program_id || "").trim();
    if (!programId) {
      return NextResponse.json(
        { error: "program_id wajib diisi" },
        { status: 400 }
      );
    }

    const patch: Record<string, unknown> = {};
    if (typeof body.aktif === "boolean") patch.aktif = body.aktif;
    if (typeof body.nama === "string") patch.nama = body.nama.trim();
    if (typeof body.deskripsi === "string") patch.deskripsi = body.deskripsi.trim();
    if (typeof body.template_wa === "string") patch.template_wa = body.template_wa;
    if (typeof body.template_ig === "string") patch.template_ig = body.template_ig;

    const updated = await updateProgramConfig(programId, patch);
    if (!updated) {
      return NextResponse.json(
        { error: "Program tidak ditemukan" },
        { status: 404 }
      );
    }
    return NextResponse.json({ ok: true, program: updated });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal update program" },
      { status: 500 }
    );
  }
}

export async function PUT(req: NextRequest) {
  const denied = requireAdminAuth(req);
  if (denied) return denied;
  try {
    const body = await req.json();
    const programId = String(body.program_id || "").trim();
    const lazId = String(body.laz_id || "").trim() as LazId;
    const urlTemplate = String(body.url_template || "").trim();

    if (!programId || !lazId || !urlTemplate) {
      return NextResponse.json(
        { error: "program_id, laz_id, dan url_template wajib diisi" },
        { status: 400 }
      );
    }

    const entry = await upsertLinkTemplate(programId, lazId, urlTemplate);
    return NextResponse.json({ ok: true, link: entry });
  } catch (err) {
    return NextResponse.json(
      { error: err instanceof Error ? err.message : "Gagal update link template" },
      { status: 500 }
    );
  }
}
