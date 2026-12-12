import { NextResponse } from "next/server";
import { buildPanziswilWorkbook } from "@/lib/export-excel";
import { getDb } from "@/lib/store";

export const dynamic = "force-dynamic";

export async function GET() {
  const db = await getDb();
  const buffer = buildPanziswilWorkbook(db);
  const dateTag = new Date().toISOString().slice(0, 10);

  return new NextResponse(new Uint8Array(buffer), {
    status: 200,
    headers: {
      "Content-Type":
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
      "Content-Disposition": `attachment; filename="Rekap_ZISWAF_Wilayah_1448H_${dateTag}.xlsx"`,
    },
  });
}
