import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getDisplayLabel } from "@/lib/format";
import { getDb, getRelawanBySlug, sanitizeRelawanForClient } from "@/lib/store";
import { BioLinkClient } from "@/components/BioLinkClient";

export const dynamic = "force-dynamic";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const relawan = await getRelawanBySlug(slug);
  if (!relawan) return { title: "Halaman Tidak Ditemukan" };
  const db = await getDb();
  const laz = db.laz.find((l) => l.laz_id === relawan.laz_id);
  const title = `Berbagi ZISWAF Bersama ${getDisplayLabel(relawan)} (${laz?.nama || "LAZ Mitra"})`;
  const description =
    "Tunaikan Zakat Fitrah, Zakat Maal, Zakat Profesi, Fidyah, Infak Terikat, Sedekah & Bantuan Dunia Islam secara resmi dan transparan.";

  return {
    title,
    description,
    openGraph: {
      title,
      description,
      type: "website",
      siteName: "lazmitra.my.id",
    },
  };
}

export default async function BioLinkPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const relawan = await getRelawanBySlug(slug);
  if (!relawan) notFound();

  const db = await getDb();
  const laz = db.laz.find((l) => l.laz_id === relawan.laz_id) || null;
  const activePeriode =
    db.periode.find((p) => p.periode_id === db.active_periode_id) ||
    db.periode[0];

  return (
    <BioLinkClient
      relawan={sanitizeRelawanForClient(relawan)}
      laz={laz}
      programs={db.program.filter((p) => p.aktif)}
      activePeriodeNama={activePeriode?.nama || "Ramadhan 1448 H"}
    />
  );
}
