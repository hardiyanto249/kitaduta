import { getDb, getStorageMode, sanitizeDbForClient } from "@/lib/store";
import { AdminClient } from "@/components/AdminClient";
import { AdminAuthGate } from "@/components/AdminAuthGate";

export const dynamic = "force-dynamic";

export default async function AdminPage() {
  const db = sanitizeDbForClient(await getDb());
  return (
    <AdminAuthGate>
      <AdminClient
        initialDb={db}
        mode={getStorageMode()}
      />
    </AdminAuthGate>
  );
}
