import { LinkProgramLaz, Program, Relawan } from "./types";

export const DEFAULT_DOMAIN =
  process.env.NEXT_PUBLIC_SITE_URL?.replace(/\/$/, "") || "https://lazmitra.my.id";

export function formatRupiah(amount: number): string {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(Math.round(amount || 0));
}

export function formatNumber(amount: number): string {
  return new Intl.NumberFormat("id-ID").format(Math.round(amount || 0));
}

export function buildSmartGoUrl(
  baseUrl: string,
  slug: string,
  programId: string,
  channel?: "wa" | "ig" | "bio"
): string {
  const cleanBase = baseUrl.replace(/\/$/, "");
  const query = channel ? `?ch=${channel}` : "";
  return `${cleanBase}/go/${encodeURIComponent(slug)}/${encodeURIComponent(programId)}${query}`;
}

export function buildBioUrl(baseUrl: string, slug: string): string {
  return `${baseUrl.replace(/\/$/, "")}/p/${encodeURIComponent(slug)}`;
}

export function buildPortalUrl(baseUrl: string, slug: string): string {
  return `${baseUrl.replace(/\/$/, "")}/saya/${encodeURIComponent(slug)}`;
}

export function getDisplayLabel(relawan: Relawan): string {
  const custom = (relawan.display_name || "").trim();
  if (custom) return custom;
  return (
    (relawan.auth_user || "").trim() ||
    (relawan.kode_mitra || "").trim() ||
    relawan.kode_wilayah
  );
}

export function getDisplayInitials(relawan: Relawan): string {
  const label = getDisplayLabel(relawan);
  const words = label.split(/\s+/).filter(Boolean);
  if (words.length >= 2) {
    return (words[0][0] + words[1][0]).toUpperCase();
  }
  return label.replace(/[^a-zA-Z0-9]/g, "").slice(0, 3).toUpperCase() || "DZ";
}

export function resolveAffiliateUrl(
  relawan: Relawan,
  programId: string,
  links: LinkProgramLaz[]
): string {
  // 1. Prioritaskan link spesifik hasil verifikasi dari file *FILLED.xlsx
  const direct = relawan.affiliate_links?.[programId];
  if (direct && direct.startsWith("http")) {
    return direct;
  }
  if (!relawan.laz_id) return DEFAULT_DOMAIN;
  const linkEntry = links.find(
    (l) => l.program_id === programId && l.laz_id === relawan.laz_id
  );
  const kode = encodeURIComponent(relawan.kode_mitra || relawan.auth_user || relawan.kode_wilayah);
  if (!linkEntry) {
    return `${DEFAULT_DOMAIN}/p/${encodeURIComponent(relawan.slug)}`;
  }
  return linkEntry.url_template
    .replaceAll("{kode_mitra}", kode)
    .replaceAll("{kode_wilayah}", encodeURIComponent(relawan.kode_wilayah))
    .replaceAll("{kode_unik}", String(relawan.kode_unik || 0));
}

export function normalizeWaPhone(input: string): string {
  const digits = input.replace(/[^\d]/g, "");
  if (!digits) return "";
  if (digits.startsWith("0")) return `62${digits.slice(1)}`;
  if (digits.startsWith("8")) return `62${digits}`;
  return digits;
}

export function buildWhatsAppMessage(
  program: Program,
  relawan: Relawan,
  lazNama: string,
  smartUrl: string,
  recipientName?: string
): string {
  let msg = program.template_wa
    .replaceAll("{nama_relawan}", getDisplayLabel(relawan))
    .replaceAll("{nama_laz}", lazNama)
    .replaceAll("{nama_program}", program.nama)
    .replaceAll("{link}", smartUrl);

  const rec = recipientName?.trim();
  if (rec) {
    msg = msg.replace(
      /Assalamu'alaikum[^\n🙏]*/i,
      `Assalamu'alaikum ${rec} `
    );
  }
  return msg;
}

export function buildWhatsAppShareUrl(message: string, phone?: string): string {
  const normalized = phone ? normalizeWaPhone(phone) : "";
  const encoded = encodeURIComponent(message);
  if (normalized.length >= 9) {
    return `https://wa.me/${normalized}?text=${encoded}`;
  }
  return `https://wa.me/?text=${encoded}`;
}

export function buildInstagramCaption(
  program: Program,
  relawan: Relawan,
  lazNama: string,
  bioUrl: string
): string {
  return program.template_ig
    .replaceAll("{nama_relawan}", getDisplayLabel(relawan))
    .replaceAll("{nama_laz}", lazNama)
    .replaceAll("{nama_program}", program.nama)
    .replaceAll("{bio_link}", bioUrl);
}
