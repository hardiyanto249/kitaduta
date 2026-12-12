import { Pool } from "pg";

declare global {
  // eslint-disable-next-line no-var
  var __lazmitraPgPool: Pool | undefined;
}

export function getPgConnectionString(): string {
  return (
    process.env.DATABASE_URL?.trim() ||
    process.env.KITADUTA_DATABASE_URL?.trim() ||
    ""
  );
}

export function isPostgresConfigured(): boolean {
  return Boolean(getPgConnectionString());
}

export function getPgPool(): Pool | null {
  const url = getPgConnectionString();
  if (!url) return null;

  if (!globalThis.__lazmitraPgPool) {
    globalThis.__lazmitraPgPool = new Pool({
      connectionString: url,
      max: Number(process.env.PG_POOL_MAX || 5),
      idleTimeoutMillis: 15000,
      connectionTimeoutMillis: 5000,
      allowExitOnIdle: true,
    });
  }
  return globalThis.__lazmitraPgPool;
}
