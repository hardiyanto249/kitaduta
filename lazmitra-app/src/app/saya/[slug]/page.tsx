import { notFound } from "next/navigation";
import { getDb, getRelawanBySlug, sanitizeRelawanForClient } from "@/lib/store";
import { PortalClient } from "@/components/PortalClient";

export const dynamic = "force-dynamic";

export default async function PortalRelawanPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const relawan = await getRelawanBySlug(slug);
  if (!relawan) notFound();

  const db = await getDb();
  const laz = db.laz.find((l) => l.laz_id === relawan.laz_id) || null;
  const targetIndividu = db.target_user_nominal ?? 10000000;
  const activePeriode =
    db.periode.find((p) => p.periode_id === db.active_periode_id) ||
    db.periode[0];

  const myTrx = db.transaksi.filter(
    (t) => t.kode_wilayah === relawan.kode_wilayah
  );
  const myClicks = db.clicks.filter(
    (c) => c.kode_wilayah === relawan.kode_wilayah
  );

  return (
    <PortalClient
      relawan={sanitizeRelawanForClient(relawan)}
      laz={laz}
      programs={db.program}
      links={db.links}
      transaksi={myTrx}
      clicks={myClicks}
      activePeriodeNama={activePeriode?.nama || "Ramadhan 1448 H"}
      targetIndividu={targetIndividu}
    />
  );
}
