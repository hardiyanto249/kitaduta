import { buildLiveSnapshot } from "@/lib/realtime";
import { LiveRaceClient } from "@/components/LiveRaceClient";

export const dynamic = "force-dynamic";

export const metadata = {
  title: "Live Arena Fastabiqul Khairat | LAZMitra Wilayah",
  description:
    "Pergerakan penghimpunan ZISWAF secara realtime untuk setiap Duta Zakat dan Group Wilayah.",
};

export default async function LivePage() {
  const initialSnapshot = await buildLiveSnapshot();
  return <LiveRaceClient initialSnapshot={initialSnapshot} />;
}
