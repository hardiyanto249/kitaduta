import { getDb, getStorageMode, sanitizeDbForClient } from "@/lib/store";
import { HomeClient } from "@/components/HomeClient";

export const dynamic = "force-dynamic";

export default async function HomePage() {
  const db = sanitizeDbForClient(await getDb());
  const verified = db.transaksi.filter((t) => t.status === "VERIFIED");
  const totalPerolehan = verified.reduce((sum, t) => sum + t.nominal, 0);
  const activePeriode =
    db.periode.find((p) => p.periode_id === db.active_periode_id) ||
    db.periode[0];

  return (
    <HomeClient
      relawan={db.relawan}
      lazList={db.laz}
      totalPerolehan={totalPerolehan}
      totalTransaksi={verified.length}
      activePeriodeNama={activePeriode?.nama || "Ramadhan 1448 H"}
      mode={getStorageMode()}
    />
  );
}
