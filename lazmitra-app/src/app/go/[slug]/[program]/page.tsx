import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";
import { getDisplayLabel, resolveAffiliateUrl } from "@/lib/format";
import { getDb, getRelawanBySlug, recordClick } from "@/lib/store";
import { RedirectClient } from "@/components/RedirectClient";

export const dynamic = "force-dynamic";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string; program: string }>;
}): Promise<Metadata> {
  const { slug, program: programId } = await params;
  const relawan = await getRelawanBySlug(slug);
  const db = await getDb();
  const prog = db.program.find((p) => p.program_id === programId);
  const laz = relawan
    ? db.laz.find((l) => l.laz_id === relawan.laz_id)
    : null;

  if (!relawan || !prog) return { title: "Tautan Donasi ZISWAF" };

  const title = `${prog.nama} — ${laz?.nama || "LAZ Mitra"} (bersama ${getDisplayLabel(relawan)})`;
  return {
    title,
    description: prog.deskripsi,
    openGraph: {
      title,
      description: `${prog.deskripsi} Penyaluran resmi melalui ${laz?.nama || "LAZ Mitra"}.`,
      type: "website",
      siteName: "lazmitra.my.id",
    },
  };
}

export default async function SmartRedirectPage({
  params,
  searchParams,
}: {
  params: Promise<{ slug: string; program: string }>;
  searchParams: Promise<{ ch?: string; direct?: string }>;
}) {
  const { slug, program: programId } = await params;
  const sp = await searchParams;
  const channel = sp.ch || "direct";

  const relawan = await getRelawanBySlug(slug);
  if (!relawan) notFound();

  const db = await getDb();
  const prog = db.program.find((p) => p.program_id === programId);
  if (!prog) notFound();

  const laz = db.laz.find((l) => l.laz_id === relawan.laz_id);
  const targetUrl = resolveAffiliateUrl(relawan, prog.program_id, db.links);

  if (relawan.laz_id) {
    await recordClick(relawan.kode_wilayah, relawan.laz_id, prog.program_id, channel);
  }

  // Jika mode direct=1 (misal saat produksi tanpa halaman transit), langsung HTTP 307 redirect
  if (sp.direct === "1") {
    redirect(targetUrl);
  }

  return (
    <RedirectClient
      relawanNama={getDisplayLabel(relawan)}
      relawanSlug={relawan.slug}
      lazNama={laz?.nama || "LAZ Mitra"}
      lazColor={laz?.warna_hex || "#059669"}
      kodeMitra={relawan.kode_mitra || relawan.kode_wilayah}
      programNama={prog.nama}
      targetUrl={targetUrl}
      channel={channel}
    />
  );
}
