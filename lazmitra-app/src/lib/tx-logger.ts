import fs from "fs";
import path from "path";
import { getPgPool } from "./pg";

export type LogApp = "LAZMITRA" | "KITADUTA";
export type LogLevel = "INFO" | "WARN" | "ERROR";

export interface TxLogEntry {
  app: LogApp;
  level: LogLevel;
  event: string;
  method?: string | null;
  path?: string | null;
  status_code?: number | null;
  duration_ms?: number | null;
  trx_hash?: string | null;
  kode_duta?: string | null;
  lembaga?: string | null;
  nominal?: number | null;
  actor?: string | null;
  message: string;
  payload?: unknown;
  error_stack?: string | null;
}

function sanitizePayload(data: unknown): unknown {
  if (data === undefined || data === null) return null;
  try {
    const str = JSON.stringify(data, (key, value) => {
      const k = key.toLowerCase();
      if (
        k.includes("password") ||
        k.includes("secret") ||
        k.includes("token") ||
        k.includes("api_key") ||
        k.includes("apikey")
      ) {
        return "[REDACTED]";
      }
      return value;
    });
    if (str.length > 24000) {
      return { truncated: true, preview: str.slice(0, 4000) };
    }
    return JSON.parse(str);
  } catch {
    return { raw: String(data).slice(0, 2000) };
  }
}

function appendJsonlBackup(entry: TxLogEntry) {
  try {
    const logsDir = path.join(process.cwd(), "logs");
    fs.mkdirSync(logsDir, { recursive: true });
    const day = new Date().toISOString().slice(0, 10);
    const filePath = path.join(logsDir, `tx-${day}.jsonl`);
    const line = JSON.stringify({
      ts: new Date().toISOString(),
      ...entry,
      payload: sanitizePayload(entry.payload),
    });
    fs.appendFileSync(filePath, line + "\n", "utf8");
  } catch {
    // Backup file failure must never break live requests
  }
}

/**
 * Fail-safe transaction & error logger.
 * Writes to shared PostgreSQL table `app_transaction_logs` AND daily JSONL backup.
 * Never throws so it cannot disrupt live transactions.
 */
export async function logTxEvent(entry: TxLogEntry): Promise<void> {
  const safePayload = sanitizePayload(entry.payload);
  appendJsonlBackup({ ...entry, payload: safePayload });

  try {
    const pool = getPgPool();
    if (!pool) return;

    await pool.query(
      `INSERT INTO app_transaction_logs (
        app, level, event, method, path, status_code, duration_ms,
        trx_hash, kode_duta, lembaga, nominal, actor, message, payload, error_stack
      ) VALUES (
        $1, $2, $3, $4, $5, $6, $7,
        $8, $9, $10, $11, $12, $13, $14::jsonb, $15
      )`,
      [
        entry.app,
        entry.level,
        entry.event.slice(0, 80),
        entry.method ? entry.method.slice(0, 12) : null,
        entry.path ? entry.path.slice(0, 300) : null,
        entry.status_code ?? null,
        entry.duration_ms ?? null,
        entry.trx_hash ? String(entry.trx_hash).slice(0, 120) : null,
        entry.kode_duta ? String(entry.kode_duta).slice(0, 80) : null,
        entry.lembaga ? String(entry.lembaga).slice(0, 60) : null,
        typeof entry.nominal === "number" && Number.isFinite(entry.nominal)
          ? Math.round(entry.nominal)
          : null,
        entry.actor ? String(entry.actor).slice(0, 120) : null,
        entry.message ? String(entry.message).slice(0, 2000) : "",
        safePayload !== null ? JSON.stringify(safePayload) : null,
        entry.error_stack ? String(entry.error_stack).slice(0, 8000) : null,
      ]
    );
  } catch (err) {
    console.error("[tx-logger] Failed to insert log row:", err instanceof Error ? err.message : err);
  }
}

export function getClientActor(req: Request): string {
  const fwd = req.headers.get("x-forwarded-for");
  const real = req.headers.get("x-real-ip");
  const ip = (fwd ? fwd.split(",")[0].trim() : real || "").trim();
  return ip || "unknown";
}

export function tailFileLines(filePath: string, maxLines = 120): string[] {
  try {
    if (!fs.existsSync(filePath)) return [];
    const stat = fs.statSync(filePath);
    const readSize = Math.min(stat.size, 65536);
    const fd = fs.openSync(filePath, "r");
    const buffer = Buffer.alloc(readSize);
    fs.readSync(fd, buffer, 0, readSize, Math.max(0, stat.size - readSize));
    fs.closeSync(fd);
    return buffer
      .toString("utf8")
      .split(/\r?\n/)
      .filter(Boolean)
      .slice(-maxLines);
  } catch {
    return [];
  }
}
