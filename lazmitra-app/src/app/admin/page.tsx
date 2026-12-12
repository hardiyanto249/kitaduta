import { getDb, getStorageMode, sanitizeDbForClient } from "@/lib/store";
import { AdminClient } from "@/components/AdminClient";

export const dynamic = "force-dynamic";

export default async function AdminPage() {
  const db = sanitizeDbForClient(await getDb());
  return (
    <AdminClient
      initialDb={db}
      mode={getStorageMode()}
    />
  );
}
