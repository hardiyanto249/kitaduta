import fs from "fs";
import path from "path";
import XLSX from "xlsx";
import { Client } from "pg";

function loadEnvLocal() {
  const envPath = path.join(process.cwd(), ".env.local");
  if (!fs.existsSync(envPath)) return;
  const lines = fs.readFileSync(envPath, "utf-8").split(/\r?\n/);
  for (const line of lines) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const eq = trimmed.indexOf("=");
    if (eq <= 0) continue;
    const key = trimmed.slice(0, eq).trim();
    let val = trimmed.slice(eq + 1).trim();
    if (
      (val.startsWith('"') && val.endsWith('"')) ||
      (val.startsWith("'") && val.endsWith("'"))
    ) {
      val = val.slice(1, -1);
    }
    if (!process.env[key]) process.env[key] = val;
  }
}

async function main() {
  loadEnvLocal();
  const xlsxPath =
    process.argv[2] || "D:/Users/Yan/Panziswil/1448H/KodeMitra/List_Group.xlsx";
  if (!fs.existsSync(xlsxPath)) {
    console.error("File List_Group.xlsx tidak ditemukan:", xlsxPath);
    process.exit(1);
  }

  const wb = XLSX.readFile(xlsxPath);
  const rows = XLSX.utils.sheet_to_json(wb.Sheets[wb.SheetNames[0]], {
    header: 1,
    defval: "",
  });

  const dbPath = path.join(process.cwd(), "data", "db.json");
  const db = JSON.parse(fs.readFileSync(dbPath, "utf-8"));

  const byKey = new Map();
  for (const r of db.relawan) {
    for (const k of [r.kode_wilayah, r.auth_user, r.kode_mitra, r.slug]) {
      if (k) byKey.set(String(k).trim().toLowerCase(), r);
    }
  }

  let groupIdx = 0;
  let currentGroup = null;
  const assignments = new Map(); // kode_wilayah -> { group_name, is_ketua }
  const groupSummaries = [];
  const unmatched = [];

  for (const row of rows) {
    const c0 = String(row[0] || "").trim();
    const c1 = String(row[1] || "").trim();
    const c2 = String(row[2] || "").trim();

    if (/^mitra$/i.test(c0) && /^kode mitra$/i.test(c1)) {
      groupIdx++;
      currentGroup = {
        group_name: `Group ${String(groupIdx).padStart(2, "0")}`,
        ketua: "",
        total_rows: 0,
        matched: 0,
      };
      groupSummaries.push(currentGroup);
      continue;
    }

    if (!c0 && !c1) continue;
    if (!currentGroup) continue;

    const m = c1.match(/user\s*:\s*([^\s\r\n]+)/i);
    const uname = (m ? m[1] : c1).trim();
    if (!uname) continue;

    const isKetua = /ketua/i.test(c2);
    currentGroup.total_rows++;
    if (isKetua && !currentGroup.ketua) currentGroup.ketua = uname;

    const rel = byKey.get(uname.toLowerCase());
    if (rel) {
      currentGroup.matched++;
      assignments.set(rel.kode_wilayah, {
        group_name: currentGroup.group_name,
        is_ketua: isKetua,
      });
    } else {
      unmatched.push({ group: currentGroup.group_name, uname });
    }
  }

  // Update data/db.json
  for (const r of db.relawan) {
    const a = assignments.get(r.kode_wilayah);
    if (a) {
      r.group_name = a.group_name;
      r.is_ketua = a.is_ketua;
    } else if (!r.group_name) {
      r.group_name = "";
      r.is_ketua = false;
    }
  }
  fs.writeFileSync(dbPath, JSON.stringify(db, null, 2), "utf-8");

  // Update PostgreSQL jika DATABASE_URL aktif
  const dbUrl = process.env.DATABASE_URL?.trim();
  if (dbUrl) {
    const client = new Client({ connectionString: dbUrl });
    await client.connect();
    try {
      await client.query(
        "ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS group_name TEXT NOT NULL DEFAULT ''"
      );
      await client.query(
        "ALTER TABLE anggota_wilayah ADD COLUMN IF NOT EXISTS is_ketua BOOLEAN NOT NULL DEFAULT FALSE"
      );
      await client.query("BEGIN");
      for (const [kodeWilayah, info] of assignments.entries()) {
        await client.query(
          "UPDATE anggota_wilayah SET group_name = $2, is_ketua = $3, updated_at = NOW() WHERE kode_wilayah = $1",
          [kodeWilayah, info.group_name, info.is_ketua]
        );
      }
      await client.query("COMMIT");
      console.log(
        `PostgreSQL updated: ${assignments.size} anggota masuk ke ${groupSummaries.length} group.`
      );
    } catch (err) {
      await client.query("ROLLBACK").catch(() => {});
      throw err;
    } finally {
      await client.end();
    }
  }

  console.log(`Total Group: ${groupSummaries.length}`);
  console.log(`Total Matched: ${assignments.size} / ${db.relawan.length} anggota`);
  if (unmatched.length > 0) {
    console.log(`Unmatched (${unmatched.length}):`, unmatched.slice(0, 15));
  }
  console.table(groupSummaries);
}

main().catch((err) => {
  console.error("Gagal import group:", err.message || err);
  process.exit(1);
});
