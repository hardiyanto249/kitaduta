import { getDb, getStorageMode, sanitizeDbForClient } from "@/lib/store";
import { resolveKitaDutaConfig } from "@/lib/kitaduta";
import { AdminInputClient } from "@/components/AdminInputClient";
import { AdminAuthGate } from "@/components/AdminAuthGate";

export const dynamic = "force-dynamic";

export const metadata = {
  title: "Input Manual Admin | LAZMitra Wilayah",
  description:
    "Form input setoran manual oleh Admin untuk Duta Zakat yang setor mandiri (default terverifikasi).",
};

export default async function AdminInputPage() {
  const db = sanitizeDbForClient(await getDb());
  const kdConfig = await resolveKitaDutaConfig();
  return (
    <AdminAuthGate>
      <AdminInputClient
        initialDb={db}
        mode={getStorageMode()}
        kitadutaEnabled={kdConfig.enabled}
        kitadutaUrl={kdConfig.baseUrl}
      />
    </AdminAuthGate>
  );
}
