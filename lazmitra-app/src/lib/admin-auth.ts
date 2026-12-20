import crypto from "node:crypto";
import { NextRequest, NextResponse } from "next/server";

export const ADMIN_SESSION_COOKIE = "lm_admin_session";
const SESSION_TTL_SEC = 12 * 60 * 60; // 12 jam

export function getAdminPin(): string {
  return (process.env.ADMIN_PIN || "1448").trim();
}

function safeEqual(a: string, b: string): boolean {
  const ab = Buffer.from(a, "utf8");
  const bb = Buffer.from(b, "utf8");
  if (ab.length !== bb.length || ab.length === 0) return false;
  return crypto.timingSafeEqual(ab, bb);
}

function signPayload(payload: string, secret: string): string {
  return crypto
    .createHmac("sha256", `LAZMITRA_ADMIN_V1:${secret}`)
    .update(payload)
    .digest("hex");
}

export function createAdminSessionToken(): string {
  const exp = Math.floor(Date.now() / 1000) + SESSION_TTL_SEC;
  const nonce = crypto.randomBytes(8).toString("hex");
  const payload = `${exp}.${nonce}`;
  const sig = signPayload(payload, getAdminPin());
  return `${payload}.${sig}`;
}

export function verifyAdminSessionToken(token: string | undefined | null): boolean {
  if (!token) return false;
  const parts = String(token).trim().split(".");
  if (parts.length !== 3) return false;
  const [expStr, nonce, sig] = parts;
  const exp = Number(expStr);
  if (!Number.isFinite(exp) || exp < Math.floor(Date.now() / 1000)) return false;
  const expected = signPayload(`${expStr}.${nonce}`, getAdminPin());
  return safeEqual(sig, expected);
}

export function verifyAdminPin(pin: string | undefined | null): boolean {
  return safeEqual(String(pin || "").trim(), getAdminPin());
}

export function isAdminRequestAuthorized(req: NextRequest): boolean {
  const cookieTok = req.cookies.get(ADMIN_SESSION_COOKIE)?.value;
  if (verifyAdminSessionToken(cookieTok)) return true;

  const headerPin = req.headers.get("x-admin-pin");
  if (headerPin && verifyAdminPin(headerPin)) return true;

  const auth = req.headers.get("authorization") || "";
  if (/^Bearer\s+/i.test(auth)) {
    const bearer = auth.replace(/^Bearer\s+/i, "").trim();
    if (verifyAdminPin(bearer) || verifyAdminSessionToken(bearer)) return true;
  }

  return false;
}

export function requireAdminAuth(req: NextRequest): NextResponse | null {
  if (isAdminRequestAuthorized(req)) return null;
  return NextResponse.json(
    { error: "Akses ditolak: autentikasi Admin diperlukan (masukkan PIN Admin)." },
    { status: 401 }
  );
}

/**
 * Parse nominal positif secara aman.
 * Menolak angka negatif (mis. -5000) sebelum membersihkan pemisah ribuan (titik/koma/Rp).
 */
export function parsePositiveNominal(raw: unknown): number {
  if (typeof raw === "number") {
    if (!Number.isFinite(raw) || raw <= 0) return 0;
    return Math.round(raw);
  }
  const s = String(raw ?? "").trim();
  if (!s || s.includes("-")) return 0;
  const digits = s.replace(/[^\d]/g, "");
  if (!digits) return 0;
  const n = Number(digits);
  if (!Number.isFinite(n) || n <= 0) return 0;
  return Math.round(n);
}
